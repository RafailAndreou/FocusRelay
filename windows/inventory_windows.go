package main

import (
	"golang.org/x/sys/windows/registry"
	"io"
	"path/filepath"
	"strings"
)

// A bounded local fallback for classic desktop programs. Treat registry data
// as candidate paths subject to independent product and file checks. Never execute or expand registry commands.
func desktopInventory() []inventoryItem {
	var items []inventoryItem
	for _, hive := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		for _, view := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
			// Direct App Paths entries are a fallback for products with an uninstaller icon.
			apps, err := registry.OpenKey(hive, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths`, registry.ENUMERATE_SUB_KEYS|view)
			if err == nil {
				keys, readErr := apps.ReadSubKeyNames(512)
				if readErr == nil || readErr == io.EOF {
					for _, base := range keys {
						if !strings.EqualFold(filepath.Ext(base), ".exe") || filepath.Base(base) != base {
							continue
						}
						k, e := registry.OpenKey(apps, base, registry.QUERY_VALUE|view)
						if e != nil {
							continue
						}
						raw, kind, e := k.GetStringValue("")
						k.Close()
						path := strings.Trim(strings.TrimSpace(raw), "\"")
						stem := strings.TrimSuffix(base, filepath.Ext(base))
						if e == nil && kind == registry.SZ && filepath.IsAbs(path) && strings.EqualFold(filepath.Base(path), base) && !restricted(stem) && inventoryPresent(path) {
							if info, e := imageProduct(path); e == nil && strings.EqualFold(info.Original, base) && info.Product != "" && !restricted(info.Product) {
								items = append(items, inventoryItem{Name: info.Product, Path: path})
							}
						}
					}
				}
				apps.Close()
			}
			k, e := registry.OpenKey(hive, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`, registry.ENUMERATE_SUB_KEYS|view)
			if e != nil {
				continue
			}
			names, e := k.ReadSubKeyNames(512)
			if e == nil || e == io.EOF {
				for _, key := range names {
					app, e := registry.OpenKey(k, key, registry.QUERY_VALUE|view)
					if e != nil {
						continue
					}
					hidden, _, _ := app.GetIntegerValue("SystemComponent")
					name, _, _ := app.GetStringValue("DisplayName")
					icon, _, _ := app.GetStringValue("DisplayIcon")
					app.Close()
					if hidden != 0 || name == "" || len(icon) > 1024 {
						continue
					}
					icon = strings.Trim(strings.TrimSuffix(strings.TrimSpace(icon), ",0"), "\"")
					if !filepath.IsAbs(icon) || !strings.EqualFold(filepath.Ext(icon), ".exe") {
						continue
					}
					// Shared icons and generic uninstallers cannot establish installation.
					stem := compact(strings.TrimSuffix(filepath.Base(icon), filepath.Ext(icon)))
					if len(stem) < 3 || !strings.Contains(compact(name), stem) || restricted(stem) || strings.Contains(stem, "unins") {
						continue
					}
					items = append(items, inventoryItem{Name: name, Path: icon})
				}
			}
			k.Close()
		}
	}
	return items
}
