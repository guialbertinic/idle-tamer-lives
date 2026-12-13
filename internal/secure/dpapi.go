// Package secure encrypts small secrets (login tokens) with the Windows DPAPI.
// Only the same Windows user on the same PC can decrypt them.
package secure

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

// entropy ties the blobs to this program: another app running as the same
// user still needs this value to decrypt them.
var entropy = []byte("idle-tamer-lives/v1")

func blob(b []byte) *windows.DataBlob {
	if len(b) == 0 {
		return &windows.DataBlob{}
	}
	return &windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
}

func takeOut(out *windows.DataBlob) []byte {
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...)
}

// Protect encrypts data for the current Windows user.
func Protect(data []byte) ([]byte, error) {
	var out windows.DataBlob
	const uiForbidden = 0x1
	if err := windows.CryptProtectData(blob(data), nil, blob(entropy), 0, nil, uiForbidden, &out); err != nil {
		return nil, err
	}
	return takeOut(&out), nil
}

// Unprotect decrypts data made by Protect.
func Unprotect(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("empty")
	}
	var out windows.DataBlob
	const uiForbidden = 0x1
	if err := windows.CryptUnprotectData(blob(data), nil, blob(entropy), 0, nil, uiForbidden, &out); err != nil {
		return nil, err
	}
	return takeOut(&out), nil
}
