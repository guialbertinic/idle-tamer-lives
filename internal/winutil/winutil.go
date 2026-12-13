// Package winutil has the few Win32 calls the program needs: find a window
// by its title to bring it forward or close it.
package winutil

import (
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	procFindWindowW         = user32.NewProc("FindWindowW")
	procShowWindow          = user32.NewProc("ShowWindow")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procPostMessageW        = user32.NewProc("PostMessageW")
	procIsIconic            = user32.NewProc("IsIconic")
	procAllowSetForeground  = user32.NewProc("AllowSetForegroundWindow")
	procSystemParametersW   = user32.NewProc("SystemParametersInfoW")
	procGetDpiForSystem     = user32.NewProc("GetDpiForSystem")
)

// WorkArea is the main screen's size without the taskbar, in the window
// units (pixels at 100% scale).
func WorkArea() (w, h int) {
	var r struct{ Left, Top, Right, Bottom int32 }
	const spiGetWorkArea = 0x0030
	ok, _, _ := procSystemParametersW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&r)), 0)
	if ok == 0 {
		return 0, 0
	}
	dpi := 96
	if procGetDpiForSystem.Find() == nil {
		if d, _, _ := procGetDpiForSystem.Call(); d > 0 {
			dpi = int(d)
		}
	}
	return int(r.Right-r.Left) * 96 / dpi, int(r.Bottom-r.Top) * 96 / dpi
}

// AllowForeground lets the program's other processes bring their windows
// to the front. Windows only allows that to the process the user is using,
// so the main window calls it before asking for a new window.
func AllowForeground() {
	const asfwAny = 0xFFFFFFFF
	procAllowSetForeground.Call(uintptr(asfwAny))
}

// FocusWhenShown waits for this process's window to appear and brings it
// to the front.
func FocusWhenShown(title string) {
	for i := 0; i < 50; i++ {
		if Focus(title) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func find(title string) uintptr {
	p, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return 0
	}
	h, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(p)))
	return h
}

// Focus brings the window with this exact title to the front.
func Focus(title string) bool {
	h := find(title)
	if h == 0 {
		return false
	}
	if iconic, _, _ := procIsIconic.Call(h); iconic != 0 {
		const swRestore = 9
		procShowWindow.Call(h, swRestore)
	}
	procSetForegroundWindow.Call(h)
	return true
}

// Close asks the window with this exact title to close.
func Close(title string) bool {
	h := find(title)
	if h == 0 {
		return false
	}
	const wmClose = 0x0010
	procPostMessageW.Call(h, wmClose, 0, 0)
	return true
}

// WaitExit waits until the process ends, for at most d.
func WaitExit(pid int, d time.Duration) {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return
	}
	defer windows.CloseHandle(h)
	windows.WaitForSingleObject(h, uint32(d/time.Millisecond))
}
