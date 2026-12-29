package term

import (
	"strings"
	"testing"
	"time"
)

func TestShellRuns(t *testing.T) {
	scr := NewCVT(40, 10, 1000)
	s, err := Open(scr, []string{"/bin/sh"}, []string{"TERM=xterm-256color", "PS1=$ "}, "/", func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.Input([]byte("printf '\\033[31mhi\\033[0m %s\\n' $((6*7))\n"))
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		for y := 0; y < scr.Lines(); y++ {
			row := scr.Row(y, nil)
			var b strings.Builder
			for _, c := range row {
				b.WriteString(c.Text)
			}
			if i := strings.Index(b.String(), "hi42"); i >= 0 && !strings.Contains(b.String(), "printf") {
				_ = i
				h := 0
				for h < len(row) && row[h].Text != "h" {
					h++
				}
				if row[h].Fg != Indexed|1 {
					t.Fatalf("colour %x", row[0].Fg)
				}
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	for y := 0; y < scr.Lines(); y++ { var b strings.Builder; for _, c := range scr.Row(y, nil) { b.WriteString(c.Text) }; t.Logf("%d %q", y, b.String()) }
	t.Fatal("no output")
}
