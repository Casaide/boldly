// Command client is the smallest interface on Boldly: it asks a running `boldly serve` for
// its routines, lets you pick one, shows what it's made of and what it would do, and only
// does it once you say yes. Everything it shows comes from four calls; how it looks is
// all its own, which is the point. A phone app, a TV or a device with four buttons would
// make the same calls and draw them differently.
//
//	boldly -plugins examples/plugins -routines examples/routines serve &
//	go run ./examples/client
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
)

type action struct{ Name, Title, Kind, Tier string }

func main() {
	url := flag.String("url", "http://127.0.0.1:8787", "where boldly serve answers")
	flag.Parse()
	in := bufio.NewScanner(os.Stdin)
	ask := func(q string) string {
		fmt.Print(q)
		in.Scan()
		fmt.Println(in.Text())
		return strings.TrimSpace(in.Text())
	}

	// 1. What can I do here?
	var all []action
	get(*url+"/actions", &all)
	var routines []action
	for _, a := range all {
		if a.Kind == "routine" {
			routines = append(routines, a)
			fmt.Printf("%d. %s\n", len(routines), a.Title)
		}
	}
	n, _ := strconv.Atoi(ask("Which one? "))
	if n < 1 || n > len(routines) {
		return
	}
	pick := routines[n-1]

	// 2. What is it made of?
	var opened struct{ Says string }
	get(*url+"/actions/"+pick.Name, &opened)
	fmt.Printf("%s is made of:\n  %s\n", pick.Title, opened.Says)

	// 3. What would it do?
	var trial struct {
		Held []struct {
			Title  string
			Params map[string]any
		}
	}
	post(*url+"/actions/"+pick.Name+"/try", &trial)
	if len(trial.Held) == 0 {
		fmt.Println("It only reads, so there's nothing to hold back.")
	}
	for _, h := range trial.Held {
		var with []string
		for k, v := range h.Params {
			with = append(with, fmt.Sprintf("%s: %v", k, v))
		}
		fmt.Printf("It would: %s (%s)\n", h.Title, strings.Join(with, ", "))
	}

	// 4. Do it, once you've said so.
	if len(trial.Held) > 0 && ask("Do it? [y/N] ") == "y" {
		post(*url+"/actions/"+pick.Name+"/run", nil)
		fmt.Println("Done.")
	}
}

func get(url string, v any) {
	res, err := http.Get(url)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer res.Body.Close()
	json.NewDecoder(res.Body).Decode(v)
}

func post(url string, v any) {
	res, err := http.Post(url, "application/json", bytes.NewReader(nil))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer res.Body.Close()
	if v != nil {
		json.NewDecoder(res.Body).Decode(v)
	}
}
