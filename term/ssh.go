package term

import (
	"crypto/sha256"
	"encoding/asn1"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"strconv"
	"time"

	"golang.org/x/crypto/ssh"
)

// Place is another computer reached over SSH, with the phone's key.
type Place struct {
	Host, User string
	Port       int
	Key        ssh.Signer // the phone's key; its private half never leaves the keystore
	HostKey    string     // the computer's key fingerprint once trusted, else ""
	// Banner gets what the computer says before letting the phone in, such as
	// Tailscale SSH's "visit this link to check it's you".
	Banner func(string)
}

// UnknownHost is returned the first time a computer is reached: its key
// fingerprint, to compare on the computer before trusting it.
type UnknownHost struct{ Fingerprint string }

func (u UnknownHost) Error() string { return "new computer, key " + u.Fingerprint }

// Fingerprint is the SHA256 fingerprint as ssh-keygen -l prints it.
func Fingerprint(k ssh.PublicKey) string {
	h := sha256.Sum256(k.Marshal())
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(h[:])
}

type remote struct {
	client *ssh.Client
	sess   *ssh.Session
	in     io.WriteCloser
	out    io.Reader
	stop   chan struct{}
}

// Dial opens a shell on the place in a terminal of the given size. With a
// command, that runs instead of a plain shell (in a login shell, so PATH is
// the person's own).
func Dial(p Place, cols, rows int, command string) (Conn, error) {
	client, err := p.dial()
	if err != nil {
		return nil, err
	}
	sess, err := client.NewSession()
	if err != nil {
		client.Close()
		return nil, err
	}
	modes := ssh.TerminalModes{ssh.ECHO: 1, ssh.TTY_OP_ISPEED: 38400, ssh.TTY_OP_OSPEED: 38400}
	if err := sess.RequestPty("xterm-256color", rows, cols, modes); err != nil {
		client.Close()
		return nil, err
	}
	sess.Setenv("COLORTERM", "truecolor")
	in, _ := sess.StdinPipe()
	pr, pw := io.Pipe()
	sess.Stdout, sess.Stderr = pw, pw
	if command == "" {
		err = sess.Shell()
	} else {
		err = sess.Start(command)
	}
	if err != nil {
		client.Close()
		return nil, err
	}
	r := &remote{client: client, sess: sess, in: in, out: pr, stop: make(chan struct{})}
	go func() { sess.Wait(); pw.Close() }()
	go r.keepalive()
	return r, nil
}

// Run runs one command on the place, with no terminal, and gives back what it
// printed (both streams, capped at max bytes) and its exit code.
func Run(p Place, command string, max int) ([]byte, int, error) {
	client, err := p.dial()
	if err != nil {
		return nil, -1, err
	}
	defer client.Close()
	sess, err := client.NewSession()
	if err != nil {
		return nil, -1, err
	}
	out := &capped{max: max}
	sess.Stdout, sess.Stderr = out, out
	err = sess.Run(command)
	var exit *ssh.ExitError
	switch {
	case err == nil:
		return out.b, 0, nil
	case errors.As(err, &exit):
		return out.b, exit.ExitStatus(), nil
	}
	return out.b, -1, err
}

type capped struct {
	b   []byte
	max int
}

func (c *capped) Write(p []byte) (int, error) {
	if room := c.max - len(c.b); room > 0 {
		c.b = append(c.b, p[:min(room, len(p))]...)
	}
	return len(p), nil
}

// dial signs in: first with no key (Tailscale SSH lets tailnet devices in
// that way; x/crypto always tries "none" first), then with the phone's key.
func (p Place) dial() (*ssh.Client, error) {
	cfg := &ssh.ClientConfig{
		User:    p.User,
		Auth:    []ssh.AuthMethod{ssh.PublicKeys(p.Key)},
		Timeout: 10 * time.Second,
		BannerCallback: func(m string) error {
			if p.Banner != nil {
				p.Banner(m)
			}
			return nil
		},
		HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error {
			fp := Fingerprint(k)
			if p.HostKey == "" {
				return UnknownHost{fp}
			}
			if fp != p.HostKey {
				return fmt.Errorf("this computer's key changed (now %s). If you didn't reinstall it, don't connect", fp)
			}
			return nil
		},
	}
	client, err := ssh.Dial("tcp", net.JoinHostPort(p.Host, strconv.Itoa(p.Port)), cfg)
	if err != nil {
		var u UnknownHost
		if errors.As(err, &u) {
			return nil, u
		}
		return nil, err
	}
	return client, nil
}

// keepalive notices a dead link within about 45 s, so the person can be
// told and reconnect, instead of a screen that silently stops.
func (r *remote) keepalive() {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	misses := 0
	for {
		select {
		case <-r.stop:
			return
		case <-t.C:
			if _, _, err := r.client.SendRequest("keepalive@openssh.com", true, nil); err != nil {
				misses++
				if misses >= 3 {
					r.client.Close()
					return
				}
			} else {
				misses = 0
			}
		}
	}
}

func (r *remote) Read(p []byte) (int, error)  { return r.out.Read(p) }
func (r *remote) Write(p []byte) (int, error) { return r.in.Write(p) }
func (r *remote) Resize(cols, rows int) error { return r.sess.WindowChange(rows, cols) }
func (r *remote) Wait()                       { r.sess.Wait() }
func (r *remote) Close() error {
	select {
	case <-r.stop:
	default:
		close(r.stop)
	}
	return r.client.Close()
}

// KeystoreSigner is an ECDSA P-256 key whose signing happens elsewhere
// (Android's keystore): sign gets the data and returns a DER signature.
type KeystoreSigner struct {
	Pub     ssh.PublicKey
	SignDER func(data []byte) ([]byte, error)
}

func (k KeystoreSigner) PublicKey() ssh.PublicKey { return k.Pub }

func (k KeystoreSigner) Sign(_ io.Reader, data []byte) (*ssh.Signature, error) {
	der, err := k.SignDER(data)
	if err != nil {
		return nil, err
	}
	var sig struct{ R, S *big.Int }
	if _, err := asn1.Unmarshal(der, &sig); err != nil {
		return nil, err
	}
	return &ssh.Signature{Format: k.Pub.Type(), Blob: ssh.Marshal(sig)}, nil
}
