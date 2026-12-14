package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWindowChoices(t *testing.T) {
	pf := filepath.Join(t.TempDir(), "Program Files")
	roots := []string{pf}
	candidate := filepath.Join(pf, "Blender Foundation", "Blender 4.2", "blender.exe")
	r, ok := windowTarget(candidate, roots)
	if !ok || r.name != "Blender" {
		t.Fatal(r)
	}
	writeImage(t, candidate)
	actual, _ := mergeEntries([]entry{r}, os.Stat)
	if len(actual) != 1 || actual[0].checked {
		t.Fatal("discovery selected an app")
	}
	second := filepath.Join(pf, "Blender Foundation", "Blender 4.3", "blender.exe")
	writeImage(t, second)
	other, _ := windowTarget(second, roots)
	actual, unavailable := mergeEntries([]entry{r, other}, os.Stat)
	if len(actual) != 0 || len(unavailable) != 1 {
		t.Fatal("ambiguous version")
	}
	for _, p := range []string{"Other/blender.exe", "Microsoft/Edge/Application/msedge.exe", "ChatGPT/ChatGPT.exe", "Inkscape/bin/FocusRelayWeb.exe", "Blender Foundation/Blender 4.2/updater.exe", "steamapps/common/Foo/Engine/Binaries/Win64/Engine-Win64-Shipping.exe", "steamapps/common/Foo/Title/Binaries/Win64/Other-Win64-Shipping.exe"} {
		if v, ok := windowTarget(filepath.Join(pf, p), roots); ok {
			t.Fatal(p, v)
		}
	}
	if _, ok := windowTarget(filepath.Join(pf, "steamapps/common/Sample/Project/Binaries/Win64/Project-Win64-Shipping.exe"), roots); !ok {
		t.Fatal("private game image")
	}
}
