//go:build dev

package main

import (
	"net/http"
	"os"
)

// Development only (go build -tags dev): with ITL_DEV_UI=127.0.0.1:port the
// main window is also served on plain HTTP, to test the page in a browser.
// Release builds do not have this.
func init() {
	devUI = func(addr, key string) {
		if listen := os.Getenv("ITL_DEV_UI"); listen != "" {
			go http.ListenAndServe(listen, uiHandler(addr, key))
		}
	}
}
