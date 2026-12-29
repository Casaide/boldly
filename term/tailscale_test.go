package term

import (
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"os/exec"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

// Like Tailscale SSH: lets anyone on the tailnet in with no key, after a
// banner that links to a check, and runs one command at a time.
func serveTailscale(t *testing.T) (string, int) {
	_, hk, _ := ed25519.GenerateKey(rand.Reader)
	hs, _ := ssh.NewSignerFromKey(hk)
	cfg := &ssh.ServerConfig{
		NoClientAuth: true,
		BannerCallback: func(ssh.ConnMetadata) string {
			return "# Tailscale SSH requires an additional check.\n# To authenticate, visit: https://login.tailscale.com/a/abc123\n"
		},
	}
	cfg.AddHostKey(hs)
	l, _ := net.Listen("tcp", "127.0.0.1:0")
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
						for r := range creqs {
							if r.Type != "exec" {
								r.Reply(false, nil)
								continue
							}
							var e struct{ Command string }
							ssh.Unmarshal(r.Payload, &e)
							r.Reply(true, nil)
							cmd := exec.Command("/bin/sh", "-c", e.Command)
							cmd.Stdout, cmd.Stderr = ch, ch
							code := 0
							if err := cmd.Run(); err != nil {
								code = cmd.ProcessState.ExitCode()
							}
							ch.SendRequest("exit-status", false, ssh.Marshal(struct{ C uint32 }{uint32(code)}))
							ch.Close()
						}
					}()
				}
			}()
		}
	}()
	h, p, _ := net.SplitHostPort(l.Addr().String())
	return h, atoi(p)
}

func TestTailscaleSignIn(t *testing.T) {
	host, port := serveTailscale(t)
	var banner string
	p := Place{Host: host, Port: port, User: "me", Banner: func(m string) { banner = m }}
	_, _, err := Run(p, "true", 100)
	if !strings.Contains(err.Error(), "new computer") {
		t.Fatalf("want unknown host, got %v", err)
	}
	p.HostKey = strings.TrimPrefix(err.Error(), "new computer, key ")
	out, code, err := Run(p, "echo hi; echo err >&2; exit 3", 100)
	if err != nil || code != 3 || string(out) != "hi\nerr\n" {
		t.Fatalf("got %q %d %v", out, code, err)
	}
	if !strings.Contains(banner, "https://login.tailscale.com/a/abc123") {
		t.Fatalf("banner not passed on: %q", banner)
	}
	out, _, _ = Run(p, "seq 1000", 10)
	if len(out) != 10 {
		t.Fatalf("not capped: %d", len(out))
	}
}
