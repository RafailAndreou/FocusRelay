package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

// App Paths records are read from the machine installer registry. Require both
// the registered image and its product layout before binding a file identity.
var desktopEntries = []struct{ name, key, suffix string }{
	{"Firefox", "firefox.exe", "Mozilla Firefox/firefox.exe"},
	{"Thunderbird", "thunderbird.exe", "Mozilla Thunderbird/thunderbird.exe"},
	{"Microsoft Word", "winword.exe", "Office16/WINWORD.EXE"},
	{"Microsoft Excel", "excel.exe", "Office16/EXCEL.EXE"},
	{"Microsoft PowerPoint", "powerpnt.exe", "Office16/POWERPNT.EXE"},
	{"Microsoft Outlook (classic)", "outlook.exe", "Office16/OUTLOOK.EXE"},
	{"Adobe Acrobat", "acrobat.exe", "Acrobat/Acrobat.exe"},
	{"Audacity", "audacity.exe", "Audacity/Audacity.exe"},
	{"VLC media player", "vlc.exe", "VideoLAN/VLC/vlc.exe"},
	{"Steam", "steam.exe", "Steam/steam.exe"},
	{"Paint.NET", "paintdotnet.exe", "paint.net/paintdotnet.exe"},
	{"7-Zip File Manager", "7zFM.exe", "7-Zip/7zFM.exe"},
}

type entry struct{ name, path, reason string }
type unavailableApp struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

var unavailableApps []unavailableApp

func machineEntry(name, value, suffix string) entry {
	value = strings.TrimSpace(value)
	if len(value) > 1 && value[0] == '"' && value[len(value)-1] == '"' {
		value = value[1 : len(value)-1]
	}
	if !filepath.IsAbs(value) || filepath.Clean(value) != value || !strings.HasSuffix(strings.ToLower(value), string(filepath.Separator)+strings.ToLower(filepath.FromSlash(suffix))) {
		return entry{name: name, reason: "The registered path does not match the expected product installation."}
	}
	return entry{name: name, path: value}
}

// The trusted machine installer record identifies a game's main image.
// Only a dedicated GOG game folder and ordinary game binaries are supported.
func gogEntry(name, dir, exe string) entry {
	name = strings.TrimSpace(name)
	if len(name) == 0 || len(name) > 100 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return entry{name: "Unidentified GOG game", reason: "The record has no usable game name."}
	}
	e := entry{name: name + " (GOG)", reason: "The installer did not identify a main executable in a dedicated GOG Games folder."}
	parent := filepath.Dir(dir)
	dedicated := strings.EqualFold(filepath.Base(parent), "GOG Games") || (strings.EqualFold(filepath.Base(parent), "Games") && strings.EqualFold(filepath.Base(filepath.Dir(parent)), "GOG Galaxy"))
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir || !dedicated || exe == "" || filepath.Clean(exe) != exe {
		return e
	}
	if !filepath.IsAbs(exe) {
		exe = filepath.Join(dir, exe)
	}
	if filepath.Clean(exe) != exe {
		return e
	}
	rel, err := filepath.Rel(dir, exe)
	if err != nil || !filepath.IsLocal(rel) || !strings.EqualFold(filepath.Ext(rel), ".exe") {
		return e
	}
	sub := strings.ToLower(filepath.ToSlash(filepath.Dir(rel)))
	switch sub {
	case ".", "bin", "bin/x64", "bin/x86", "binaries/win64", "binaries/win32":
	default:
		return e
	}
	file := strings.ToLower(filepath.Base(rel))
	for _, s := range []string{"setup", "install", "unins", "helper", "admin", "service", "crash", "anticheat", "anti-cheat", "protect", "updat", "redist", "launcher", "dosbox", "scummvm", "rundll", "powershell", "cmd.exe", "security", "galaxy", "support"} {
		if strings.Contains(file, s) {
			e.reason = "This installer entry points to a helper or shared runtime."
			return e
		}
	}
	return entry{name: e.name, path: exe}
}

func mergeEntries(records []entry, inspect func(string) (os.FileInfo, error)) ([]choice, []unavailableApp) {
	groups := map[string][]entry{}
	for _, r := range records {
		groups[r.name] = append(groups[r.name], r)
	}
	var choices []choice
	var skipped []unavailableApp
	for name, group := range groups {
		var pick *choice
		reason := ""
		for _, r := range group {
			if r.reason != "" {
				reason = r.reason
				break
			}
			f, err := inspect(r.path)
			if err != nil || f == nil || !f.Mode().IsRegular() {
				reason = "The executable is missing, redirected or could not be verified."
				break
			}
			if pick != nil && (!strings.EqualFold(pick.path, r.path) || !os.SameFile(pick.file, f)) {
				reason = "Multiple installations match this name."
				break
			}
			pick = &choice{name, r.path, f, false}
		}
		if reason != "" {
			skipped = append(skipped, unavailableApp{name, reason})
		} else if pick != nil {
			choices = append(choices, *pick)
		}
	}
	used := map[string]int{}
	for _, c := range choices {
		used[strings.ToLower(c.path)]++
	}
	unique := choices[:0]
	for _, c := range choices {
		if used[strings.ToLower(c.path)] == 1 {
			unique = append(unique, c)
		} else {
			skipped = append(skipped, unavailableApp{c.label, "Several app entries share the same executable."})
		}
	}
	choices = unique
	sort.Slice(choices, func(i, j int) bool { return choices[i].label < choices[j].label })
	sort.Slice(skipped, func(i, j int) bool { return skipped[i].Name < skipped[j].Name })
	return choices, skipped
}

// A speculative path or a stale registry label is insufficient evidence to
// show an Unavailable row. Keep reasons backed by a file or observed window.
func evidencedReasons(skipped []unavailableApp, records []entry, opened []string, present func(string) bool) []unavailableApp {
	evidence := map[string]bool{}
	for _, r := range records {
		if r.path != "" && present(r.path) {
			evidence[strings.ToLower(r.name)] = true
		}
	}
	for _, name := range opened {
		evidence[strings.ToLower(name)] = true
	}
	var result []unavailableApp
	for _, r := range skipped {
		if evidence[strings.ToLower(r.Name)] {
			result = append(result, r)
		}
	}
	return result
}
