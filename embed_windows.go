package main

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"strconv"
	"sync"

	"idle-tamer-lives/internal/winutil"
)

// embedder keeps the open games inside the main window. The page says
// which games stay inside, which one shows and where (layout); games it
// leaves out go back to being windows of their own.
type embedder struct {
	mu     sync.Mutex
	parent func() uintptr
	wins   map[int]*embeddedWin
}

type embeddedWin struct {
	hwnd  uintptr
	saved winutil.Saved
	shown bool
}

type layoutReq struct {
	Cards  map[string]string `json:"cards"` // id -> window title, the games kept inside
	Float  []int             `json:"float"` // games taken out to a window of their own
	Active int               `json:"active"`
	Focus  bool              `json:"focus"`
	X      float64           `json:"x"`
	Y      float64           `json:"y"`
	W      float64           `json:"w"`
	H      float64           `json:"h"`
	DPR    float64           `json:"dpr"`
}

func newEmbedder(parent func() uintptr) *embedder {
	return &embedder{parent: parent, wins: map[int]*embeddedWin{}}
}

func (e *embedder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req layoutReq
	if r.Method != http.MethodPost || json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(&req) != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	inside := e.layout(req)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"inside": inside})
}

func (e *embedder) layout(req layoutReq) []int {
	parent := e.parent()
	e.mu.Lock()
	defer e.mu.Unlock()
	want := map[int]string{}
	for k, t := range req.Cards {
		if id, err := strconv.Atoi(k); err == nil && id > 0 && id <= 16 && t != "" {
			want[id] = t
		}
	}
	float := map[int]bool{}
	for _, id := range req.Float {
		float[id] = true
	}
	// Games closed or taken out by the page (a game being closed goes out
	// hidden, so its window can be asked to close).
	for id, ew := range e.wins {
		if !winutil.IsWindow(ew.hwnd) {
			delete(e.wins, id)
		} else if _, ok := want[id]; !ok {
			winutil.Release(ew.hwnd, ew.saved, float[id])
			delete(e.wins, id)
		}
	}
	if parent == 0 {
		return nil
	}
	for id, title := range want {
		if e.wins[id] != nil {
			continue
		}
		if h := winutil.FindTop(title); h != 0 {
			e.wins[id] = &embeddedWin{hwnd: h, saved: winutil.Embed(h, parent)}
		}
	}
	dpr := req.DPR
	if dpr <= 0 || dpr > 8 {
		dpr = 1
	}
	px := func(v float64) int { return int(math.Round(v * dpr)) }
	inside := []int{}
	for id, ew := range e.wins {
		inside = append(inside, id)
		if id == req.Active && req.W >= 50 && req.H >= 50 {
			winutil.Place(ew.hwnd, px(req.X), px(req.Y), px(req.W), px(req.H))
			if !ew.shown || req.Focus {
				winutil.FocusChild(ew.hwnd)
			}
			ew.shown = true
		} else if ew.shown {
			winutil.Hide(ew.hwnd)
			ew.shown = false
		}
	}
	return inside
}

// releaseAll gives the games back when the main window closes: they stay
// hidden and keep running, and come back inside when it opens again.
func (e *embedder) releaseAll() {
	e.mu.Lock()
	defer e.mu.Unlock()
	for id, ew := range e.wins {
		if winutil.IsWindow(ew.hwnd) {
			winutil.Release(ew.hwnd, ew.saved, false)
		}
		delete(e.wins, id)
	}
}
