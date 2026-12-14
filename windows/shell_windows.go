package main

import (
	"encoding/json"
	"fmt"
	"github.com/wailsapp/go-webview2/pkg/edge"
	"github.com/wailsapp/go-webview2/webviewloader"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"syscall"
	"unsafe"
)

var view *edge.Chromium
var ready bool
var bridge controller

func windowProc(h, m, w, l uintptr) uintptr {
	switch m {
	case 5:
		if ready {
			view.Resize()
		}
		return 0
	case 0x2e0:
		r := (*[4]int32)(unsafe.Pointer(l))
		call("SetWindowPos", h, 0, uintptr(r[0]), uintptr(r[1]), uintptr(r[2]-r[0]), uintptr(r[3]-r[1]), 0x14)
		return 0
	case 0x218, 0x1e: // reset cadence on power or system-time changes
		if planner != nil {
			planner.prev = time.Time{}
		}
		return 1
	case 0x113:
		if w == deadlineTimer {
			if !complete {
				failStartup("Startup timed out")
			}
			return 0
		}
		enforce()
		if complete && planner != nil {
			planner.tick(bridge)
		}
		return 0
	case 0x10:
		if ready {
			view.ShuttingDown()
		}
		releaseOwned()
		call("DestroyWindow", h)
		return 0
	case 2:
		call("PostQuitMessage", 0)
		return 0
	}
	return call("DefWindowProcW", h, m, w, l)
}
func main() {
	runtime.LockOSThread()
	p := user.NewProc("SetProcessDpiAwarenessContext")
	if p.Find() == nil {
		p.Call(^uintptr(3))
	}
	ole := syscall.NewLazyDLL("ole32.dll")
	hr, _, _ := ole.NewProc("CoInitializeEx").Call(0, 2)
	if int32(hr) < 0 {
		alert(0, "Could not initialize desktop renderer.")
		return
	}
	defer ole.NewProc("CoUninitialize").Call()
	runtimeVersion, runtimeErr := webviewloader.GetAvailableCoreWebView2BrowserVersionString("")
	if runtimeErr != nil || runtimeVersion == "" {
		alert(0, "WebView2 Runtime is required. Use the 0.3.0 native fallback.")
		return
	}
	mutex, _, last := kernel.NewProc("CreateMutexW").Call(0, 0, addr(ptr("Local\\FocusRelayWindowsPreview.Tray")))
	if mutex == 0 {
		return
	}
	defer kernel.NewProc("CloseHandle").Call(mutex)
	if last == syscall.Errno(183) {
		alert(0, "Exit the existing FocusRelay window first.")
		return
	}
	root, e := os.UserCacheDir()
	if e != nil {
		alert(0, e.Error())
		return
	}
	dir = filepath.Join(root, "FocusRelayWindowsPreview")
	key, e := identifier()
	if e != nil {
		return
	}
	discover()
	planner = openBook(dir, time.Now)
	bridge = controller{dir, key, &desk, restoreWindows}
	instance, _, _ := kernel.NewProc("GetModuleHandleW").Call(0)
	name := ptr("FocusRelayWebProof")
	wc := wndClass{proc: syscall.NewCallback(windowProc), instance: instance, class: name, cursor: call("LoadCursorW", 0, 32512)}
	wc.size = uint32(unsafe.Sizeof(wc))
	if call("RegisterClassExW", uintptr(unsafe.Pointer(&wc))) == 0 {
		return
	}
	h := call("CreateWindowExW", 0, addr(name), addr(ptr("FocusRelay")), 0x02cf0000, 100, 90, 1080, 710, 0, 0, instance, 0)
	if h == 0 {
		return
	}
	dark := int32(1)
	syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute").Call(h, 20, uintptr(unsafe.Pointer(&dark)), 4)
	initDiagnostic(h)
	logStartup("Runtime " + runtimeVersion)
	view = edge.NewChromium()
	view.DataPath = filepath.Join(dir, "WebViewProof")
	view.SetErrorCallback(func(err error) { logStartup("WebView2 error: " + err.Error()); alert(h, stage+" — "+err.Error()) })
	view.MessageCallback = func(raw string) {
		if failed != "" {
			return
		}
		var signal struct {
			Key string `json:"key"`
			UI  string `json:"ui"`
		}
		if len(raw) < 200 && strict([]byte(raw), &signal) == nil && signal.Key == key && signal.UI == "ready" {
			acknowledge()
			return
		}
		r, ok := bridge.dispatch([]byte(raw))
		if !ok {
			return
		}
		b, _ := json.Marshal(r)
		view.Eval("window.dispatchEvent(new CustomEvent('focusreply',{detail:" + string(b) + "}))")
	}
	var served, firstStatus bool
	previous := view.MessageCallback
	view.MessageCallback = func(raw string) {
		var q request
		if !firstStatus && len(raw) < 3072 && strict([]byte(raw), &q) == nil && q.Key == key && q.Op == "status" {
			firstStatus = true
			mark("S4 React requested status")
		}
		previous(raw)
	}
	view.WebResourceRequestedCallback = func(req *edge.ICoreWebView2WebResourceRequest, args *edge.ICoreWebView2WebResourceRequestedEventArgs) {
		uri, e := req.GetUri()
		if e != nil {
			failStartup("Cannot read document request")
			return
		}
		body, code, reason, headers := startupResource(uri, key)
		r, e := view.Environment().CreateWebResourceResponse(nil, code, reason, headers)
		if e != nil {
			failStartup("Cannot create embedded response: " + e.Error())
			return
		}
		defer r.Release()
		// In v1.0.19 CreateWebResourceResponse shadows the stream variable
		// when given a nonempty body. Set it through the separate setter.
		if len(body) > 0 {
			if e = r.PutByteContent(body); e != nil {
				failStartup("Cannot attach embedded HTML: " + e.Error())
				return
			}
		}
		if e = args.PutResponse(r); e != nil {
			failStartup("Cannot deliver embedded response: " + e.Error())
			return
		}
		if code == 200 && !served {
			served = true
			mark("S3 embedded HTML served")
		}
	}
	view.NavigationCompletedCallback = func(_ *edge.ICoreWebView2, args *edge.ICoreWebView2NavigationCompletedEventArgs) {
		ok, code, known := navigationResult(args)
		logStartup(fmt.Sprintf("Navigation completed: success=%t status=%d known=%t", ok, code, known))
		if known && !ok {
			failStartup(fmt.Sprintf("Navigation failed (WebErrorStatus %d)", code))
		}
	}
	view.ProcessFailedCallback = func(_ *edge.ICoreWebView2, _ *edge.ICoreWebView2ProcessFailedEventArgs) {
		failStartup("WebView2 reported a process failure")
	}
	if !view.Embed(h) {
		failStartup("WebView2 initialization failed")
		alert(h, failed)
		return
	}
	mark("S2 WebView2 controller created")
	view.AddWebResourceRequestedFilter("*", edge.COREWEBVIEW2_WEB_RESOURCE_CONTEXT_ALL)
	view.SetGlobalPermission(edge.CoreWebView2PermissionStateDeny)
	view.AllowExternalDrag(false)
	settings, e := view.GetSettings()
	if e != nil {
		alert(h, "Cannot obtain WebView2 settings: "+e.Error())
		return
	}
	settings.PutAreDevToolsEnabled(false)
	settings.PutAreDefaultContextMenusEnabled(false)
	ready = true
	view.Resize()
	if failed == "" {
		if e := view.Show(); e != nil {
			failStartup("Cannot make WebView2 visible: " + e.Error())
		}
	} else {
		view.Hide()
	}
	var bounds [4]int32
	call("GetClientRect", h, uintptr(unsafe.Pointer(&bounds)))
	logStartup(fmt.Sprintf("Client area %dx%d", bounds[2], bounds[3]))
	if failed == "" {
		call("ShowWindow", startupLabel, 0)
		view.Navigate(documentURL)
	}
	call("SetTimer", h, 1, 350, 0)
	call("ShowWindow", h, 5)
	call("UpdateWindow", h)
	var m msg
	for {
		r := call("GetMessageW", uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		call("TranslateMessage", uintptr(unsafe.Pointer(&m)))
		call("DispatchMessageW", uintptr(unsafe.Pointer(&m)))
	}
}
