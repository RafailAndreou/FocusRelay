package main

import (
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
)

// Display evidence is deliberately separate from the exact-file choices used
// by start, binding and schedules. A friendly name never confers eligibility.
type inventoryItem struct{ Name, Path, Family string }
type inventorySnapshot struct {
	Apps     []inventoryItem
	Families []string
}

func installedRows(snapshot inventorySnapshot, opened []string, choices []choice, skipped []unavailableApp, present func(string) bool) []visibleApp {
	rows := presentationApps(opened, choices, skipped)
	seen := map[string]bool{}
	for _, c := range choices {
		seen[strings.ToLower(c.label)] = true
	}
	for _, c := range skipped {
		seen[strings.ToLower(c.Name)] = true
	}
	for _, r := range rows {
		seen[strings.ToLower(r.Name)] = true
	}
	families := map[string]bool{}
	for _, family := range snapshot.Families {
		if family != "" {
			families[strings.ToLower(family)] = true
		}
	}
	for _, item := range snapshot.Apps {
		name, protected := visibleName(item.Name)
		key := strings.ToLower(name)
		if name == "" || seen[key] {
			continue
		}
		source := "Desktop app · Waiting for a verified file. Open the main window and refresh if needed."
		if item.Family != "" {
			if restricted(name) {
				protected = true
			}
			if !families[strings.ToLower(item.Family)] {
				continue
			}
			source = "Store app · Package identity only, no dedicated pause target"
		} else {
			if !filepath.IsAbs(item.Path) || !strings.EqualFold(filepath.Ext(item.Path), ".exe") || !present(item.Path) {
				continue
			}
			stem := strings.TrimSuffix(filepath.Base(item.Path), filepath.Ext(item.Path))
			if restricted(stem) || restricted(name) {
				protected = true
			}
		}
		if protected {
			source = "Always available"
		}
		seen[key] = true
		rows = append(rows, visibleApp{name, source, protected})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Protected != rows[j].Protected {
			return rows[i].Protected
		}
		return strings.ToLower(rows[i].Name) < strings.ToLower(rows[j].Name)
	})
	return rows
}

type targetCandidate struct {
	path   string
	option bindOption
	target choice
}
type targetSet struct{ items []targetCandidate }

var installedTargets atomic.Pointer[targetSet]

// Validate once off the UI thread. The controller repeats verification on confirmation.
// Neither the renderer nor a shortcut can introduce a path into a bind request.
func (p *bindProbe) prepareTargets(s inventorySnapshot, present func(string) bool) *targetSet {
	result := &targetSet{}
	seen := map[string]bool{}
	for _, a := range s.Apps {
		name, protected := visibleName(a.Name)
		key := strings.ToLower(a.Path)
		if a.Family != "" || name == "" || protected || restricted(name) || seen[key] || !filepath.IsAbs(a.Path) || filepath.Clean(a.Path) != a.Path || !strings.EqualFold(filepath.Ext(a.Path), ".exe") || !present(a.Path) {
			continue
		}
		if explicitImages[a.Path] != "" {
			continue
		} // conflicts still require a live window
		o, c := p.inspectTarget(a.Path)
		if o.Token != "" && compact(name) != compact(o.Name) && !(len(compact(o.Name)) >= 4 && strings.HasPrefix(compact(name), compact(o.Name)) && compact(o.Name) == compact(strings.TrimSuffix(filepath.Base(a.Path), filepath.Ext(a.Path)))) {
			// An icon, installer or shortcut label alone cannot authorize a different product.
			continue
		}
		if o.Token == "" {
			o.Name = name
		}
		seen[key] = true
		result.items = append(result.items, targetCandidate{a.Path, o, c})
	}
	return result
}
