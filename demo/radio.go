package demo

import (
	_ "embed"
	"encoding/json"
	"errors"

	"github.com/casaide/subroutine/plugin"
)

//go:embed radio.cue
var radioCUE []byte

// Radio is the name of the demo radio plugin.
const Radio = "radio"

// Nearby is something a radio scan hears: its address, maybe a name, and how loud it is.
type Nearby struct {
	Address string `json:"address"`
	Name    string `json:"name,omitempty"`
	RSSI    int    `json:"rssi"`
}

// nearby is what the scan hears, loudest first; four of them don't say their name.
var nearby = []Nearby{
	{"F4:03:2A:9C:11:B0", "Living room TV", -55}, {"A1:22:3B:4C:5D:01", "Earbuds", -41},
	{"A1:22:3B:4C:5D:02", "Watch", -48}, {"A1:22:3B:4C:5D:03", "Kitchen speaker", -58},
	{"4C:21:00:00:00:01", "", -63}, {"A1:22:3B:4C:5D:04", "Car", -66},
	{"A1:22:3B:4C:5D:05", "Bedroom TV", -69}, {"A1:22:3B:4C:5D:06", "Phone", -71},
	{"9A:0E:00:00:00:01", "", -74}, {"A1:22:3B:4C:5D:07", "Key tag", -78},
	{"33:B7:00:00:00:01", "", -83}, {"7D:52:00:00:00:01", "", -86},
}

func (d *Demo) radio() plugin.Func {
	none := func(p json.RawMessage) error { return decode(p, &struct{}{}) }
	return plugin.New(radioCUE, d.verbs(Radio, map[string]func(json.RawMessage) (any, error){
		"radio.scan": func(p json.RawMessage) (any, error) {
			return map[string]any{"devices": nearby}, none(p)
		},
		"radio.off": func(json.RawMessage) (any, error) {
			return nil, errors.New("the radio is switched off")
		},
	}))
}
