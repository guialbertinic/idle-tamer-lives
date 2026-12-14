package main

import (
	"errors"
	"reflect"
	"syscall"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows"
)

// The game windows use two switches of the browser engine (WebView2) that
// Wails does not offer: sound off and lower memory. They are reached
// through the engine's own COM interface. Call them on the window's thread
// (application.InvokeSync).

var errNoWebview = errors.New("webview not ready")

// webview finds the window's ICoreWebView2 (a field of Wails v3.1.0's
// Windows window; go.mod pins that version).
func webview(win *application.WebviewWindow) unsafe.Pointer {
	v := reflect.ValueOf(win).Elem().FieldByName("impl")
	if !v.IsValid() || v.IsNil() {
		return nil
	}
	v = v.Elem()
	if v.Kind() != reflect.Ptr || v.IsNil() {
		return nil
	}
	c := v.Elem().FieldByName("chromium")
	if !c.IsValid() || c.Kind() != reflect.Ptr || c.IsNil() {
		return nil
	}
	w := c.Elem().FieldByName("webview")
	if !w.IsValid() || w.Kind() != reflect.Ptr || w.IsNil() {
		return nil
	}
	return w.UnsafePointer()
}

// method calls entry i of a COM object's table.
func method(obj unsafe.Pointer, i int, args ...uintptr) uintptr {
	table := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(table, i*int(unsafe.Sizeof(uintptr(0)))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(obj)}, args...)...)
	return r
}

// query asks the engine for a newer version of its interface.
func query(obj unsafe.Pointer, iid string) unsafe.Pointer {
	g, err := windows.GUIDFromString(iid)
	if err != nil {
		return nil
	}
	var out unsafe.Pointer
	if method(obj, 0, uintptr(unsafe.Pointer(&g)), uintptr(unsafe.Pointer(&out))) != 0 {
		return nil
	}
	return out
}

func callOn(win *application.WebviewWindow, iid string, index int, arg uintptr) error {
	wv := webview(win)
	if wv == nil {
		return errNoWebview
	}
	o := query(wv, iid)
	if o == nil {
		return errors.New("browser engine too old")
	}
	defer method(o, 2) // Release
	if hr := method(o, index, arg); hr != 0 {
		return syscall.Errno(hr)
	}
	return nil
}

// setMuted turns the game's sound off or on (ICoreWebView2_8.put_IsMuted).
func setMuted(win *application.WebviewWindow, muted bool) error {
	var v uintptr
	if muted {
		v = 1
	}
	return callOn(win, "{E9632730-6E1E-43AB-B7B8-7B2C9E62E094}", 84, v)
}

// setMemoryLow asks the engine to keep less memory while the game is not on
// screen (ICoreWebView2_19.put_MemoryUsageTargetLevel: 0 normal, 1 low).
func setMemoryLow(win *application.WebviewWindow, low bool) error {
	var v uintptr
	if low {
		v = 1
	}
	return callOn(win, "{6921f954-79b0-437f-a997-c85811897c68}", 120, v)
}
