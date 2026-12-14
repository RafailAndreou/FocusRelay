package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// One fixed local query, independent of renderer input. The system module's
// full path avoids loading a user-supplied StartLayout module. No shortcut is opened.
func shellInventory() inventorySnapshot {
	root := os.Getenv("SystemRoot")
	if !filepath.IsAbs(root) || len(filepath.VolumeName(root)) != 2 {
		return inventorySnapshot{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	exe := filepath.Join(root, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	const query = `
$ErrorActionPreference='Stop'
[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false)
$families=@()
$apps=@()
try {
 $families=@(Get-AppxPackage -PackageTypeFilter Main | Where-Object { $_.Status -eq 'Ok' -and $_.InstallLocation } | Select-Object -First 2048 -ExpandProperty PackageFamilyName)
} catch {}
try {
 $apps+=@(Get-StartApps | Select-Object -First 1024 | ForEach-Object {
  if ($_.AppID -match '^([^!]+)!') { [pscustomobject]@{Name=$_.Name;Family=$Matches[1]} }
 })
} catch {}
try {
 $shell=New-Object -ComObject Shell.Application
 $folder=$shell.NameSpace('shell:AppsFolder')
 $apps+=@($folder.Items() | Select-Object -First 1024 | ForEach-Object {
  try {
   $id=[string]$_.ExtendedProperty('System.AppUserModel.ID')
   if ($id -match '^([^!]+)!') { [pscustomobject]@{Name=$_.Name;Family=$Matches[1]} }
   else {
    $target=[string]$_.ExtendedProperty('System.Link.TargetParsingPath')
    if (!$target) { $target=[string]$_.Path }
    if ($target -like '*.exe' -and !([string]$_.ExtendedProperty('System.Link.Arguments'))) { [pscustomobject]@{Name=$_.Name;Path=$target} }
   }
  } catch {}
 })
} catch {}
ConvertTo-Json -InputObject ([pscustomobject]@{Apps=$apps;Families=$families}) -Depth 4 -Compress`
	cmd := exec.CommandContext(ctx, exe, "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", query)
	cmd.Dir = filepath.Dir(exe)
	cmd.Env = append(os.Environ(), "PSModulePath="+filepath.Join(root, "System32", "WindowsPowerShell", "v1.0", "Modules"))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	pipe, e := cmd.StdoutPipe()
	if e != nil || cmd.Start() != nil {
		return inventorySnapshot{}
	}
	const limit = 1024 * 1024
	data, e := io.ReadAll(io.LimitReader(pipe, limit+1))
	if len(data) > limit {
		cancel()
	}
	if err := cmd.Wait(); err != nil || e != nil || len(data) > limit {
		return inventorySnapshot{}
	}
	var names inventorySnapshot
	if json.Unmarshal(data, &names) != nil {
		return inventorySnapshot{}
	}
	return names
}

// Inspect top-level app windows. Use the process image, never window titles
// (which can contain document and site names). Window owners are display-only.
// EnumWindows invokes this callback synchronously on the calling UI thread.
var visitWindow func(uintptr, uintptr) uintptr
var windowCallback = syscall.NewCallback(func(w, arg uintptr) uintptr {
	if visitWindow == nil {
		return 0
	}
	return visitWindow(w, arg)
})

func openImages() []string {
	var result []string
	seen := map[uint32]bool{}
	system := strings.ToLower(filepath.Clean(os.Getenv("SystemRoot"))) + string(filepath.Separator)
	visits := 0
	enumerate := func(w, unused uintptr) uintptr {
		visits++
		if visits > 1024 {
			return 0
		}
		if call("IsWindowVisible", w) == 0 || call("GetWindow", w, 4) != 0 || call("GetWindowLongW", w, 0xffffffec)&0x80 != 0 || call("GetWindowTextLengthW", w) == 0 {
			return 1
		}
		pid := pidOf(w)
		if seen[pid] {
			return 1
		}
		seen[pid] = true
		path := identity(pid)
		if path == "" || strings.HasPrefix(strings.ToLower(path), system) || !strings.EqualFold(filepath.Ext(path), ".exe") {
			return 1
		}
		result = append(result, path)
		return 1
	}
	visitWindow = enumerate
	defer func() { visitWindow = nil }()
	call("EnumWindows", windowCallback, 0)
	return result
}

func loadVisible(choices []choice, skipped []unavailableApp, opened []string) {
	rows := presentationApps(opened, choices, skipped)
	visibleCatalog.Store(&rows)
	desktop := desktopInventory()

	desktopRows := installedRows(inventorySnapshot{Apps: desktop}, opened, choices, skipped, inventoryPresent)
	visibleCatalog.Store(&desktopRows)
	snapshot := shellInventory()
	snapshot.Apps = append(snapshot.Apps, desktop...)
	installedTargets.Store(bindingProbe.prepareTargets(snapshot, inventoryPresent))
	rowsWithStart := installedRows(snapshot, opened, choices, skipped, inventoryPresent)
	visibleCatalog.Store(&rowsWithStart)
}

func inventoryPresent(path string) bool {
	if len(filepath.VolumeName(path)) != 2 || !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return false
	}
	if strings.HasPrefix(strings.ToLower(path), strings.ToLower(filepath.Clean(os.Getenv("SystemRoot")))+string(filepath.Separator)) {
		return false
	}
	if strings.Contains(strings.ToLower(path), `\windowsapps\`) {
		return false
	}
	_, e := verifiedImage(path)
	return e == nil
}
