package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type install struct{ root, sub string }
type appSpec struct {
	name       string
	locations  []install
	versionDir string
}

var appCatalog = []appSpec{
	{"FocusRelay test app", []install{{"bundle", "FocusFixture.exe"}}, ""},
	{"VLC media player", []install{{"ProgramFiles", "VideoLAN/VLC/vlc.exe"}, {"ProgramFiles(x86)", "VideoLAN/VLC/vlc.exe"}}, ""},
	{"Steam", []install{{"ProgramFiles(x86)", "Steam/steam.exe"}, {"ProgramFiles", "Steam/steam.exe"}}, ""},
	{"Spotify desktop", []install{{"APPDATA", "Spotify/Spotify.exe"}}, ""},
	{"Telegram Desktop", []install{{"APPDATA", "Telegram Desktop/Telegram.exe"}}, ""},
	{"Signal Desktop", []install{{"LOCALAPPDATA", "Programs/signal-desktop/Signal.exe"}}, ""},
	{"Epic Games Launcher", []install{{"ProgramFiles(x86)", "Epic Games/Launcher/Portal/Binaries/Win64/EpicGamesLauncher.exe"}}, ""},
	{"OBS Studio", []install{{"ProgramFiles", "obs-studio/bin/64bit/obs64.exe"}}, ""},
	{"Firefox", []install{{"ProgramFiles", "Mozilla Firefox/firefox.exe"}, {"ProgramFiles(x86)", "Mozilla Firefox/firefox.exe"}}, ""},
	{"Thunderbird", []install{{"ProgramFiles", "Mozilla Thunderbird/thunderbird.exe"}, {"ProgramFiles(x86)", "Mozilla Thunderbird/thunderbird.exe"}}, ""},
	{"Paint.NET", []install{{"ProgramFiles", "paint.net/paintdotnet.exe"}}, ""},
	{"7-Zip File Manager", []install{{"ProgramFiles", "7-Zip/7zFM.exe"}}, ""},
	{"Audacity", []install{{"ProgramFiles", "Audacity/Audacity.exe"}}, ""},
	{"Obsidian", []install{{"LOCALAPPDATA", "Programs/obsidian/Obsidian.exe"}}, ""},
	{"Notion", []install{{"LOCALAPPDATA", "Programs/Notion/Notion.exe"}}, ""},
	{"Zoom Workplace", []install{{"APPDATA", "Zoom/bin/Zoom.exe"}, {"ProgramFiles", "Zoom/bin/Zoom.exe"}}, ""},
	{"Slack", nil, "slack"},
	{"Discord", nil, "Discord"},
}
var versionFolder = regexp.MustCompile(`^app-[0-9]+\.[0-9]+\.[0-9]+$`)

// Only the product’s own installation folder is enumerated, with a hard bound.
// Multiple installed versions are deliberately ambiguous.
func versionLocations(root, sub string) ([]string, error) {
	if !filepath.IsAbs(root) {
		return nil, nil
	}
	p := filepath.Join(root, sub)
	real, e := filepath.EvalSymlinks(p)
	if os.IsNotExist(e) {
		return nil, nil
	}
	if e != nil || !strings.EqualFold(real, p) {
		return nil, errors.New("unresolved installation directory")
	}
	f, e := os.Open(p)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	items, e := f.ReadDir(65)
	if e != nil && e != io.EOF {
		return nil, e
	}
	if len(items) > 64 {
		return nil, errors.New("ambiguous installation directory")
	}
	var result []string
	for _, v := range items {
		if versionFolder.MatchString(v.Name()) {
			result = append(result, filepath.Join(p, v.Name(), sub+".exe"))
		}
	}
	return result, nil
}
func standardEntries(roots map[string]string, inspect func(string) (os.FileInfo, error)) []entry {
	var result []entry
	for _, app := range appCatalog {
		var paths []string
		for _, loc := range app.locations {
			if root := roots[loc.root]; filepath.IsAbs(root) {
				paths = append(paths, filepath.Join(root, filepath.FromSlash(loc.sub)))
			}
		}
		if app.versionDir != "" {
			var e error
			paths, e = versionLocations(roots["LOCALAPPDATA"], app.versionDir)
			if e != nil {
				result = append(result, entry{name: app.name, reason: "The version directory is ambiguous or unreadable."})
				continue
			}
		}
		for _, path := range paths {
			_, err := inspect(path)
			if os.IsNotExist(err) {
				continue
			}
			r := entry{name: app.name, path: path}
			if err != nil {
				r.reason = "The executable is redirected or could not be verified."
			}
			result = append(result, r)
		}
	}
	return result
}
