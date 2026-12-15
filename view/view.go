// Package view is the small set of shapes every renderer draws: List, Card, Chart, Video,
// Tasks and Document. Result maps any verb's result onto one of them, by what the verb and
// its entity declare in their adapter's manifest, so a renderer (the htmx one at /ui, a
// future native or wall one) knows these layouts and no domain.
package view

// Kind says which shape a View holds.
type Kind string

const (
	KindList     Kind = "list"
	KindCard     Kind = "card"
	KindChart    Kind = "chart"
	KindVideo    Kind = "video"
	KindTasks    Kind = "tasks"
	KindDocument Kind = "document"
)

// State is the condition of an item, as a renderer colours or marks it. Empty means plain.
type State string

const (
	StateOK      State = "ok"
	StateWarn    State = "warn"
	StateCrit    State = "crit"
	StatePlaying State = "playing"
	StatePaused  State = "paused"
	StateOff     State = "off"
)

// states maps the words adapters use onto the states a renderer knows.
var states = map[string]State{
	"ok": StateOK, "clear": StateOK, "up": StateOK, "done": StateOK, "online": StateOK,
	"warn": StateWarn, "warning": StateWarn,
	"crit": StateCrit, "critical": StateCrit, "down": StateCrit, "error": StateCrit,
	"playing": StatePlaying, "paused": StatePaused,
	"off": StateOff, "offline": StateOff,
}

// StateOf reads an adapter's word for a state; unknown words are plain.
func StateOf(s string) State { return states[s] }

// Button runs a verb. Params is its params as JSON, already filled in for what it sits on.
// Ask lists params a person fills in first; Confirm makes it a two-press button.
type Button struct {
	Label    string `json:"label"`
	Verb     string `json:"verb"`
	Run      string `json:"run,omitempty"` // a routine pressed on an item, run instead of a verb
	Params   string `json:"params"`
	Ask      []Ask  `json:"ask,omitempty"`
	Confirm  bool   `json:"confirm,omitempty"`
	Disabled bool   `json:"disabled,omitempty"` // shown, can't be pressed (an offline device)
	Why      string `json:"why,omitempty"`      // why it can't: "offline", "busy"
	Current  bool   `json:"current,omitempty"`
	Fold     bool   `json:"fold,omitempty"`   // its form opens on a press: an edit in a row
	Danger   bool   `json:"danger,omitempty"` // takes something away: last, apart
	Done     string `json:"done,omitempty"`   // what the note says once pressed, naming what it was pressed on
	Toggle   string `json:"toggle,omitempty"` // the field it flips, for an on/off button
	On       bool   `json:"on,omitempty"`     // that field is set now
}

// Ask is one param a person fills in: free text, or one of Choices.
type Ask struct {
	Param   string   `json:"param"`
	Label   string   `json:"label"`
	Choices []Choice `json:"choices,omitempty"`
	Default string   `json:"default,omitempty"`
}

// Choice is one option of an Ask.
type Choice struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Live  bool   `json:"live"`
}

// Item is one row of a List.
type Item struct {
	ID      string   `json:"id"`
	Label   string   `json:"label"`
	Sub     string   `json:"sub,omitempty"`
	Value   string   `json:"value,omitempty"`
	State   State    `json:"state,omitempty"`
	Dim     bool     `json:"dim,omitempty"`
	Image   string   `json:"image,omitempty"`
	Actions []Button `json:"actions,omitempty"`
	Fixed   bool     `json:"fixed,omitempty"` // doesn't open
	// Check ticks it: a box before the label. Edit changes the label in place: the label
	// is the field to type in. Both come from the row's verbs; Actions holds the rest.
	Check *Button `json:"check,omitempty"`
	Edit  *Button `json:"edit,omitempty"`
}

// Editable says a list's rows are changed in place: ticked or typed into.
func (l List) Editable() bool {
	for _, it := range l.Items {
		if it.Check != nil || it.Edit != nil {
			return true
		}
	}
	return false
}

// List is rows.
type List struct {
	Items []Item `json:"items"`
	// Total is how many there are in all when Items is one page of more; 0: Items is all.
	Total int `json:"total,omitempty"`
	// More is the address of the next page when Items is one page of a long list.
	More string `json:"more,omitempty"`
}

// Row is a label and value line on a Card; a reading also says what normal is, and whether
// it is outside it.
type Row struct {
	Label  string `json:"label"`
	Value  string `json:"value"`
	Normal string `json:"normal,omitempty"`
	Bad    bool   `json:"bad,omitempty"`
}

// Card is one thing at a glance: a big value, a picture, some rows, maybe a body of text.
type Card struct {
	Title string `json:"title,omitempty"`
	Sub   string `json:"sub,omitempty"`
	Value string `json:"value,omitempty"`
	State State  `json:"state,omitempty"`
	Image string `json:"image,omitempty"`
	Rows  []Row  `json:"rows,omitempty"`
	// Text is a body shown as is, e.g. a note's Markdown or a film's plot.
	Text string `json:"text,omitempty"`
}

// Line is one series of a Chart.
type Line struct {
	Name   string    `json:"name"`
	Values []float64 `json:"values"`
}

// Chart is one or more series over the same times, oldest first.
type Chart struct {
	Unit  string  `json:"unit,omitempty"`
	Times []int64 `json:"times"`
	Lines []Line  `json:"lines"`
}

// Video is something to play in place.
type Video struct {
	Title string `json:"title"`
	// HLS or progressive URL the renderer can hand to a video element.
	Src    string `json:"src"`
	Poster string `json:"poster,omitempty"`
	// Item is what it is, to report progress as; Report is where to (start, progress, stop),
	// with Session, the same from start to stop. Start is the second it starts at.
	Item    string `json:"item,omitempty"`
	Start   int    `json:"start,omitempty"`
	Session string `json:"session,omitempty"`
	Report  string `json:"report,omitempty"`
}

// Task is one checkbox item.
type Task struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Sub   string `json:"sub,omitempty"`
	Done  bool   `json:"done"`
	// Group is what the task belongs to (its page), set when a checklist spans several.
	Group string `json:"group,omitempty"`
	// Toggle ticks or unticks the task; nil when it cannot be ticked here.
	Toggle *Button `json:"toggle,omitempty"`
}

// Tasks is a checklist.
type Tasks struct {
	Items []Task `json:"items"`
}

// View is one drawable shape: a union tagged by Kind, with exactly that field set.
type View struct {
	Kind Kind `json:"kind"`
	// Heading names the view when a bay shows several.
	Heading string `json:"heading,omitempty"`
	List    *List  `json:"list,omitempty"`
	Card    *Card  `json:"card,omitempty"`
	Chart   *Chart `json:"chart,omitempty"`
	Video   *Video `json:"video,omitempty"`
	Tasks   *Tasks `json:"tasks,omitempty"`
}

// Empty reports whether the view has nothing to draw.
func (v View) Empty() bool {
	switch v.Kind {
	case KindList:
		return len(v.List.Items) == 0
	case KindTasks:
		return len(v.Tasks.Items) == 0
	case KindChart:
		return len(v.Chart.Lines) == 0
	case KindDocument:
		return v.Card.Text == ""
	}
	return false
}
