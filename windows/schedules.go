package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type schedule struct {
	NextLabel string            `json:"nextLabel,omitempty"`
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Minutes   int64             `json:"minutes"`
	Apps      []string          `json:"apps"`
	Pins      map[string]string `json:"pins,omitempty"`
	At        string            `json:"at"`
	Days      int               `json:"days"`
	Enabled   bool              `json:"enabled"`
	Armed     int64             `json:"armed"`
	Last      string            `json:"last"`
	Next      int64             `json:"next,omitempty"`
}
type scheduleEdit struct {
	Action  string   `json:"action"`
	ID      string   `json:"id,omitempty"`
	Name    string   `json:"name,omitempty"`
	Minutes int64    `json:"minutes,omitempty"`
	Apps    []string `json:"apps,omitempty"`
	At      string   `json:"at,omitempty"`
	Days    int      `json:"days,omitempty"`
}
type scheduleBook struct {
	dir   string
	rows  []schedule
	prev  time.Time
	clock func() time.Time
	fault string
}

var planner *scheduleBook

func validRule(s schedule) bool {
	_, err := time.Parse("15:04", s.At)
	return len(s.At) == 5 && err == nil && s.Days > 0 && s.Days < 128 && s.Minutes >= 1 && s.Minutes <= 120 && len(s.Name) > 0 && len(s.Name) <= 192 && len(s.Apps) <= 64
}
func openBook(dir string, clock func() time.Time) *scheduleBook {
	b := &scheduleBook{dir: dir, clock: clock}
	data, e := os.ReadFile(filepath.Join(dir, "schedules-v1.json"))
	if os.IsNotExist(e) {
		return b
	}
	if e != nil || len(data) > 262144 || strict(data, &b.rows) != nil || len(b.rows) > 32 {
		b.fault = "Local schedules could not be read."
	}
	ids := map[string]bool{}
	for _, r := range b.rows {
		if !validRule(r) || !validID.MatchString(r.ID) || ids[r.ID] || len(r.Apps) != len(r.Pins) {
			b.fault = "Local schedule data is invalid."
		}
		ids[r.ID] = true
	}
	if b.fault != "" {
		b.rows = nil
	}
	return b
}
func (b *scheduleBook) save(rows []schedule) error {
	if b.fault != "" {
		return errors.New(b.fault)
	}
	if err := os.MkdirAll(b.dir, 0700); err != nil {
		return err
	}
	f, e := os.CreateTemp(b.dir, "schedules-*.tmp")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	e = json.NewEncoder(f).Encode(rows)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e == nil {
		e = os.Rename(f.Name(), filepath.Join(b.dir, "schedules-v1.json"))
	}
	if e == nil {
		b.rows = rows
	}
	return e
}

// Identify the discovery-time file and recheck it before every scheduled start.
func pinsFor(names []string, choices []choice) (map[string]string, error) {
	pins := map[string]string{}
	for _, name := range names {
		for _, c := range choices {
			if c.label != name {
				continue
			}
			id, err := scheduleFileID(c)
			if err == nil {
				pins[name] = fmt.Sprintf("%x", sha256.Sum256([]byte(strings.ToLower(c.path)+"|"+id)))
			}
			break
		}
		if pins[name] == "" {
			return nil, errors.New("An app in this preset is unavailable or has changed.")
		}
	}
	if len(pins) != len(names) {
		return nil, errors.New("Duplicate app in preset.")
	}
	return pins, nil
}
func (b *scheduleBook) edit(q scheduleEdit, d *desktopSession) error {
	rows := append([]schedule(nil), b.rows...)
	if q.Action == "create" {
		if len(rows) >= 32 {
			return errors.New("The limit is 32 schedules.")
		}
		id, e := identifier()
		if e != nil {
			return e
		}
		r := schedule{ID: id, Name: strings.TrimSpace(q.Name), Minutes: q.Minutes, Apps: q.Apps, At: q.At, Days: q.Days}
		if !validRule(r) {
			return errors.New("Choose a saved preset, time and at least one day.")
		}
		r.Pins, e = pinsFor(r.Apps, d.choices)
		if e != nil {
			return e
		}
		return b.save(append(rows, r))
	}
	for i := range rows {
		if rows[i].ID != q.ID {
			continue
		}
		switch q.Action {
		case "enable":
			rows[i].Enabled = true
			rows[i].Armed = b.clock().UnixMilli()
		case "disable":
			rows[i].Enabled = false
		case "remove":
			rows = append(rows[:i], rows[i+1:]...)
		default:
			return errors.New("Unknown schedule action.")
		}
		return b.save(rows)
	}
	return errors.New("Schedule missing.")
}

// Resolve a wall minute with each nearby offset. Gaps have no matching
// instant. Of two matching instants at a fall-back transition, take the first.
func wall(day time.Time, at string) time.Time {
	t, e := time.Parse("15:04", at)
	if e != nil {
		return time.Time{}
	}
	y, m, d := day.Date()
	base := time.Date(y, m, d, t.Hour(), t.Minute(), 0, 0, time.UTC)
	var first time.Time
	for _, shift := range []time.Duration{-36 * time.Hour, 0, 36 * time.Hour} {
		_, offset := day.Add(shift).Zone()
		v := base.Add(-time.Duration(offset) * time.Second).In(day.Location())
		if v.Day() == d && v.Month() == m && v.Year() == y && v.Hour() == t.Hour() && v.Minute() == t.Minute() && (first.IsZero() || v.Before(first)) {
			first = v
		}
	}
	return first
}
func nextRun(r schedule, now time.Time) int64 {
	if !r.Enabled {
		return 0
	}
	for i := 0; i <= 14; i++ {
		day := now.AddDate(0, 0, i)
		if r.Days&(1<<day.Weekday()) == 0 || day.Format("2006-01-02") <= r.Last {
			continue
		}
		v := wall(day, r.At)
		if v.After(now) {
			return v.UnixMilli()
		}
	}
	return 0
}
func (b *scheduleBook) tick(c controller) {
	now := b.clock().Round(0)
	prev := b.prev
	b.prev = now
	if b.fault != "" || prev.IsZero() || !now.After(prev) || now.Sub(prev) > 2*time.Second || now.Unix()/60 == prev.Unix()/60 {
		return
	}
	date := now.Format("2006-01-02")
	rows := append([]schedule(nil), b.rows...)
	first := -1
	for i, r := range rows {
		if !r.Enabled || r.Last >= date || r.Days&(1<<now.Weekday()) == 0 || r.At != now.Format("15:04") {
			continue
		}
		due := wall(now, r.At)
		if !due.After(prev) || due.After(now) || due.UnixMilli() <= r.Armed {
			continue
		}
		rows[i].Last = date
		if first < 0 {
			first = i
		}
	}
	if first < 0 {
		return
	}
	// Consume every simultaneous occurrence durably before attempting one start.
	if e := b.save(rows); e != nil {
		b.fault = "Schedules paused because occurrence history could not be saved."
		return
	}
	r := rows[first]
	pins, e := pinsFor(r.Apps, c.desk.choices)
	if e != nil {
		return
	}
	for k, v := range pins {
		if r.Pins[k] != v {
			return
		}
	}
	if cstate := status(c.dir, nowMs()); !cstate.Available || cstate.Active {
		return
	}
	if b.clock().UnixMilli()-now.UnixMilli() > 2000 {
		return
	}
	_, _ = c.handleWithin(request{Key: c.key, Seq: 1, Op: "start", Minutes: r.Minutes, Apps: r.Apps}, func() bool {
		elapsed := b.clock().UnixMilli() - now.UnixMilli()
		return elapsed >= 0 && elapsed <= 2000
	})
}
