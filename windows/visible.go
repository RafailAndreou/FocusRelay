package main

import (
	"sort"
	"strings"
	"sync/atomic"
	"unicode"
)

type visibleApp struct {
	Name      string `json:"name"`
	Source    string `json:"source"`
	Protected bool   `json:"protected"`
}

var visibleCatalog atomic.Pointer[[]visibleApp]

func visibleName(raw string) (string, bool) {
	n := strings.TrimSpace(raw)
	if n == "" || len(n) > 100 || strings.ContainsAny(n, `/\:!{}`) || strings.IndexFunc(n, unicode.IsControl) >= 0 {
		return "", false
	}
	low := strings.ToLower(n)
	for _, noise := range []string{"service", "installer", "uninstall", "webview", "updater", "update helper", "crash", "runtime", "experience host", "applicationframehost", "application frame host", "systemsettings", "focusrelay", "focusfixture", "background task", "shellexperiencehost", "startmenuexperiencehost", "windows tools", "administrative tools", "command prompt", "windows powershell", "host process", "voice access", "screen reader"} {
		if strings.Contains(low, noise) {
			return "", false
		}
	}
	switch low {
	case "msedge", "microsoft edge", "edge":
		return "Microsoft Edge", true
	case "chatgpt", "openai.chatgpt", "chatgpt desktop":
		return "ChatGPT", true
	}
	return n, false
}

func presentationApps(open []string, choices []choice, skipped []unavailableApp) []visibleApp {
	seen := map[string]bool{}
	for _, c := range choices {
		seen[strings.ToLower(c.label)] = true
	}
	for _, c := range skipped {
		seen[strings.ToLower(c.Name)] = true
	}
	var result []visibleApp
	collect := func(names []string, source string) {
		for _, raw := range names {
			name, protected := visibleName(raw)
			key := strings.ToLower(name)
			if name == "" || seen[key] {
				continue
			}
			seen[key] = true
			result = append(result, visibleApp{name, source, protected})
		}
	}
	collect(open, "Open window")
	sort.Slice(result, func(i, j int) bool {
		if result[i].Protected != result[j].Protected {
			return result[i].Protected
		}
		return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
	})
	return result
}
