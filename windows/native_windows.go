package main

import (
	"errors"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

type point struct{ x, y int32 }
type msg struct {
	hwnd           uintptr
	message        uint32
	wParam, lParam uintptr
	time           uint32
	pt             point
	private        uint32
}
type wndClass struct {
	size, style                        uint32
	proc                               uintptr
	clsExtra, wndExtra                 int32
	instance, icon, cursor, background uintptr
	menu, class                        *uint16
	smallIcon                          uintptr
}

var dir string
var desk desktopSession
var held = map[uintptr]uint32{}
var user = syscall.NewLazyDLL("user32.dll")
var kernel = syscall.NewLazyDLL("kernel32.dll")
var adv = syscall.NewLazyDLL("advapi32.dll")

func ptr(s string) *uint16                   { return syscall.StringToUTF16Ptr(s) }
func addr(p *uint16) uintptr                 { return uintptr(unsafe.Pointer(p)) }
func call(name string, a ...uintptr) uintptr { r, _, _ := user.NewProc(name).Call(a...); return r }
func alert(hwnd uintptr, s string) {
	call("MessageBoxW", hwnd, addr(ptr(s)), addr(ptr("FocusRelay")), 0x40)
}
func verifiedImage(path string) (os.FileInfo, error) {
	// Reject UNC, device paths, system directories, redirects, and file aliases.
	if len(filepath.VolumeName(path)) != 2 || !filepath.IsAbs(path) {
		return nil, errors.New("unsupported volume")
	}
	drive, _, _ := kernel.NewProc("GetDriveTypeW").Call(addr(ptr(filepath.VolumeName(path) + string(os.PathSeparator))))
	if drive != 3 {
		return nil, errors.New("fixed local drive required")
	}
	system := os.Getenv("SystemRoot")
	if system == "" || strings.HasPrefix(strings.ToLower(path), strings.ToLower(filepath.Clean(system))+string(os.PathSeparator)) {
		return nil, errors.New("system directory")
	}
	real, e := filepath.EvalSymlinks(path)
	if e != nil {
		return nil, e
	}
	if !strings.EqualFold(real, path) {
		return nil, errors.New("redirected image")
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	var id syscall.ByHandleFileInformation
	if e = syscall.GetFileInformationByHandle(syscall.Handle(f.Fd()), &id); e != nil {
		return nil, e
	}
	if id.NumberOfLinks != 1 || id.FileIndexHigh == 0 && id.FileIndexLow == 0 || id.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return nil, errors.New("ambiguous image")
	}
	return f.Stat()
}
func discover() {
	roots := map[string]string{}
	if exe, e := os.Executable(); e == nil {
		roots["bundle"] = filepath.Dir(exe)
	}
	for _, k := range []string{"ProgramFiles", "ProgramFiles(x86)", "APPDATA", "LOCALAPPDATA"} {
		roots[k] = os.Getenv(k)
	}
	records := append(standardEntries(roots, verifiedImage), installerEntries()...)
	installRoots := []string{roots["ProgramFiles"], roots["ProgramFiles(x86)"], roots["LOCALAPPDATA"], filepath.Join(roots["LOCALAPPDATA"], "Programs")}
	var opened []string
	for _, path := range openImages() {
		if r, ok := windowTarget(path, installRoots); ok {
			windowSources[r.name] = true
			records = append(records, r)
			opened = append(opened, r.name)
		} else {
			name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
			if _, protected := visibleName(name); !protected && !restricted(name) {
				if _, e := verifiedImage(path); e == nil {
					if meta, e := imageProduct(path); e == nil && strings.EqualFold(meta.Original, filepath.Base(path)) && meta.Product != "" && !restricted(meta.Product) {
						name = meta.Product
					}
				}
			}
			opened = append(opened, name)
		}
	}
	desk.choices, unavailableApps = mergeEntries(records, verifiedImage)
	indexConflicts(records, unavailableApps, verifiedImage)
	bindingProbe = &bindProbe{roots: installRoots, images: openImages, inspect: verifiedImage, product: imageProduct}
	bindingProbe.restore(dir, &desk)
	unavailableApps = evidencedReasons(unavailableApps, records, opened, inventoryPresent)
	go loadVisible(append([]choice(nil), desk.choices...), append([]unavailableApp(nil), unavailableApps...), opened)
}
func pidOf(w uintptr) uint32 {
	var pid uint32
	call("GetWindowThreadProcessId", w, uintptr(unsafe.Pointer(&pid)))
	return pid
}
func identity(pid uint32) string {
	if pid == 0 || pid == uint32(os.Getpid()) {
		return ""
	}
	h, _, _ := kernel.NewProc("OpenProcess").Call(0x1000, 0, uintptr(pid))
	if h == 0 {
		return ""
	}
	defer kernel.NewProc("CloseHandle").Call(h)
	// ProcessProtectionLevelInfo is independent of token elevation and UIAccess.
	probe := kernel.NewProc("GetProcessInformation")
	var level uint32
	if probe.Find() != nil {
		return ""
	}
	const processProtectionLevelInfo = 7
	const protectionLevelNone = 0xfffffffe
	allowed, _, _ := probe.Call(h, processProtectionLevelInfo, uintptr(unsafe.Pointer(&level)), 4)
	if allowed == 0 || level != protectionLevelNone {
		return ""
	}
	var token uintptr
	ok, _, _ := adv.NewProc("OpenProcessToken").Call(h, 8, uintptr(unsafe.Pointer(&token)))
	if ok == 0 {
		return ""
	}
	defer kernel.NewProc("CloseHandle").Call(token)
	for _, kind := range []uintptr{20, 26} {
		var value, used uint32
		ok, _, _ = adv.NewProc("GetTokenInformation").Call(token, kind, uintptr(unsafe.Pointer(&value)), 4, uintptr(unsafe.Pointer(&used)))
		if ok == 0 || value != 0 {
			return ""
		}
	}
	userInfo, userErr := windows.Token(token).GetTokenUser()
	current, currentErr := windows.GetCurrentProcessToken().GetTokenUser()
	if userErr != nil || currentErr != nil || !userInfo.User.Sid.Equals(current.User.Sid) {
		return ""
	}
	var name [32768]uint16
	n := uint32(len(name))
	ok, _, _ = kernel.NewProc("QueryFullProcessImageNameW").Call(h, 0, uintptr(unsafe.Pointer(&name[0])), uintptr(unsafe.Pointer(&n)))
	if ok == 0 {
		return ""
	}
	return syscall.UTF16ToString(name[:n])
}
func selectedPath(pid uint32) string {
	path := identity(pid)
	for _, c := range desk.choices {
		if c.checked && strings.EqualFold(path, c.path) {
			return path
		}
	}
	return ""
}
func restoreWindows() {
	for w, pid := range held {
		if pidOf(w) == pid && call("IsIconic", w) != 0 {
			if path := selectedPath(pid); path != "" {
				if f, e := verifiedImage(path); e == nil {
					for _, c := range desk.choices {
						if c.checked && strings.EqualFold(c.path, path) && os.SameFile(c.file, f) {
							call("ShowWindowAsync", w, 4)
							break
						}
					}
				}
			}
		}
		delete(held, w)
	}
}
func enforce() {
	if desk.id == "" {
		return
	}
	now := nowMs()
	s := status(dir, now)
	if !s.Active || s.ID != desk.id {
		restoreWindows()
		desk.id = ""
		return
	}
	w := call("GetForegroundWindow")
	pid := pidOf(w)
	p := selectedPath(pid)
	if p == "" {
		return
	}
	f, e := verifiedImage(p)
	if e != nil || !desk.matches(s, nowMs(), p, f) {
		return
	}
	if call("GetForegroundWindow") == w && pidOf(w) == pid && call("IsIconic", w) == 0 {
		if call("ShowWindowAsync", w, 7) != 0 {
			held[w] = pid
		}
	}
}
