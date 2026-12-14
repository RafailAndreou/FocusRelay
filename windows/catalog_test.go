package main

import (
	"os"
	"path/filepath"
	"testing"
)

func writeImage(t *testing.T, p string) {
	t.Helper()
	if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(p, []byte("inert"), 0600); e != nil {
		t.Fatal(e)
	}
}
func TestBoundedCatalog(t *testing.T) {
	base := t.TempDir()
	r := map[string]string{"ProgramFiles": filepath.Join(base, "pf"), "ProgramFiles(x86)": filepath.Join(base, "pf86"), "LOCALAPPDATA": base}
	steam := filepath.Join(r["ProgramFiles(x86)"], "Steam", "steam.exe")
	writeImage(t, steam)
	writeImage(t, filepath.Join(base, "unknown", "steam.exe"))
	writeImage(t, filepath.Join(base, "system32", "taskmgr.exe"))
	d := filepath.Join(base, "Discord")
	writeImage(t, filepath.Join(d, "app-1.2.3", "Discord.exe"))
	items, _ := mergeEntries(standardEntries(r, os.Stat), os.Stat)
	if len(items) != 2 || items[0].label != "Discord" || items[1].label != "Steam" || items[0].checked || items[1].checked {
		t.Fatal(items)
	}
	writeImage(t, filepath.Join(d, "app-1.2.4", "Discord.exe"))
	writeImage(t, filepath.Join(r["ProgramFiles"], "Steam", "steam.exe"))
	if x, blocked := mergeEntries(append(standardEntries(r, os.Stat), entry{name: "Steam", path: steam}), os.Stat); len(x) != 0 || len(blocked) != 2 {
		t.Fatal("ambiguous targets", x)
	}
}
func TestSelectionIdentity(t *testing.T) {
	p := filepath.Join(t.TempDir(), "fixture.exe")
	writeImage(t, p)
	f, _ := os.Stat(p)
	d := desktopSession{"id", []choice{{"fixture", p, f, false}}}
	s := Status{Active: true, ID: "id", Start: 900, End: 1100}
	if d.matches(s, 1000, p, f) {
		t.Fatal("unchecked target")
	}
	d.choices[0].checked = true
	if !d.matches(s, 1000, p, f) || d.matches(s, 1100, p, f) || d.matches(Status{}, 1000, p, f) {
		t.Fatal("session boundary")
	}
	q := filepath.Join(t.TempDir(), "fixture.exe")
	writeImage(t, q)
	other, _ := os.Stat(q)
	if d.matches(s, 1000, q, other) || d.matches(s, 1000, p, other) {
		t.Fatal("substitution")
	}
}
