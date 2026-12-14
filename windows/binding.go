package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

type productInfo struct{ Product, Company, Original, Description string }
type bindOption struct {
	Name   string `json:"name"`
	Path   string `json:"path,omitempty"`
	Token  string `json:"token,omitempty"`
	Live   bool   `json:"live,omitempty"`
	Reason string `json:"reason,omitempty"`
}
type bindProbe struct {
	roots   []string
	images  func() []string
	inspect func(string) (os.FileInfo, error)
	product func(string) (productInfo, error)
}

var bindingProbe *bindProbe

// A conflict in the catalog is not authority to choose a version. Offer
// only a live window whose exact path is one of the independently verified files.
var explicitImages = map[string]string{}

func indexConflicts(records []entry, skipped []unavailableApp, inspect func(string) (os.FileInfo, error)) {
	for _, row := range skipped {
		blockedBindingNames[compact(row.Name)] = true
		if row.Reason != "Multiple installations match this name." {
			continue
		}
		var candidates []string
		for _, r := range records {
			if r.name != row.Name {
				continue
			}
			f, e := inspect(r.path)
			if r.reason != "" || e != nil || !f.Mode().IsRegular() {
				candidates = nil
				break
			}
			candidates = append(candidates, r.path)
		}
		if len(candidates) > 1 {
			for _, path := range candidates {
				explicitImages[path] = row.Name
			}
		}
	}
}

var blockedBindingNames = map[string]bool{}
var offered = map[string]bool{}

func compact(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}
func restricted(s string) bool {
	n := compact(s)
	for _, part := range []string{"microsoft", "windows", "openai", "chatgpt", "msedge", "focusrelay", "focusfixture", "runtime", "host", "launcher", "helper", "updater", "setup", "installer", "service", "security", "antivirus", "defender", "endpoint", "recovery", "credential", "password", "accessibility", "screenreader", "assistive", "magnifier", "narrator", "terminal", "powershell", "browser", "vivaldi", "brave", "opera", "torbrowser", "chromium", "chrome", "firefox", "electron", "webdriver", "explorer", "anticheat", "sandbox"} {
		if strings.Contains(n, part) {
			return true
		}
	}
	switch n {
	case "edge", "python", "pythonw", "java", "javaw", "node", "dotnet", "ruby", "perl", "cmd", "wscript", "cscript", "rundll32", "dllhost", "mmc", "nvda", "jaws", "zoomtext":
		return true
	}
	return false
}
func (p *bindProbe) inspectTarget(path string) (bindOption, choice) {
	base := filepath.Base(path)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	o := bindOption{Name: stem, Reason: "Requires a dedicated app folder in Program Files or local AppData."}
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || !strings.EqualFold(filepath.Ext(path), ".exe") || len(stem) < 2 {
		return o, choice{}
	}
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		switch strings.ToLower(part) {
		case "windows", "windowsapps", "common files", "system32", "syswow64", "systemapps":
			return o, choice{}
		}
	}
	if restricted(stem) || strings.HasPrefix(compact(stem), "unins") || strings.Contains(compact(stem), "crash") || strings.Contains(compact(stem), "bootstrap") || compact(stem) == "update" {
		o.Reason = "Protected app or shared runtime."
		return o, choice{}
	}
	var folders []string
	if strings.ContainsAny(stem, ":") {
		return o, choice{}
	}
	for _, root := range p.roots {
		if !filepath.IsAbs(root) {
			continue
		}
		rel, e := filepath.Rel(root, path)
		if e != nil || !filepath.IsLocal(rel) {
			continue
		}
		parts := strings.Split(filepath.ToSlash(rel), "/")
		// A product folder, optionally below the publisher and above a version folder.
		if len(parts) < 2 || len(parts) > 5 {
			continue
		}
		dirs := parts[:len(parts)-1]
		if len(dirs) > 1 && strings.EqualFold(dirs[len(dirs)-1], "bin") {
			dirs = dirs[:len(dirs)-1]
		}
		if len(dirs) > 1 && versionFolder.MatchString(dirs[len(dirs)-1]) {
			dirs = dirs[:len(dirs)-1]
		}
		if len(dirs) <= 2 {
			folders = append(folders, compact(dirs[len(dirs)-1]))
		}
	}
	if len(folders) == 0 {
		return o, choice{}
	}
	f, e := p.inspect(path)
	if e != nil || f == nil || !f.Mode().IsRegular() {
		o.Reason = "The executable could not be verified."
		return o, choice{}
	}
	meta, e := p.product(path)
	o.Reason = "The executable does not identify itself as this app’s main program."
	label, protected := visibleName(meta.Product)
	if label != "" {
		o.Name = label
	}
	if restricted(meta.Description) || restricted(meta.Company) || restricted(label) || protected {
		o.Reason = "Protected product, publisher or shared host."
		return o, choice{}
	}
	dedicated := false
	for _, folder := range folders {
		if folder != "" && folder == compact(meta.Product) {
			dedicated = true
		}
	}
	if compact(stem) != compact(meta.Product) && !strings.Contains(compact(meta.Description), compact(meta.Product)) {
		o.Reason = "The file description does not confirm the main product. Open its main window to check for a different image."
		return o, choice{}
	}
	if !dedicated {
		o.Reason = "Product metadata must match its installation folder. Try opening the main app."
		return o, choice{}
	}
	if blockedBindingNames[compact(label)] && !strings.EqualFold(explicitImages[path], label) {
		o.Reason = "The installed app identity is ambiguous."
		return o, choice{}
	}
	if e != nil || label == "" || protected || restricted(label) || len(meta.Company) < 2 || restricted(meta.Company) || restricted(meta.Description) || !strings.EqualFold(meta.Original, base) || compact(meta.Product) == "" || meta.Description == "" {
		return o, choice{}
	}
	if explicitImages[path] != "" {
		label += " (verified window)"
	}
	c := choice{label, path, f, false}
	id, e := scheduleFileID(c)
	if e != nil {
		return o, choice{}
	}
	o = bindOption{Name: label, Path: path, Token: fmt.Sprintf("%x", sha256.Sum256([]byte(strings.ToLower(path)+"|"+id)))}
	return o, c
}
func (p *bindProbe) options(existing []choice) ([]bindOption, map[string]choice) {
	return p.collect(existing, installedTargets.Load())
}
func (p *bindProbe) collect(existing []choice, snapshot *targetSet) ([]bindOption, map[string]choice) {
	paths := map[string]bool{}
	counts := map[string]int{}
	var rows []bindOption
	targets := map[string]choice{}
	known := map[string]bool{}
	for _, c := range existing {
		known[strings.ToLower(c.path)] = true
	}
	images := append([]string(nil), p.images()...)
	liveCount := len(images)
	if snapshot != nil {
		for _, v := range snapshot.items {
			images = append(images, v.path)
		}
	}
	labels := map[string]int{}
	for i, path := range images {
		key := strings.ToLower(path)
		if paths[key] {
			continue
		}
		paths[key] = true
		base := strings.ToLower(filepath.Base(path))
		counts[base]++
		if known[key] {
			continue
		}
		var o bindOption
		var c choice
		if i < liveCount {
			o, c = p.inspectTarget(path)
			o.Live = true
		} else {
			v := snapshot.items[i-liveCount]
			o, c = v.option, v.target
		}
		if o.Token != "" {
			labels[compact(o.Name)]++
		}
		if n, _ := visibleName(o.Name); n == "" {
			continue
		}
		rows = append(rows, o)
		if o.Token != "" {
			targets[o.Token] = c
		}
	}
	for i, o := range rows {
		if o.Token == "" {
			continue
		}
		duplicate := labels[compact(o.Name)] > 1 || counts[strings.ToLower(filepath.Base(o.Path))] > 1
		for _, c := range existing {
			if compact(c.label) == compact(o.Name) || strings.EqualFold(filepath.Base(c.path), filepath.Base(o.Path)) {
				duplicate = true
			}
		}
		if duplicate {
			delete(targets, o.Token)
			rows[i].Token = ""
			rows[i].Path = ""
			rows[i].Reason = "Multiple images share this app name or executable filename."
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if (rows[i].Token != "") != (rows[j].Token != "") {
			return rows[i].Token != ""
		}
		return rows[i].Name < rows[j].Name
	})
	return rows, targets
}

type savedBinding struct{ Name, Path, Token string }

func saveBindings(dir string, items []savedBinding) error {
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(dir, "binding-*.tmp")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	e = json.NewEncoder(f).Encode(items)
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), filepath.Join(dir, "window-bindings-v1.json"))
}
func readBindings(dir string) ([]savedBinding, error) {
	data, e := os.ReadFile(filepath.Join(dir, "window-bindings-v1.json"))
	if os.IsNotExist(e) {
		return nil, nil
	}
	var rows []savedBinding
	if e != nil || len(data) > 131072 || strict(data, &rows) != nil || len(rows) > 64 {
		return nil, errors.New("Saved window bindings could not be read.")
	}
	return rows, nil
}

// Restore only a unique, unchanged image that was explicitly confirmed.
func (p *bindProbe) restore(dir string, d *desktopSession) {
	rows, e := readBindings(dir)
	if e != nil {
		return
	}
	counts := map[string]int{}
	live := map[string]map[string]bool{}
	if len(rows) > 0 {
		for _, path := range p.images() {
			base := strings.ToLower(filepath.Base(path))
			if live[base] == nil {
				live[base] = map[string]bool{}
			}
			live[base][strings.ToLower(path)] = true
		}
	}
	names := map[string]int{}
	for _, r := range rows {
		counts[strings.ToLower(filepath.Base(r.Path))]++
		names[strings.ToLower(r.Name)]++
	}
	for _, c := range d.choices {
		counts[strings.ToLower(filepath.Base(c.path))]++
		names[strings.ToLower(c.label)]++
	}
	for _, r := range rows {
		paths := live[strings.ToLower(filepath.Base(r.Path))]
		if len(paths) > 1 || (len(paths) == 1 && !paths[strings.ToLower(r.Path)]) {
			continue
		}
		if counts[strings.ToLower(filepath.Base(r.Path))] != 1 || names[strings.ToLower(r.Name)] != 1 {
			continue
		}
		o, c := p.inspectTarget(r.Path)
		if o.Token != "" && o.Token == r.Token && o.Name == r.Name {
			d.choices = append(d.choices, c)
			windowSources[c.label] = true
		}
	}
}
func (c controller) bindingRequest(action, token string) (reply, error) {
	r := reply{}
	if bindingProbe == nil {
		return r, errors.New("Window verification unavailable.")
	}
	if s := status(c.dir, nowMs()); !s.Available || s.Active {
		return r, errors.New("End the current session before choosing a new window.")
	}
	rows, choices := bindingProbe.options(c.desk.choices)
	switch action {
	case "list":
		offered = map[string]bool{}
		for id := range choices {
			offered[id] = true
		}
		r.Windows = rows
	case "bind":
		target, ok := choices[token]
		fresh, checked := bindingProbe.inspectTarget(target.path)
		if !ok || !offered[token] || fresh.Token != token || checked.label != target.label {
			return r, errors.New("The app changed. Refresh the list or reopen FocusRelay.")
		}
		target = checked
		saved, e := readBindings(c.dir)
		if e != nil {
			return r, e
		}
		kept := saved[:0]
		for _, v := range saved {
			if !strings.EqualFold(v.Path, target.path) {
				if strings.EqualFold(v.Name, target.label) || strings.EqualFold(filepath.Base(v.Path), filepath.Base(target.path)) {
					return r, errors.New("A different saved image already uses this name.")
				}
				kept = append(kept, v)
			}
		}
		if len(kept) >= 64 {
			return r, errors.New("The saved window limit is 64.")
		}
		if e = saveBindings(c.dir, append(kept, savedBinding{target.label, target.path, token})); e != nil {
			return r, e
		}
		delete(offered, token)
		c.desk.choices = append(c.desk.choices, target)
		windowSources[target.label] = true
		r.Bound = target.label
	default:
		return r, errors.New("Unknown window action.")
	}
	r.State = c.snapshot()
	return r, nil
}
