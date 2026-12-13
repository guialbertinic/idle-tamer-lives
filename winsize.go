package main

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"idle-tamer-lives/internal/store"
	"idle-tamer-lives/internal/winutil"
)

// winSize is the main window's size, kept between openings in
// window.json (only the window process writes it).
type winSize struct {
	W   int  `json:"w"`
	H   int  `json:"h"`
	Max bool `json:"max"`
}

const (
	defaultW, defaultH = 1200, 760
	minW, minH         = 420, 560
)

func winSizePath() string { return filepath.Join(store.Dir(), "window.json") }

// loadWinSize returns the saved size, or a large default, fitted to the
// screen's free area.
func loadWinSize() winSize {
	s := winSize{W: defaultW, H: defaultH}
	if b, err := os.ReadFile(winSizePath()); err == nil {
		var saved winSize
		if json.Unmarshal(b, &saved) == nil && saved.W >= minW && saved.H >= minH {
			s = saved
		}
	}
	if aw, ah := winutil.WorkArea(); aw > 0 && ah > 0 {
		s.W = min(s.W, aw-32)
		s.H = min(s.H, ah-32)
	}
	s.W, s.H = max(s.W, minW), max(s.H, minH)
	return s
}

// keepWinSize saves the size when the window closes. When it is maximised
// the last normal size stays.
func keepWinSize(w *application.WebviewWindow, start winSize) {
	w.RegisterHook(events.Common.WindowClosing, func(*application.WindowEvent) {
		s := start
		s.Max = w.IsMaximised()
		if !s.Max && !w.IsMinimised() {
			s.W, s.H = w.Size()
		}
		if s.W < minW || s.H < minH {
			return
		}
		if b, err := json.Marshal(s); err == nil {
			_ = os.WriteFile(winSizePath(), b, 0o600)
		}
	})
}
