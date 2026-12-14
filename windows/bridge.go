package main

import (
	"errors"
	"time"
)

type request struct {
	Key     string   `json:"key"`
	Seq     int      `json:"seq"`
	Op      string   `json:"op"`
	Minutes int64    `json:"minutes,omitempty"`
	Apps    []string `json:"apps,omitempty"`
}
type screen struct {
	Inventory     int              `json:"inventory"`
	WindowSources map[string]bool  `json:"windowSources,omitempty"`
	Schedules     []schedule       `json:"schedules,omitempty"`
	ScheduleError string           `json:"scheduleError,omitempty"`
	Visible       []visibleApp     `json:"visible,omitempty"`
	Unavailable   []unavailableApp `json:"unavailable,omitempty"`
	Status        Status           `json:"status"`
	Apps          []string         `json:"apps"`
	Selected      []string         `json:"selected"`
}
type controller struct {
	dir, key string
	desk     *desktopSession
	restore  func()
}

func (c controller) snapshot() screen {
	s := status(c.dir, nowMs())
	s.Device = ""
	s.Revision = 0
	r := screen{WindowSources: windowSources, Unavailable: unavailableApps, Status: s, Apps: []string{}, Selected: []string{}}
	if planner != nil {
		r.ScheduleError = planner.fault
		now := planner.clock()
		for _, item := range planner.rows {
			item.Pins = nil
			item.Next = nextRun(item, now)
			if item.Next > 0 {
				start := time.UnixMilli(item.Next).In(now.Location())
				end := start.Add(time.Duration(item.Minutes) * time.Minute)
				item.NextLabel = start.Format("Mon, Jan 2 · 15:04 MST") + " – " + end.Format("15:04 MST")
				if start.Day() != end.Day() {
					item.NextLabel += " next day"
				}
			}
			r.Schedules = append(r.Schedules, item)
		}
	}
	if targets := installedTargets.Load(); targets != nil {
		r.Inventory = len(targets.items) + 1
	}
	if rows := visibleCatalog.Load(); rows != nil {
		r.Visible = *rows
	}
	for _, a := range c.desk.choices {
		r.Apps = append(r.Apps, a.label)
		if s.Active && s.ID == c.desk.id && a.checked {
			r.Selected = append(r.Selected, a.label)
		}
	}
	return r
}
func (c controller) handle(q request) (screen, error) {
	if q.Key != c.key || q.Key == "" || q.Seq < 1 {
		return screen{}, errors.New("Invalid request")
	}
	return c.handleWithin(q, nil)
}
func (c controller) handleWithin(q request, within func() bool) (screen, error) {
	switch q.Op {
	case "status", "stop":
		if q.Minutes != 0 || q.Apps != nil {
			return screen{}, errors.New("Unexpected arguments")
		}
		if q.Op == "status" {
			return c.snapshot(), nil
		}
	case "start":
		if q.Minutes < 1 || q.Minutes > 120 {
			return screen{}, errors.New("Choose 1–120 minutes")
		}
	default:
		return screen{}, errors.New("Unknown operation")
	}
	picked := map[string]bool{}
	for _, v := range q.Apps {
		found := false
		for _, a := range c.desk.choices {
			if a.label == v {
				found = true
				break
			}
		}
		if !found || picked[v] {
			return screen{}, errors.New("Invalid app selection")
		}
		picked[v] = true
	}
	var id string
	err := change(c.dir, func(s *State, t int64) error {
		if within != nil && !within() {
			return errors.New("Scheduled minute passed")
		}
		if q.Op == "start" && s.Session.active(t) {
			return errors.New("A session is already active")
		}
		if e := local(s, q.Minutes, t); e != nil {
			return e
		}
		id = s.Session.ID
		return nil
	})
	if err != nil {
		return screen{}, err
	}
	c.restore()
	c.desk.id = id
	for i, a := range c.desk.choices {
		c.desk.choices[i].checked = picked[a.label]
	}
	return c.snapshot(), nil
}

type reply struct {
	Windows []bindOption `json:"windows,omitempty"`
	Bound   string       `json:"bound,omitempty"`
	Seq     int          `json:"seq"`
	State   screen       `json:"state"`
	Error   string       `json:"error,omitempty"`
}

func (c controller) dispatch(raw []byte) (reply, bool) {
	if len(raw) <= 512 {
		var q struct {
			Key    string `json:"key"`
			Seq    int    `json:"seq"`
			Window string `json:"window"`
			Token  string `json:"token,omitempty"`
		}
		if strict(raw, &q) == nil && q.Key == c.key && q.Seq > 0 && q.Window != "" {
			r, e := c.bindingRequest(q.Window, q.Token)
			r.Seq = q.Seq
			if e != nil {
				r.Error = e.Error()
			}
			return r, true
		}
	}
	if planner != nil && len(raw) <= 4096 {
		var edit struct {
			Key      string        `json:"key"`
			Seq      int           `json:"seq"`
			Schedule *scheduleEdit `json:"schedule"`
		}
		if strict(raw, &edit) == nil && edit.Schedule != nil && edit.Key == c.key && edit.Seq > 0 {
			r := reply{Seq: edit.Seq}
			if e := planner.edit(*edit.Schedule, c.desk); e != nil {
				r.Error = e.Error()
			}
			r.State = c.snapshot()
			return r, true
		}
	}
	var q request
	if len(raw) > 3072 || strict(raw, &q) != nil || q.Key != c.key {
		return reply{}, false
	}
	s, e := c.handle(q)
	r := reply{Seq: q.Seq, State: s}
	if e != nil {
		r.Error = e.Error()
	}
	return r, true
}
