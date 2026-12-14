# FocusRelay for Windows • 0.4.0-preview.1

An unsigned, local Windows x64 preview with a WebView2 interface. The preview includes a finite timer, named presets, opt-in recurring schedules and verified desktop app selection. It runs independently of Android and requires no account or relay deployment. The optional site extension is separate and is not bundled.

## Try the preview

1. Use Windows 10 or 11 x64 with the Microsoft Edge WebView2 Runtime. Exit any older preview first. Extract the entire ZIP to a fresh folder and open **FocusRelayWeb.exe** as a normal user.
2. Choose **Add apps**, wait for the installed-app check, then search. Confirm the exact path before clicking **Bind app**. If necessary, open the app normally and choose **Choose an open window**. Binding adds it unchecked. Package-only entries, shared hosts, protected apps and unresolved identities can remain view only.
3. Check only the apps you want, choose 1–120 minutes and press **Start session**. **Stop** ends the session immediately. Selected foreground windows are minimized. The app does not terminate processes or stop background playback. Elevated windows and windows owned by a different executable may remain available.
4. Settings stores presets locally. New schedules start disabled. Enabled schedules can run while the app is open. Existing settings and schedules are shared with earlier Windows previews.

To disable, stop the session, disable schedules and exit. Delete the extracted folder to remove the application. Settings, bindings, startup diagnostics and WebView2 data remain under %LOCALAPPDATA%\FocusRelayWindowsPreview. Removing that data also resets earlier previews. No service or automatic startup is installed.

## Build and test

From this directory in a Linux shell with Go, Node.js and npm (preview built with Go 1.27.4 and Node.js 24.24.0), run

```sh
(cd ui && npm ci && node build.mjs && node timeRange.test.mjs)
go mod download
go mod verify
go test -count=1 .
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -buildvcs=false -trimpath -ldflags="-s -w -H windowsgui" -o FocusRelayWeb.exe .
```

The build embeds the local UI. The preview was cross-compiled and tested using Go and headless Chromium with simulated Windows observations. Native Windows discovery, WebView2 startup and foreground behavior still require a Windows test. No fixture binaries are included.

The repository GPL v2 license applies. See licenses/ for linked third-party notices. The optional native loader build tag is not used. The indirect go-winloader dependency is not linked in this build.
