package main

import (
	"fmt"
	"github.com/wailsapp/go-webview2/pkg/edge"
	"os"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"
)

var mainWindow, startupLabel uintptr
var stage, failed string
var complete bool
var logPath string

const deadlineTimer = 2

func logStartup(line string) {
	if logPath == "" {
		return
	}
	f, e := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0600)
	if e == nil {
		fmt.Fprintln(f, time.Now().Format(time.RFC3339), line)
		f.Close()
	}
}
func mark(s string) {
	logStartup(s)
	if !complete && failed == "" {
		stage = s
		call("SetWindowTextW", mainWindow, addr(ptr("FocusRelay — "+s)))
	}
}
func failStartup(reason string) {
	if failed != "" {
		return
	}
	failed = reason + "; last stage: " + stage
	releaseOwned()
	call("KillTimer", mainWindow, deadlineTimer)
	logStartup("FAILED " + failed)
	// Exit remains reachable even if the web renderer never drew a frame.
	if ready {
		view.Hide()
	}
	call("SetWindowTextW", mainWindow, addr(ptr("FocusRelay — startup diagnostic")))
	call("SetWindowTextW", startupLabel, addr(ptr("FocusRelay could not display its screen.\r\n\r\n"+failed+"\r\n\r\nSend the contents of %LOCALAPPDATA%\\FocusRelayWindowsPreview\\WebViewProof-startup.log.\r\nClose this window to exit. The 0.3.0 native app remains available.")))
	call("ShowWindow", startupLabel, 5)
	call("SetWindowPos", startupLabel, 0, 18, 18, 670, 220, 0x40)
}
func initDiagnostic(h uintptr) {
	mainWindow = h
	if os.MkdirAll(dir, 0700) == nil {
		p := filepath.Join(dir, "WebViewProof-startup.log")
		if os.WriteFile(p, []byte("FocusRelay WebView2 startup repair 1\r\n"), 0600) == nil {
			logPath = p
		}
	}
	startupLabel = call("CreateWindowExW", 0, addr(ptr("STATIC")), addr(ptr("Opening FocusRelay…")), 0x50000000, 18, 18, 670, 220, h, 0, 0, 0)
	call("ShowWindow", h, 5)
	call("UpdateWindow", h)
	mark("S1 opening WebView2")
	call("SetTimer", h, deadlineTimer, 20000, 0)
}
func acknowledge() {
	if complete || failed != "" {
		return
	}
	complete = true
	stage = "S5 UI ready"
	logStartup(stage)
	call("KillTimer", mainWindow, deadlineTimer)
	call("ShowWindow", startupLabel, 0)
	call("SetWindowTextW", mainWindow, addr(ptr("FocusRelay — UI ready")))
}

// ICoreWebView2NavigationCompletedEventArgs follows IUnknown with
// get_IsSuccess(BOOL*) and get_WebErrorStatus(COREWEBVIEW2_WEB_ERROR_STATUS*).
func navigationResult(args *edge.ICoreWebView2NavigationCompletedEventArgs) (ok bool, status int32, known bool) {
	if args == nil {
		return
	}
	v := *(**[5]uintptr)(unsafe.Pointer(args))
	var success int32
	h, _, _ := syscall.SyscallN(v[3], uintptr(unsafe.Pointer(args)), uintptr(unsafe.Pointer(&success)))
	if int32(h) < 0 {
		return
	}
	h, _, _ = syscall.SyscallN(v[4], uintptr(unsafe.Pointer(args)), uintptr(unsafe.Pointer(&status)))
	return success != 0, status, int32(h) >= 0
}

// A renderer failure must leave the user able to return to the selected apps.
func releaseOwned() {
	id := desk.id
	if id != "" {
		if e := change(dir, func(s *State, t int64) error {
			if s.Session.ID == id {
				return local(s, 0, t)
			}
			return nil
		}); e != nil {
			logStartup("Could not clear owned session: " + e.Error())
		}
	}
	restoreWindows()
	desk.id = ""
}
