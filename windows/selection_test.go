package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPickerCrossSource(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "Publisher", "Orchard Writer", "bin", "Quill.exe")
	b := filepath.Join(root, "Orchard Writer", "Quill.exe")
	writeImage(t, a)
	writeImage(t, b)
	live := []string{}
	meta := productInfo{"Orchard Writer", "Orchard Labs", "Quill.exe", "Orchard Writer"}
	p := &bindProbe{[]string{root}, func() []string { return live }, os.Stat, func(string) (productInfo, error) { return meta, nil }}
	present := func(p string) bool { _, e := os.Stat(p); return e == nil }
	makeSet := func(paths ...string) *targetSet {
		s := inventorySnapshot{}
		for _, path := range paths {
			s.Apps = append(s.Apps, inventoryItem{Name: meta.Product, Path: path})
		}
		return p.prepareTargets(s, present)
	}
	set := makeSet(a, a)
	rows, opt := p.collect(nil, set)
	if len(rows) != 1 || len(opt) != 1 || rows[0].Live {
		t.Fatal(rows)
	}
	live = []string{a, a}
	if rows, opt = p.collect(nil, set); len(rows) != 1 || len(opt) != 1 || !rows[0].Live {
		t.Fatal(rows)
	}
	if _, opt = p.collect(nil, makeSet(a, b)); len(opt) != 0 {
		t.Fatal("conflicting paths")
	}
	live = nil
	for _, r := range []inventoryItem{{Name: "Other app", Path: a}, {Name: meta.Product, Path: a, Family: "store"}, {Name: "ChatGPT", Path: a}, {Name: meta.Product, Path: a + "gone.exe"}} {
		if _, opt = p.collect(nil, p.prepareTargets(inventorySnapshot{Apps: []inventoryItem{r}}, present)); len(opt) != 0 {
			t.Fatal(r)
		}
	}
	old, offers := bindingProbe, offered
	before := installedTargets.Swap(set)
	defer func() { bindingProbe = old; offered = offers; installedTargets.Store(before) }()
	bindingProbe = p
	c := controller{t.TempDir(), "secret", &desktopSession{}, func() {}}
	listed, _ := c.bindingRequest("list", "")
	token := listed.Windows[0].Token
	if e := os.Rename(a, a+".old"); e != nil {
		t.Fatal(e)
	}
	writeImage(t, a)
	if _, e := c.bindingRequest("bind", token); e == nil {
		t.Fatal("stale offer")
	}
	installedTargets.Store(makeSet(a))
	listed, _ = c.bindingRequest("list", "")
	if _, e := c.bindingRequest("bind", listed.Windows[0].Token); e != nil {
		t.Fatal(e)
	}
	var restored desktopSession
	p.restore(c.dir, &restored)
	if len(restored.choices) != 1 || restored.choices[0].checked || status(c.dir, nowMs()).Active {
		t.Fatal(restored)
	}
}
