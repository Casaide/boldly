package term

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// A small SSH server that runs /bin/sh in a pseudo terminal, for one key.
func serve(t *testing.T, allowed ssh.PublicKey) (addr string, host ssh.PublicKey) {
	_, hk, _ := ed25519.GenerateKey(rand.Reader)
	hs, _ := ssh.NewSignerFromKey(hk)
	cfg := &ssh.ServerConfig{PublicKeyCallback: func(_ ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
		if string(k.Marshal()) == string(allowed.Marshal()) {
			return nil, nil
		}
		return nil, errors.New("no")
	}}
	cfg.AddHostKey(hs)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				_, chans, reqs, err := ssh.NewServerConn(c, cfg)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(reqs)
				for nc := range chans {
					ch, creqs, _ := nc.Accept()
					go func() {
						cols, rows := 80, 24
						for r := range creqs {
							switch r.Type {
							case "pty-req":
								var p struct {
									Term          string
									Cols, Rows    uint32
									W, H          uint32
									Modes         string
								}
								ssh.Unmarshal(r.Payload, &p)
								cols, rows = int(p.Cols), int(p.Rows)
								r.Reply(true, nil)
							case "shell":
								r.Reply(true, nil)
								m, proc, err := Start([]string{"/bin/sh"}, []string{"PS1=$ ", "TERM=xterm"}, "/", cols, rows)
								if err != nil {
									ch.Close()
									return
								}
								go io.Copy(ch, m)
								go func() { io.Copy(m, ch); proc.Kill() }()
								go func() { proc.Wait(); ch.SendRequest("exit-status", false, ssh.Marshal(struct{ C uint32 }{0})); ch.Close() }()
							default:
								r.Reply(r.Type == "env", nil)
							}
						}
					}()
				}
			}()
		}
	}()
	return l.Addr().String(), hs.PublicKey()
}

func TestDialOverSSH(t *testing.T) {
	// The phone's key, signing like Android's keystore does: DER ECDSA over SHA-256.
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	pub, _ := ssh.NewPublicKey(&k.PublicKey)
	signer := KeystoreSigner{Pub: pub, SignDER: func(d []byte) ([]byte, error) {
		h := sha256.Sum256(d)
		return ecdsa.SignASN1(rand.Reader, k, h[:])
	}}
	addr, hostKey := serve(t, pub)
	host, port, _ := net.SplitHostPort(addr)
	p := Place{Host: host, User: "me", Key: signer}
	p.Port = atoi(port)

	// First time: the computer's fingerprint comes back to be checked.
	_, err := Dial(p, 60, 20, "")
	var u UnknownHost
	if !errors.As(err, &u) || u.Fingerprint != Fingerprint(hostKey) {
		t.Fatalf("want unknown host with fingerprint, got %v", err)
	}
	// A different trusted key is refused.
	p.HostKey = "SHA256:wrong"
	if _, err := Dial(p, 60, 20, ""); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatalf("want key changed, got %v", err)
	}
	p.HostKey = u.Fingerprint
	c, err := Dial(p, 60, 20, "")
	if err != nil {
		t.Fatal(err)
	}
	scr := NewCVT(60, 20, 100)
	s := Attach(scr, c, func() {})
	s.Input([]byte("echo hi-$((40+2))\r"))
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if screenHas(scr, "hi-42") {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !screenHas(scr, "hi-42") {
		t.Fatal("no output over ssh")
	}
	s.Resize(70, 22)
	s.Input([]byte("exit\r"))
	for time.Now().Before(deadline) && !s.Done() {
		time.Sleep(50 * time.Millisecond)
	}
	if !s.Done() {
		t.Fatal("session didn't end after exit")
	}
}

func screenHas(s Screen, want string) bool {
	c, _ := s.Size()
	row := make([]Cell, c)
	for y := 0; y < s.Lines(); y++ {
		s.Row(y, row)
		var b strings.Builder
		for _, x := range row {
			b.WriteString(x.Text)
		}
		if strings.Contains(b.String(), want) {
			return true
		}
	}
	return false
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		n = n*10 + int(r-'0')
	}
	return n
}
