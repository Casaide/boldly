package demo

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/casaide/subroutine/plugin"
)

// Media is one item in the library: a film, a series, a season, an episode or a library.
type Media struct {
	ID         string     `json:"id"`
	Provider   string     `json:"provider"`
	Title      string     `json:"title"`
	Series     string     `json:"series,omitempty"`
	Type       string     `json:"type"`
	Year       int        `json:"year,omitempty"`
	Collection string     `json:"collection,omitempty"`
	Parent     string     `json:"parent,omitempty"`
	Added      *time.Time `json:"added,omitzero"`
	Overview   string     `json:"overview,omitempty"`
	Minutes    int        `json:"minutes,omitempty"`
	Season     int        `json:"season,omitempty"`
	Episode    int        `json:"episode,omitempty"`
	Played     bool       `json:"played,omitempty"`
	Resume     int        `json:"resume,omitempty"`
	Favourite  bool       `json:"favourite,omitempty"`
}

// Device is somewhere the library can play.
type Device struct {
	ID       string `json:"id"`
	Provider string `json:"provider"`
	Name     string `json:"name"`
	Client   string `json:"client,omitempty"`
	Online   bool   `json:"online"`
	Playing  string `json:"playing,omitempty"`
}

// Session is something playing on a device.
type Session struct {
	ID       string   `json:"id"`
	Provider string   `json:"provider"`
	Title    string   `json:"title"`
	Series   string   `json:"series,omitempty"`
	User     string   `json:"user"`
	Device   string   `json:"device"`
	State    string   `json:"state"`
	Progress *float64 `json:"progress,omitzero"`
	media    string
}

// Ids of a few things in the library, for tests that press on them.
const (
	FilmTide    = "film-tide"    // The Long Tide (2019), 2 h 45 min
	FilmLantern = "film-lantern" // Lantern Street (2021)
	SeriesHarb  = "series-harbour"
	EpisodeOne  = "harbour-s1e1"
)

func library() []Media {
	day := func(n int) *time.Time {
		t := time.Date(2026, 12, 1, 20, 0, 0, 0, time.UTC).AddDate(0, 0, -n)
		return &t
	}
	films := []Media{
		{ID: FilmTide, Title: "The Long Tide", Year: 2019, Minutes: 165, Overview: "A lighthouse keeper counts the days until the relief boat comes.", Added: day(1)},
		{ID: FilmLantern, Title: "Lantern Street", Year: 2021, Minutes: 104, Overview: "Two neighbours, one power cut, a very long night.", Added: day(2)},
		{ID: "film-orchard", Title: "The Orchard Line", Year: 2016, Minutes: 118, Overview: "A train timetable, an orchard and a family that won't sell either.", Added: day(5), Played: true},
		{ID: "film-paper", Title: "Paper Moons", Year: 2023, Minutes: 96, Overview: "A printer's apprentice forges the wrong thing.", Added: day(8)},
		{ID: "film-north", Title: "North of Nowhere", Year: 2012, Minutes: 131, Overview: "The last bus out of a town that isn't on the map.", Added: day(13)},
	}
	for i := range films {
		films[i].Type, films[i].Parent, films[i].Collection = "movie", "lib-films", "Films"
	}
	out := []Media{
		{ID: "lib-films", Title: "Films", Type: "library"},
		{ID: "lib-series", Title: "Series", Type: "library"},
	}
	out = append(out, films...)
	out = append(out,
		Media{ID: SeriesHarb, Title: "Harbour Lights", Type: "series", Year: 2024, Parent: "lib-series", Overview: "A harbour town, its ferry and everyone who misses it.", Added: day(3)},
		Media{ID: "harbour-s1", Title: "Season 1", Type: "season", Season: 1, Series: "Harbour Lights", Parent: SeriesHarb},
	)
	for e, t := range []string{"The Last Ferry", "Low Water", "Fog Bell"} {
		out = append(out, Media{ID: fmt.Sprintf("harbour-s1e%d", e+1), Title: t, Type: "episode", Series: "Harbour Lights", Season: 1, Episode: e + 1, Minutes: 48, Parent: "harbour-s1", Added: day(3 + e)})
	}
	for i := range out {
		out[i].Provider = Films
	}
	return out
}

func (d *Demo) item(id string) (*Media, bool) {
	for i := range d.media {
		if d.media[i].ID == id {
			m := &d.media[i]
			m.Resume = d.places[id]
			return m, true
		}
	}
	return nil, false
}

func (d *Demo) films() plugin.Func {
	return plugin.New(filmsCUE, d.verbs(Films, map[string]func(json.RawMessage) (any, error){
		"media.latest": func(p json.RawMessage) (any, error) {
			var in struct{ Limit int }
			if err := decode(p, &in); err != nil {
				return nil, err
			}
			var out []Media
			for _, m := range d.media {
				if (m.Type == "movie" || m.Type == "episode" || m.Type == "series") && m.Added != nil {
					out = append(out, m)
				}
			}
			slices.SortStableFunc(out, func(a, b Media) int { return b.Added.Compare(*a.Added) })
			if in.Limit > 0 && len(out) > in.Limit {
				out = out[:in.Limit]
			}
			return map[string]any{"media": out}, nil
		},
		"media.list": func(p json.RawMessage) (any, error) {
			var in struct {
				Type, Parent, From, Before, Search string
				Limit, Start                       int
				IDs                                []string `json:"ids"`
			}
			if err := decode(p, &in); err != nil {
				return nil, err
			}
			var out []Media
			for _, m := range d.media {
				switch {
				case in.Type != "" && m.Type != in.Type,
					in.Parent != "" && m.Parent != in.Parent,
					in.Search != "" && !strings.Contains(strings.ToLower(m.Title), strings.ToLower(in.Search)),
					in.From != "" && strings.ToLower(m.Title) < strings.ToLower(in.From),
					in.Before != "" && strings.ToLower(m.Title) >= strings.ToLower(in.Before),
					len(in.IDs) > 0 && !slices.Contains(in.IDs, m.ID):
					continue
				}
				m.Resume = d.places[m.ID]
				out = append(out, m)
			}
			slices.SortStableFunc(out, func(a, b Media) int { return strings.Compare(a.Title, b.Title) })
			total := len(out)
			if in.Start > 0 {
				out = out[min(in.Start, len(out)):]
			}
			if in.Limit > 0 && len(out) > in.Limit {
				out = out[:in.Limit]
			}
			return map[string]any{"media": out, "total": total}, nil
		},
		"media.get": func(p json.RawMessage) (any, error) {
			var in struct{ ID string }
			if err := decode(p, &in); err != nil {
				return nil, err
			}
			m, ok := d.item(in.ID)
			if !ok {
				return nil, fmt.Errorf("media %s: %w", in.ID, errNotFound)
			}
			return map[string]any{"mediaItem": m}, nil
		},
		"media.update": func(p json.RawMessage) (any, error) {
			var in struct {
				ID                string
				Played, Favourite *bool
			}
			if err := decode(p, &in); err != nil {
				return nil, err
			}
			m, ok := d.item(in.ID)
			if !ok {
				return nil, fmt.Errorf("media %s: %w", in.ID, errNotFound)
			}
			if in.Played != nil {
				m.Played = *in.Played
				delete(d.places, in.ID)
			}
			if in.Favourite != nil {
				m.Favourite = *in.Favourite
			}
			return map[string]any{}, nil
		},
		"media.play": func(p json.RawMessage) (any, error) {
			var in struct {
				ID, Device string
				Start      int
			}
			if err := decode(p, &in); err != nil {
				return nil, err
			}
			m, ok := d.item(in.ID)
			if !ok {
				return nil, fmt.Errorf("media %s: %w", in.ID, errNotFound)
			}
			for i, dv := range d.devices {
				if dv.ID != in.Device {
					continue
				}
				if !dv.Online {
					return nil, fmt.Errorf("%s is off", dv.Name)
				}
				d.devices[i].Playing = m.Title
				d.sessions = append(d.sessions, Session{ID: "s-" + dv.ID, Provider: Films, Title: m.Title, Series: m.Series, User: "you", Device: dv.Name, State: "playing", media: m.ID})
				return map[string]any{}, nil
			}
			return nil, fmt.Errorf("device %s: %w", in.Device, errNotFound)
		},
		"media.progress": func(p json.RawMessage) (any, error) {
			var in struct {
				ID, Event, Session string
				At                 int
				Paused             bool
			}
			if err := decode(p, &in); err != nil {
				return nil, err
			}
			m, ok := d.item(in.ID)
			if !ok {
				return nil, fmt.Errorf("media %s: %w", in.ID, errNotFound)
			}
			if in.Event == "stop" && m.Minutes > 0 && in.At >= m.Minutes*60*9/10 {
				m.Played = true
				delete(d.places, in.ID)
			} else {
				d.places[in.ID] = in.At
			}
			return map[string]any{}, nil
		},
		"media.scan": func(p json.RawMessage) (any, error) {
			d.scans++
			return map[string]any{}, nil
		},
		"device.list": func(json.RawMessage) (any, error) {
			out := slices.Clone(d.devices)
			for i := range out {
				out[i].Provider = Films
			}
			return map[string]any{"devices": out}, nil
		},
		"session.list": func(p json.RawMessage) (any, error) {
			var in struct{ Transcoding bool }
			if err := decode(p, &in); err != nil {
				return nil, err
			}
			out := []Session{}
			if !in.Transcoding {
				out = append(out, d.sessions...)
			}
			return map[string]any{"sessions": out}, nil
		},
		"session.pause":   d.session(func(s *Session) { s.State = "paused" }),
		"session.unpause": d.session(func(s *Session) { s.State = "playing" }),
		"session.stop":    d.session(nil),
		"link": func(p json.RawMessage) (any, error) {
			var in struct{ Username, Password string }
			if err := json.Unmarshal(p, &in); err != nil {
				return nil, err
			}
			if in.Password != Password {
				return nil, fmt.Errorf("wrong username or password")
			}
			return map[string]any{"id": "user-" + in.Username, "name": in.Username, "token": "demo-token-" + in.Username}, nil
		},
	}))
}

// Password is the one password the film library takes, for any username.
const Password = "demo-Pa55word!"

// session changes the session named in params; nil change stops it.
func (d *Demo) session(change func(*Session)) func(json.RawMessage) (any, error) {
	return func(p json.RawMessage) (any, error) {
		var in struct{ ID string }
		if err := decode(p, &in); err != nil {
			return nil, err
		}
		for i := range d.sessions {
			if d.sessions[i].ID != in.ID {
				continue
			}
			if change == nil {
				for j := range d.devices {
					if d.devices[j].Name == d.sessions[i].Device {
						d.devices[j].Playing = ""
					}
				}
				d.sessions = slices.Delete(d.sessions, i, i+1)
			} else {
				change(&d.sessions[i])
			}
			return map[string]any{}, nil
		}
		return nil, fmt.Errorf("session %s: %w", in.ID, errNotFound)
	}
}
