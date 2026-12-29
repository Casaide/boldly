package main

import (
	"fmt"
	"os"
	"strings"
)

// place reaches one of the person's computers: nothing or "claude" opens it
// in a new tab; anything else runs there and prints what it printed.
func place(name string, args []string) {
	command := strings.Join(args, " ")
	if command == "" || command == "claude" {
		ask(map[string]any{"op": "place", "name": name, "command": command})
		where := "a shell"
		if command == "claude" {
			where = "Claude Code"
		}
		fmt.Println(colour("phone") + "●" + reset + " opening " + where + " on " + name)
		return
	}
	r := ask(map[string]any{"op": "place", "name": name, "command": command})
	if r.Link != "" {
		fmt.Fprintln(os.Stderr, "Tailscale wants you to check it's you first: "+r.Link)
	}
	fmt.Print(r.Out)
	os.Exit(r.Code)
}
