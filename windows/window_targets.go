package main

import (
	"path/filepath"
	"regexp"
	"strings"
)

var windowSources = map[string]bool{}

// Each desktop rule names the product's primary image relative to an install
// root. Version components only match the named product's own version folder.
var ownerLayouts = []struct {
	name   string
	layout *regexp.Regexp
}{
	{"Blender", regexp.MustCompile(`^blender foundation/blender [0-9]+(\.[0-9]+){1,2}/blender\.exe$`)},
	{"Krita", regexp.MustCompile(`^krita( \(x64\))?/bin/krita\.exe$`)},
	{"Inkscape", regexp.MustCompile(`^inkscape/bin/inkscape\.exe$`)},
	{"GIMP", regexp.MustCompile(`^gimp [23]/bin/gimp-[23]\.0\.exe$`)},
	{"DaVinci Resolve", regexp.MustCompile(`^blackmagic design/davinci resolve/resolve\.exe$`)},
	{"Adobe Photoshop", regexp.MustCompile(`^adobe/adobe photoshop 20[0-9]{2}/photoshop\.exe$`)},
	{"Adobe Premiere Pro", regexp.MustCompile(`^adobe/adobe premiere pro 20[0-9]{2}/adobe premiere pro\.exe$`)},
	{"Adobe Illustrator", regexp.MustCompile(`^adobe/adobe illustrator 20[0-9]{2}/support files/contents/windows/illustrator\.exe$`)},
	{"MuseScore Studio", regexp.MustCompile(`^musescore 4/bin/musescore4\.exe$`)},
	{"REAPER", regexp.MustCompile(`^reaper( \(x64\))?/reaper\.exe$`)},
	{"Figma", regexp.MustCompile(`^figma/app-[0-9]+(\.[0-9]+){1,3}/figma\.exe$`)},
	{"Postman", regexp.MustCompile(`^postman/app-[0-9]+(\.[0-9]+){1,3}/postman\.exe$`)},
	{"GitHub Desktop", regexp.MustCompile(`^githubdesktop/app-[0-9]+(\.[0-9]+){1,3}/githubdesktop\.exe$`)},
	{"Joplin", regexp.MustCompile(`^joplin/joplin\.exe$`)},
	{"Anki", regexp.MustCompile(`^anki/anki\.exe$`)},
	{"Audible", regexp.MustCompile(`^audible/audible\.exe$`)},
}

// Some Steam games have a dedicated Unreal shipping binary. Restrict to
// the title's private Binaries directory; never select a shared engine host.
var shipping = regexp.MustCompile(`(?i)/steamapps/common/([^/]+)/([a-z0-9_-]+)/binaries/win64/([a-z0-9_-]+)-win64-shipping\.exe$`)

func windowTarget(path string, roots []string) (entry, bool) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return entry{}, false
	}
	for _, part := range strings.Split(strings.ToLower(filepath.ToSlash(path)), "/") {
		switch part {
		case "windowsapps", "systemapps", "windows", "system32", "syswow64", "wbem":
			return entry{}, false
		}
	}
	for _, root := range roots {
		if !filepath.IsAbs(root) {
			continue
		}
		rel, e := filepath.Rel(root, path)
		if e != nil || !filepath.IsLocal(rel) {
			continue
		}
		suffix := strings.ToLower(filepath.ToSlash(rel))
		for _, rule := range ownerLayouts {
			if rule.layout.MatchString(suffix) {
				return entry{name: rule.name, path: path}, true
			}
		}
	}
	m := shipping.FindStringSubmatch(filepath.ToSlash(path))
	if m != nil && strings.EqualFold(m[2], m[3]) {
		title, protected := visibleName(m[1])
		if title == "" || protected {
			return entry{}, false
		}
		for _, word := range []string{"editor", "engine", "host", "launcher", "helper", "crash", "service", "setup", "anticheat", "protect", "focusrelay", "chatgpt", "msedge"} {
			if strings.Contains(strings.ToLower(m[2]), word) {
				return entry{}, false
			}
		}
		return entry{name: title + " (Steam game)", path: path}, true
	}
	return entry{}, false
}
