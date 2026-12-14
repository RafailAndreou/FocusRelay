package main

import "testing"

func TestDiscoveredLabelsCannotStartSession(t *testing.T) {
	d := desktopSession{choices: []choice{{label: "Discord"}}}
	list := presentationApps([]string{"msedge", "msedgewebview2", "ChatGPT"}, d.choices, nil)
	if len(list) != 2 || list[0].Name != "ChatGPT" || list[1].Name != "Microsoft Edge" || !list[0].Protected || !list[1].Protected || list[1].Source != "Open window" {
		t.Fatal(list)
	}
	c := controller{t.TempDir(), "key", &d, func() {}}
	for _, row := range list {
		if _, err := c.handle(request{"key", 1, "start", 1, []string{row.Name}}); err == nil {
			t.Fatal("display label became selectable", row)
		}
	}
}
