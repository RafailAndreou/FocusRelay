package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUnlistedExplicitBinding(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "Pear Notebook", "PearNotebook.exe")
	writeImage(t, path)
	meta := productInfo{"Pear Notebook", "Pear Orchard Labs", "PearNotebook.exe", "Desktop notebook"}
	images := []string{path}
	p := &bindProbe{[]string{root}, func() []string { return images }, os.Stat, func(string) (productInfo, error) { return meta, nil }}
	old, oldOffers := bindingProbe, offered
	defer func() { bindingProbe = old; offered = oldOffers }()
	bindingProbe = p
	offered = map[string]bool{}
	d := desktopSession{}
	c := controller{t.TempDir(), "secret", &d, func() {}}
	opt, _ := p.options(nil)
	if len(opt) != 1 || opt[0].Token == "" {
		t.Fatal(opt)
	}
	token := opt[0].Token
	if _, e := c.bindingRequest("bind", token); e == nil {
		t.Fatal("bind without list")
	}
	c.bindingRequest("list", "")
	images = nil
	if _, e := c.bindingRequest("bind", token); e == nil {
		t.Fatal("bound closed window")
	}
	images = []string{path}
	c.bindingRequest("list", "")
	other := filepath.Join(root, "Another", "Pear Notebook", "PearNotebook.exe")
	writeImage(t, other)
	images = append(images, other)
	if _, e := c.bindingRequest("bind", token); e == nil {
		t.Fatal("ambiguous owner")
	}
	images = images[:1]
	c.bindingRequest("list", "")
	if _, e := c.bindingRequest("bind", token); e != nil || len(d.choices) != 1 || d.choices[0].checked || status(c.dir, nowMs()).Active {
		t.Fatal(e, d)
	}
	var reopened desktopSession
	p.restore(c.dir, &reopened)
	if len(reopened.choices) != 1 || reopened.choices[0].checked {
		t.Fatal("not restored safely")
	}
	if e := os.Rename(path, path+".old"); e != nil {
		t.Fatal(e)
	}
	writeImage(t, path)
	reopened = desktopSession{}
	p.restore(c.dir, &reopened)
	if len(reopened.choices) != 0 {
		t.Fatal("restored replaced image")
	}
	for _, host := range []string{"msedge", "ChatGPT", "FocusRelayWeb", "javaw", "ApplicationFrameHost", "WindowsTerminal", "electron", "SecurityService"} {
		o, _ := p.inspectTarget(filepath.Join(root, host, host+".exe"))
		if o.Token != "" {
			t.Fatal(host)
		}
	}
	meta.Original = "electron.exe"
	o, _ := p.inspectTarget(path)
	if o.Token != "" {
		t.Fatal("renamed shared engine")
	}
}
func TestAbsentPlaceholders(t *testing.T) {
	records := []entry{{name: "Optional Windows App", path: "missing"}, {name: "Present app", path: "actual"}}
	skipped := []unavailableApp{{"Optional Windows App", "stale"}, {"Present app", "ambiguous"}}
	kept := evidencedReasons(skipped, records, nil, func(path string) bool { return path == "actual" })
	if len(kept) != 1 || kept[0].Name != "Present app" {
		t.Fatal(kept)
	}
	visible := presentationApps([]string{"ChatGPT", "Reader"}, nil, nil)
	if len(visible) != 2 || visible[0].Name != "ChatGPT" {
		t.Fatal(visible)
	}
}
