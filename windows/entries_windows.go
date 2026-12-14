package main

import (
	"golang.org/x/sys/windows/registry"
	"io"
	"os"
	"strconv"
	"strings"
)

// Read only direct strings. Never expand commands, resolve shortcuts or start
// anything named by an installer. Bound both registry views independently.
func installerEntries() []entry {
	var records []entry
	for _, view := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
		for _, spec := range desktopEntries {
			k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\`+spec.key, registry.QUERY_VALUE|view)
			if err != nil {
				continue
			}
			p, typ, err := k.GetStringValue("")
			k.Close()
			if err != nil || typ != registry.SZ {
				p = ""
			}
			record := machineEntry(spec.name, p, spec.suffix)
			// Office can register placeholder commands even when the actual desktop
			// product is absent. A real Start entry still appears in discovery.
			if strings.HasPrefix(spec.name, "Microsoft ") {
				if record.reason != "" {
					continue
				}
				if _, err := verifiedImage(record.path); os.IsNotExist(err) {
					continue
				}
			}
			records = append(records, record)
		}
		games, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\GOG.com\Games`, registry.ENUMERATE_SUB_KEYS|view)
		if err != nil {
			continue
		}
		ids, err := games.ReadSubKeyNames(257)
		if (err == nil || err == io.EOF) && len(ids) <= 256 {
			for _, id := range ids {
				if _, err := strconv.ParseUint(id, 10, 64); err != nil {
					continue
				}
				game, err := registry.OpenKey(games, id, registry.QUERY_VALUE|view)
				if err != nil {
					continue
				}
				read := func(key string) string {
					v, t, e := game.GetStringValue(key)
					if e != nil || t != registry.SZ {
						return ""
					}
					return v
				}
				records = append(records, gogEntry(read("gameName"), read("path"), read("exe")))
				game.Close()
			}
		}
		games.Close()
	}
	return records
}
