package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInventoryEvidence(t *testing.T) {
	d := t.TempDir()
	file := filepath.Join(d, "writer.exe")
	writeImage(t, file)
	existing := func(p string) bool { _, e := os.Stat(p); return e == nil }
	snapshot := inventorySnapshot{Families: []string{"present_package"}, Apps: []inventoryItem{
		{Name: "Missing built-in", Family: "missing_package"}, {Name: "Stale shortcut", Path: filepath.Join(d, "gone.exe")},
		{Name: "Real Writer", Path: file}, {Name: "Real Writer", Path: file}, {Name: "Packaged Reader", Family: "present_package"},
	}}
	rows := installedRows(snapshot, []string{"ChatGPT", "msedge", "FocusRelayWeb"}, nil, nil, existing)
	if len(rows) != 4 || !rows[0].Protected || !rows[1].Protected || rows[2].Name != "Packaged Reader" || rows[3].Name != "Real Writer" {
		t.Fatal(rows)
	}
	c := controller{d, "test", &desktopSession{}, func() {}}
	for _, r := range rows {
		if _, e := c.handle(request{"test", 1, "start", 1, []string{r.Name}}); e == nil {
			t.Fatal("display entry selectable")
		}
	}
	records := []entry{{name: "Microsoft Word", path: filepath.Join(d, "Office16", "WINWORD.EXE")}}
	if len(evidencedReasons([]unavailableApp{{"Microsoft Word", "missing"}}, records, nil, existing)) != 0 {
		t.Fatal("absent catalog entry")
	}
}
