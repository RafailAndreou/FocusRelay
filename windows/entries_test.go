package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstallerEntries(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "GOG Galaxy", "Games", "Northbound")
	image := filepath.Join(dir, "bin", "x64", "northbound.exe")
	writeImage(t, image)
	custom := filepath.Join(base, "Work Apps", "Mozilla Firefox", "firefox.exe")
	writeImage(t, custom)
	game := gogEntry("Northbound", dir, image)
	ff := machineEntry("Firefox", `"`+custom+`"`, "Mozilla Firefox/firefox.exe")
	choices, rejected := mergeEntries([]entry{game, game, ff}, os.Stat)
	if len(choices) != 2 || len(rejected) != 0 {
		t.Fatal(choices, rejected)
	}
	for _, bad := range []entry{gogEntry("Game", dir, custom), gogEntry("Game", dir, "dosbox.exe"), gogEntry("Game", dir, "game.lnk"), gogEntry("Game", dir, "../bin/game.exe"), machineEntry("Firefox", filepath.Join(base, "Other", "firefox.exe"), "Mozilla Firefox/firefox.exe"), machineEntry("Firefox", custom+" --new-window", "Mozilla Firefox/firefox.exe")} {
		if bad.reason == "" {
			t.Fatal("accepted unsafe record", bad)
		}
	}
	other := filepath.Join(base, "Other", "Mozilla Firefox", "firefox.exe")
	writeImage(t, other)
	choices, rejected = mergeEntries([]entry{ff, machineEntry("Firefox", other, "Mozilla Firefox/firefox.exe")}, os.Stat)
	if len(choices) != 0 || len(rejected) != 1 {
		t.Fatal("ambiguous registration", choices, rejected)
	}
}
