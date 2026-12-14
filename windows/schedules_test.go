package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestScheduleBoundaries(t *testing.T) {
	zone, e := time.LoadLocation("America/New_York")
	if e != nil {
		t.Fatal(e)
	}
	spring := time.Date(2026, 3, 8, 12, 0, 0, 0, zone)
	if !wall(spring, "02:30").IsZero() {
		t.Fatal("nonexistent minute")
	}
	fall := time.Date(2026, 11, 1, 12, 0, 0, 0, zone)
	if v := wall(fall, "01:30"); v.UTC().Hour() != 5 {
		t.Fatal("not first repeated minute", v)
	}
	n := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	r := schedule{Enabled: true, Days: 1 << time.Tuesday, At: "09:00"}
	if nextRun(r, n) != n.Add(24*time.Hour).UnixMilli() {
		t.Fatal("weekday")
	}
}
func TestScheduleLifecycle(t *testing.T) {
	for _, mode := range []string{"due", "closed", "asleep", "manual", "changed", "disabled", "duplicate"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			now := time.Date(2026, 12, 8, 8, 59, 58, 0, time.UTC)
			clock := func() time.Time { return now }
			b := openBook(root, clock)
			path := filepath.Join(root, "game.exe")
			writeImage(t, path)
			info, _ := os.Stat(path)
			d := desktopSession{choices: []choice{{"Game", path, info, false}}}
			c := controller{root, "key", &d, func() {}}
			add := scheduleEdit{Action: "create", Name: "Study", Minutes: 3, Apps: []string{"Game"}, At: "09:00", Days: 127}
			if e := b.edit(add, &d); e != nil || b.rows[0].Enabled {
				t.Fatal("create", e)
			}
			if mode != "disabled" {
				if e := b.edit(scheduleEdit{Action: "enable", ID: b.rows[0].ID}, &d); e != nil {
					t.Fatal(e)
				}
			}
			if mode == "duplicate" {
				if e := b.edit(add, &d); e != nil {
					t.Fatal(e)
				}
				if e := b.edit(scheduleEdit{Action: "enable", ID: b.rows[1].ID}, &d); e != nil {
					t.Fatal(e)
				}
			}
			b = openBook(root, clock)
			b.tick(c)
			now = now.Add(time.Second)
			b.tick(c)
			if mode == "closed" {
				b = openBook(root, clock)
			}
			if mode == "asleep" {
				now = now.Add(15 * time.Second)
			}
			if mode == "changed" {
				if e := os.Rename(path, path+".old"); e != nil {
					t.Fatal(e)
				}
				writeImage(t, path)
			}
			manualID := ""
			if mode == "manual" {
				res, e := c.handle(request{"key", 1, "start", 20, nil})
				if e != nil {
					t.Fatal(e)
				}
				manualID = res.Status.ID
			}
			now = now.Add(time.Second)
			b.tick(c)
			got := status(root, nowMs())
			if mode == "manual" {
				if got.ID != manualID {
					t.Fatal("interrupted manual session")
				}
			} else if got.Active != (mode == "due" || mode == "duplicate") {
				t.Fatal("unexpected start", got)
			}
			if mode == "duplicate" && b.rows[1].Last == "" {
				t.Fatal("second occurrence not consumed")
			}
			if got.Active {
				_, e := c.handle(request{"key", 2, "stop", 0, nil})
				if e != nil {
					t.Fatal(e)
				}
				b = openBook(root, clock)
				now = now.Add(-time.Second)
				b.tick(c)
				now = now.Add(time.Second)
				b.tick(c)
				if status(root, nowMs()).Active {
					t.Fatal("replayed occurrence")
				}
			}
		})
	}
}
