package winutil

import (
	"syscall"
	"unsafe"
)

// Putting one process's window inside another's: the games run in their
// own processes (own login, memory returned on close) but show inside the
// program's window.

var (
	procSetParent        = user32.NewProc("SetParent")
	procGetWindowLongPtr = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtr = user32.NewProc("SetWindowLongPtrW")
	procSetWindowPos     = user32.NewProc("SetWindowPos")
	procIsWindow         = user32.NewProc("IsWindow")
	procSetFocus         = user32.NewProc("SetFocus")
	procEnumChildWindows = user32.NewProc("EnumChildWindows")
	procGetParent        = user32.NewProc("GetParent")
	procIsWindowVisible  = user32.NewProc("IsWindowVisible")
	procGetAncestor      = user32.NewProc("GetAncestor")
)

// OnScreen tells whether a window is shown and its top window is not
// minimized.
func OnScreen(h uintptr) bool {
	if r, _, _ := procIsWindowVisible.Call(h); r == 0 {
		return false
	}
	const gaRoot = 2
	root, _, _ := procGetAncestor.Call(h, gaRoot)
	if root == 0 {
		root = h
	}
	r, _, _ := procIsIconic.Call(root)
	return r == 0
}

const (
	gwlStyle   = ^uintptr(15) // -16
	gwlExStyle = ^uintptr(19) // -20

	wsChild        = 0x40000000
	wsPopup        = 0x80000000
	wsCaption      = 0x00C00000
	wsThickFrame   = 0x00040000
	wsSysMenu      = 0x00080000
	wsMinimizeBox  = 0x00020000
	wsMaximizeBox  = 0x00010000
	wsClipSiblings = 0x04000000
	wsClipChildren = 0x02000000

	wsExAppWindow  = 0x00040000
	wsExWindowEdge = 0x00000100
	wsExClientEdge = 0x00000200
	wsExDlgFrame   = 0x00000001

	swpNoSize       = 0x0001
	swpNoMove       = 0x0002
	swpNoZOrder     = 0x0004
	swpNoActivate   = 0x0010
	swpFrameChanged = 0x0020
	swpShowWindow   = 0x0040
	swpHideWindow   = 0x0080

	swHide       = 0
	swShowNormal = 1
)

// Saved is a window's look before it went inside another.
type Saved struct{ Style, ExStyle uintptr }

// FindTop finds a top-level window (shown or hidden) by its title.
func FindTop(title string) uintptr {
	t, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return 0
	}
	h, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(t)))
	return h
}

func IsWindow(h uintptr) bool {
	r, _, _ := procIsWindow.Call(h)
	return r != 0
}

// Embed puts the window inside parent, without its frame, hidden until
// Place shows it.
func Embed(h, parent uintptr) Saved {
	style, _, _ := procGetWindowLongPtr.Call(h, gwlStyle)
	ex, _, _ := procGetWindowLongPtr.Call(h, gwlExStyle)
	saved := Saved{style, ex}
	procShowWindow.Call(h, swHide)
	ns := style&^(wsPopup|wsCaption|wsThickFrame|wsSysMenu|wsMinimizeBox|wsMaximizeBox) | wsChild | wsClipSiblings
	procSetWindowLongPtr.Call(h, gwlStyle, ns)
	procSetWindowLongPtr.Call(h, gwlExStyle, ex&^(wsExAppWindow|wsExWindowEdge|wsExClientEdge|wsExDlgFrame))
	procSetParent.Call(h, parent)
	procSetWindowPos.Call(h, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate|swpFrameChanged)
	clipSiblings(parent)
	return saved
}

// clipSiblings keeps the parent's own children (its page) from drawing
// over the game.
func clipSiblings(parent uintptr) {
	pp, _, _ := procGetWindowLongPtr.Call(parent, gwlStyle)
	procSetWindowLongPtr.Call(parent, gwlStyle, pp|wsClipChildren)
	cb := syscall.NewCallback(func(h, _ uintptr) uintptr {
		if p, _, _ := procGetParent.Call(h); p == parent {
			s, _, _ := procGetWindowLongPtr.Call(h, gwlStyle)
			if s&wsClipSiblings == 0 {
				procSetWindowLongPtr.Call(h, gwlStyle, s|wsClipSiblings)
			}
		}
		return 1
	})
	procEnumChildWindows.Call(parent, cb, 0)
}

// Place shows an embedded window at a spot of its parent, above the page.
func Place(h uintptr, x, y, w, ht int) {
	procSetWindowPos.Call(h, 0 /* HWND_TOP */, uintptr(x), uintptr(y), uintptr(w), uintptr(ht), swpShowWindow|swpNoActivate)
}

func Hide(h uintptr) { procShowWindow.Call(h, swHide) }

// FocusChild gives the keyboard to an embedded window.
func FocusChild(h uintptr) { procSetFocus.Call(h) }

// Release takes the window back out, as a normal window. show brings it to
// the front; otherwise it stays hidden (the game keeps running).
func Release(h uintptr, s Saved, show bool) {
	procShowWindow.Call(h, swHide)
	procSetParent.Call(h, 0)
	procSetWindowLongPtr.Call(h, gwlStyle, s.Style)
	procSetWindowLongPtr.Call(h, gwlExStyle, s.ExStyle)
	procSetWindowPos.Call(h, 0, 120, 80, 1280, 820, swpNoZOrder|swpFrameChanged|swpNoActivate)
	if show {
		procShowWindow.Call(h, swShowNormal)
		procSetForegroundWindow.Call(h)
	}
}
