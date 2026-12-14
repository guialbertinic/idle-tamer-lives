package engine

import (
	"context"
	"errors"
	"time"

	"idle-tamer-lives/internal/update"
)

// UpdateRepo is the GitHub repository releases come from (set by main at
// build time). Empty means no update checks.
var UpdateRepo string

// Restart is set by main: it starts the given program file and quits this
// one, reopening the window when it was open.
var Restart func(path string, withUI bool)

type updState struct {
	rel     *update.Release
	checked time.Time
	busy    bool   // checking or installing
	err     string // "check" | "install" | ""
}

// UpdateView is what the window shows about updates.
type UpdateView struct {
	Version string `json:"version,omitempty"` // a newer version is ready
	Page    string `json:"page,omitempty"`
	Busy    bool   `json:"busy,omitempty"`
	Error   string `json:"error,omitempty"`
	Checked bool   `json:"checked,omitempty"` // checked at least once
	On      bool   `json:"on"`                // this build can update itself
}

func (e *Engine) updateViewLocked() UpdateView {
	v := UpdateView{Busy: e.upd.busy, Error: e.upd.err, Checked: !e.upd.checked.IsZero(), On: UpdateRepo != ""}
	if e.upd.rel != nil {
		v.Version, v.Page = e.upd.rel.Version, e.upd.rel.Page
	}
	return v
}

// updateLoop looks for a new version a minute after start and then daily.
func (e *Engine) updateLoop(ctx context.Context) {
	if UpdateRepo == "" {
		return
	}
	update.CleanOld()
	t := time.NewTimer(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		_ = e.CheckUpdate(ctx)
		t.Reset(24 * time.Hour)
	}
}

// CheckUpdate asks GitHub for a newer version now.
func (e *Engine) CheckUpdate(ctx context.Context) error {
	e.mu.Lock()
	if e.upd.busy {
		e.mu.Unlock()
		return nil
	}
	e.upd.busy = true
	e.mu.Unlock()
	e.changed()

	c, cancel := context.WithTimeout(ctx, 30*time.Second)
	rel, err := update.Latest(c, UpdateRepo, Version)
	cancel()

	e.mu.Lock()
	e.upd.busy = false
	e.upd.checked = time.Now()
	if err != nil {
		e.upd.err = "check"
	} else {
		e.upd.err = ""
		if rel != nil && (e.upd.rel == nil || e.upd.rel.Version != rel.Version) {
			e.stats.event(Event{Kind: "update", Detail: rel.Version})
		}
		e.upd.rel = rel
	}
	e.mu.Unlock()
	e.changed()
	return err
}

// InstallUpdate downloads the new version, checks it and restarts into it.
func (e *Engine) InstallUpdate(ctx context.Context) error {
	e.mu.Lock()
	rel := e.upd.rel
	if rel == nil || e.upd.busy || Restart == nil {
		e.mu.Unlock()
		return errors.New("no update")
	}
	e.upd.busy = true
	e.upd.err = ""
	withUI := e.ui.Alive()
	e.mu.Unlock()
	e.changed()

	path, err := update.Install(ctx, rel)

	e.mu.Lock()
	e.upd.busy = false
	if err != nil {
		e.upd.err = "install"
	}
	e.mu.Unlock()
	e.changed()
	if err != nil {
		return err
	}
	go Restart(path, withUI)
	return nil
}
