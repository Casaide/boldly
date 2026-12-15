// Package boldly is the calls every interface here makes to a running `boldly serve`, and
// nothing about how any of them look: that is each interface's own.
package boldly

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"github.com/casaide/boldly/view"
)

// Client asks the boldly serve at URL.
type Client struct{ URL string }

// Action is one thing that can be done, and whether it only reads or acts.
type Action struct {
	Name, Title, Kind, Tier string
	Params                  []string
}

// Opened is an action and what it is made of.
type Opened struct {
	Action
	Says string
	Runs []string
}

// Trial is what an action would do: the acts it held back.
type Trial struct {
	Held  []Held
	Error string
}

// Held is one act not done, and what it would have been done with.
type Held struct {
	Verb, Title string
	Params      map[string]any
}

// Actions is every action there is.
func (c Client) Actions() ([]Action, error) {
	var all []Action
	return all, c.call("GET", "/actions", nil, &all)
}

// Open is what an action is made of.
func (c Client) Open(name string) (Opened, error) {
	var o Opened
	return o, c.call("GET", "/actions/"+url.PathEscape(name), nil, &o)
}

// Try runs the reads and holds the acts back.
func (c Client) Try(name string, args map[string]any) (Trial, error) {
	var t Trial
	return t, c.call("POST", "/actions/"+url.PathEscape(name)+"/try", args, &t)
}

// Run does it.
func (c Client) Run(name string, args map[string]any) error {
	return c.call("POST", "/actions/"+url.PathEscape(name)+"/run", args, nil)
}

// Look is a read drawn as rows, each with the acts offered on it.
func (c Client) Look(name string, args map[string]any) (view.View, error) {
	var v view.View
	return v, c.call("POST", "/actions/"+url.PathEscape(name)+"/look", args, &v)
}

// Args are a row's button params, ready for Try and Run.
func Args(b view.Button) map[string]any {
	var m map[string]any
	json.Unmarshal([]byte(b.Params), &m)
	return m
}

// Acts are the routines that change something: the ones worth a press of their own.
func Acts(all []Action) []Action {
	var out []Action
	for _, a := range all {
		if a.Kind == "routine" && a.Tier == "act" {
			out = append(out, a)
		}
	}
	return out
}

// Would is what a trial would do, in a few words: "Water basil".
func (h Held) Would() string {
	s := h.Title
	for _, v := range h.Params {
		s += fmt.Sprintf(" %v", v)
	}
	return s
}

func (c Client) call(method, path string, body, v any) error {
	var b bytes.Buffer
	if body != nil {
		json.NewEncoder(&b).Encode(body)
	}
	req, err := http.NewRequest(method, c.URL+path, &b)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		var e struct{ Error string }
		json.NewDecoder(res.Body).Decode(&e)
		return fmt.Errorf("%s %s: %s", method, path, e.Error)
	}
	if v == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(v)
}
