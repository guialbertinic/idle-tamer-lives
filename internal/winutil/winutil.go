// Package winutil has the few Win32 calls the program needs: find a window
// by its title to bring it forward or close it.
package winutil

import (
	"syscall"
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
)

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
