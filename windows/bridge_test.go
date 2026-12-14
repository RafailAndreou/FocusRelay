package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSurface(t *testing.T) {
	dir := t.TempDir()
	d := desktopSession{choices: []choice{{label: "Steam"}}}
	c := controller{dir, "key", &d, func() {}}
	for _, q := range []request{{"bad", 1, "start", 1, nil}, {"key", 1, "start", 121, nil}, {"key", 1, "start", 0, nil}, {"key", 1, "start", 1, []string{"Other"}}, {"key", 1, "start", 1, []string{"Steam", "Steam"}}, {"key", 1, "stop", 1, nil}, {"key", 1, "exec", 0, nil}} {
		if _, e := c.handle(q); e == nil {
			t.Fatal(q)
		}
	}
	if _, e := os.Stat(filepath.Join(dir, "state.json")); !os.IsNotExist(e) {
		t.Fatal("unexpected mutation")
	}
	r, e := c.handle(request{"key", 2, "start", 1, []string{"Steam"}})
	if e != nil || !r.Status.Active || len(r.Selected) != 1 || r.Selected[0] != "Steam" {
		t.Fatal(r, e)
	}
	if _, e = c.handle(request{"key", 3, "start", 2, nil}); e == nil {
		t.Fatal("repeat start")
	}
	if status(dir, r.Status.End).Active {
		t.Fatal("expiry")
	}
	r, e = c.handle(request{"key", 4, "stop", 0, nil})
	if e != nil || r.Status.Active || len(r.Selected) != 0 {
		t.Fatal("stop")
	}
	if _, ok := c.dispatch([]byte(`{"key":"key","seq":5,"op":"start","path":"other"}`)); ok {
		t.Fatal("unexpected field")
	}
}
