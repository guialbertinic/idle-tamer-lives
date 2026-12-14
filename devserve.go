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
	// ITL_DEV_VIEW=<page> opens the main window on that page.
	if v := os.Getenv("ITL_DEV_VIEW"); v != "" {
		uiStart = "/#" + v
	}
	devUI = func(addr, key string) {
		if listen := os.Getenv("ITL_DEV_UI"); listen != "" {
			h := uiHandler(addr, key)
			// ITL_DEV_FRONTEND=<folder> serves the page from disk, to edit it
			// without rebuilding.
			if dir := os.Getenv("ITL_DEV_FRONTEND"); dir != "" {
				h = uiHandlerFS(addr, key, os.DirFS(dir))
			}
			go http.ListenAndServe(listen, h)
		}
	}
}
