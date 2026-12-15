package demo

import (
	"encoding/json"
	"fmt"
	"math"
	"time"

	"github.com/casaide/subroutine/plugin"
)

// Volume is a filesystem and how full it is.
type Volume struct {
	ID       string  `json:"id"`
	Provider string  `json:"provider"`
	Label    string  `json:"label"`
	Device   string  `json:"device"`
	Size     int64   `json:"size"`
	Used     int64   `json:"used"`
	Avail    int64   `json:"avail"`
	Percent  float64 `json:"percent"`
}

// The alerts the machine raises: the media disk filling up (a warning), and last night's
// backup failing (critical).
const (
	AlertID       = "disk-media-full"
	BackupAlertID = "backup-failed"
)

type check struct {
	ID       string `json:"id"`
	Provider string `json:"provider"`
	Name     string `json:"name"`
	Status   string `json:"status"`
	Summary  string `json:"summary"`
}

var metricUnits = map[string]string{"cpu": "%", "ram": "%", "load": ""}

// metricAt is a gentle, repeatable wave, so a chart has something to draw.
func metricAt(name string, t time.Time) float64 {
	base := map[string]float64{"cpu": 22, "ram": 61, "load": 0.8}[name]
	return math.Round((base+base*0.3*math.Sin(float64(t.Unix())/600))*10) / 10
}

func (d *Demo) machine() plugin.Func {
	checks := func(items ...check) (any, error) {
		for i := range items {
			items[i].Provider = Machine
		}
		return map[string]any{"checks": items}, nil
	}
	none := func(p json.RawMessage) error { return decode(p, &struct{}{}) }
	return plugin.New(machineCUE, d.verbs(Machine, map[string]func(json.RawMessage) (any, error){
		"alert.list": func(p json.RawMessage) (any, error) {
			if err := none(p); err != nil {
				return nil, err
			}
			out := []map[string]any{}
			if d.alerting {
				out = append(out, map[string]any{"id": AlertID, "provider": Machine, "name": "disk_space_media", "subject": "Media", "status": "warning",
					"value": 94, "unit": "%", "info": "The media disk is 94% full", "since": time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC), "acked": d.acked[AlertID]},
					map[string]any{"id": BackupAlertID, "provider": Machine, "name": "backup_failed", "subject": "Backups", "status": "critical",
						"info": "Last night's backup failed", "since": time.Date(2026, 12, 2, 3, 0, 0, 0, time.UTC), "acked": d.acked[BackupAlertID]})
			}
			return map[string]any{"alerts": out}, nil
		},
		"alert.update": func(p json.RawMessage) (any, error) {
			var in struct {
				ID           string
				Ack          *bool
				SilenceHours *int
			}
			if err := decode(p, &in); err != nil {
				return nil, err
			}
			if in.ID != AlertID && in.ID != BackupAlertID {
				return nil, fmt.Errorf("alert %s: %w", in.ID, errNotFound)
			}
			if in.Ack != nil {
				d.acked[in.ID] = *in.Ack
			}
			return map[string]any{}, nil
		},
		"alert.clear": func(p json.RawMessage) (any, error) {
			clear(d.acked)
			return map[string]any{}, none(p)
		},
		"metric.get": func(p json.RawMessage) (any, error) {
			var in struct {
				Name    string
				Seconds int
			}
			if err := decode(p, &in); err != nil {
				return nil, err
			}
			unit, ok := metricUnits[in.Name]
			if !ok {
				return nil, fmt.Errorf("metric %s: %w", in.Name, errNotFound)
			}
			now := d.now()
			return map[string]any{"metric": map[string]any{"name": in.Name, "provider": Machine, "unit": unit, "value": metricAt(in.Name, now), "at": now}}, nil
		},
		"metric.series": func(p json.RawMessage) (any, error) {
			var in struct {
				Name    string
				Seconds int
			}
			if err := decode(p, &in); err != nil {
				return nil, err
			}
			unit, ok := metricUnits[in.Name]
			if !ok {
				return nil, fmt.Errorf("metric %s: %w", in.Name, errNotFound)
			}
			if in.Seconds <= 0 {
				in.Seconds = 600
			}
			now := d.now().Truncate(time.Second)
			var times []int64
			var values []float64
			for s := in.Seconds; s >= 0; s -= max(1, in.Seconds/60) {
				t := now.Add(-time.Duration(s) * time.Second)
				times, values = append(times, t.Unix()), append(values, metricAt(in.Name, t))
			}
			return map[string]any{"series": map[string]any{"name": in.Name, "provider": Machine, "unit": unit, "times": times,
				"dimensions": []map[string]any{{"name": in.Name, "values": values}}}}, nil
		},
		"volume.list": func(p json.RawMessage) (any, error) {
			out := make([]Volume, len(d.volumes))
			for i, v := range d.volumes {
				v.Provider = Machine
				out[i] = v
			}
			return map[string]any{"volumes": out}, none(p)
		},
		"disk.list": func(json.RawMessage) (any, error) {
			return checks(check{ID: "disk-a", Name: "Disk A", Status: "ok", Summary: "healthy, 31 °C"},
				check{ID: "disk-b", Name: "Disk B", Status: "warning", Summary: "1 pending sector"})
		},
		"array.list": func(json.RawMessage) (any, error) {
			return checks(check{ID: "md0", Name: "Media mirror", Status: "ok", Summary: "2 of 2 disks in step"})
		},
		"link.list": func(json.RawMessage) (any, error) {
			return checks(check{ID: "eth0", Name: "Wired", Status: "ok", Summary: "1 Gbit/s"})
		},
		"service.list": func(json.RawMessage) (any, error) {
			return checks(check{ID: "backup", Name: "Backups", Status: "ok", Summary: "last ran at 03:00"})
		},
		"process.list": func(p json.RawMessage) (any, error) {
			var in struct{ Limit int }
			if err := decode(p, &in); err != nil {
				return nil, err
			}
			return map[string]any{"processes": []map[string]any{{"id": "films", "provider": Machine, "cpu": 12.5}, {"id": "backup", "provider": Machine, "cpu": 3.1}}}, nil
		},
	}))
}
