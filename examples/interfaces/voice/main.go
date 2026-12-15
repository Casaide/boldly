// Command voice is Boldly with no screen: it says how things are, and before anything is
// done it says what would be done and waits for a yes. It speaks with the Mac's `say` when
// there is one, and prints what it says either way; a typed reply stands in for the
// microphone.
//
// It needs nothing drawn: the manifest's label, sub and value already read as a sentence
// ("Basil, kitchen window, 22% wet"), and the state says which ones are worth saying first.
//
//	boldly -plugins examples/plugins -routines examples/routines serve &
//	go run ./examples/interfaces/voice
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/casaide/boldly/examples/interfaces/boldly"
	"github.com/casaide/boldly/view"
)

func main() {
	url := flag.String("url", "http://127.0.0.1:8787", "where boldly serve answers")
	look := flag.String("look", "plant.list", "the read it tells you about")
	quiet := flag.Bool("quiet", false, "print only, don't speak")
	flag.Parse()
	_, err := exec.LookPath("say")
	speak := !*quiet && err == nil
	say := func(s string) {
		fmt.Println("🔊 " + s)
		if speak {
			exec.Command("say", s).Run()
		}
	}
	if err := run(boldly.Client{URL: *url}, *look, os.Stdin, say); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(c boldly.Client, look string, in io.Reader, say func(string)) error {
	heard := bufio.NewScanner(in)
	yes := func() bool {
		heard.Scan()
		fmt.Println("🎤 " + heard.Text())
		return slices.Contains([]string{"y", "yes", "yeah", "go", "do it"}, strings.ToLower(strings.TrimSpace(heard.Text())))
	}
	v, err := c.Look(look, nil)
	if err != nil {
		return err
	}
	// The worrying ones first, by name; the rest only counted, as a person would.
	var worry, fine []view.Item
	for _, it := range v.List.Items {
		if it.State == view.StateWarn || it.State == view.StateCrit {
			worry = append(worry, it)
		} else {
			fine = append(fine, it)
		}
	}
	for _, it := range worry {
		say(fmt.Sprintf("%s, %s, is %s.", it.Label, it.Sub, it.Value))
	}
	switch {
	case len(worry) == 0:
		say(fmt.Sprintf("All %d %s are fine.", len(fine), strings.ToLower(v.Heading)))
	case len(fine) > 0:
		say(fmt.Sprintf("The other %d are fine.", len(fine)))
	}
	all, err := c.Actions()
	if err != nil {
		return err
	}
	for _, a := range boldly.Acts(all) {
		t, err := c.Try(a.Name, nil)
		if err != nil || len(t.Held) == 0 {
			continue // nothing it would do: not worth asking
		}
		var would []string
		for _, h := range t.Held {
			would = append(would, h.Would())
		}
		say(fmt.Sprintf("%s would %s. Shall I?", a.Title, strings.ToLower(strings.Join(would, ", then "))))
		if !yes() {
			say("Left it.")
			continue
		}
		if err := c.Run(a.Name, nil); err != nil {
			say("That didn't work: " + err.Error())
			continue
		}
		say("Done.")
	}
	return nil
}
