package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"idle-tamer-lives/internal/store"
	"idle-tamer-lives/internal/winutil"
)

// Child is a window running in its own process, so that closing it gives
// all of its memory (and its browser engine) back to Windows.
type Child struct {
	Title string
	cmd   *exec.Cmd
	once  sync.Once
	done  chan struct{}
}

func (c *Child) Alive() bool {
	if c == nil {
		return false
	}
	select {
	case <-c.done:
		return false
	default:
		return true
	}
}

// Close asks the window to close and, if it does not, ends the process.
func (c *Child) Close() {
	if !c.Alive() {
		return
	}
	winutil.Close(c.Title)
	go func() {
		select {
		case <-c.done:
		case <-time.After(5 * time.Second):
			_ = c.cmd.Process.Kill()
		}
	}()
}

func (c *Child) Focus() { winutil.Focus(c.Title) }

// Wait waits for the process to end, for at most d.
func (c *Child) Wait(d time.Duration) {
	if c == nil {
		return
	}
	select {
	case <-c.done:
	case <-time.After(d):
	}
}

// ChildEnv is given to every child (the local API address and its key).
var ChildEnv []string

func spawn(title string, onExit func(), args ...string) (*Child, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(exe, args...)
	cmd.Env = append(os.Environ(), ChildEnv...)
	cmd.Env = append(cmd.Env, "ITL_TITLE="+title)
	if os.Getenv("ITL_DEBUG_CHILD") != "" {
		if f, err := os.Create(filepath.Join(os.TempDir(), "itl-child-"+args[0][2:]+".log")); err == nil {
			cmd.Stdout, cmd.Stderr = f, f
		}
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	c := &Child{Title: title, cmd: cmd, done: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		close(c.done)
		if onExit != nil {
			onExit()
		}
	}()
	return c, nil
}

// OpenUI opens the main window, or brings it forward if it is open.
func (e *Engine) OpenUI() {
	e.mu.Lock()
	if e.ui.Alive() {
		ui := e.ui
		e.mu.Unlock()
		ui.Focus()
		return
	}
	e.mu.Unlock()
	c, err := spawn("Idle Tamer Lives", e.changed, "--ui")
	if err != nil {
		return
	}
	e.mu.Lock()
	e.ui = c
	e.mu.Unlock()
}

// UIOpen reports whether the main window is open.
func (e *Engine) UIOpen() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.ui.Alive()
}

// OpenCard opens a deck card: the game with that card's own browser
// profile. Unless float, it starts hidden and the main window shows it inside.
func (e *Engine) OpenCard(id int, float bool) {
	g, _, ok := e.st.Config().Card(id)
	if !ok || g.URL == "" {
		return
	}
	title, url := cardTitle(id, g.Name), g.URL
	e.mu.Lock()
	if old := e.cards[id]; old.Alive() {
		e.mu.Unlock()
		if float {
			old.Focus()
		}
		return
	}
	e.mu.Unlock()
	args := []string{"--card", strconv.Itoa(id), "--url", url}
	if !float {
		args = append(args, "--embed")
	}
	c, err := spawn(title, func() { e.livesLeave(g.ID, false); e.changed() }, args...)
	if err != nil {
		return
	}
	e.mu.Lock()
	e.cards[id] = c
	e.mu.Unlock()
	e.livesFollow(g.ID)
}

func (e *Engine) CloseCard(id int) {
	e.mu.Lock()
	c := e.cards[id]
	e.mu.Unlock()
	c.Close()
}

// MuteCard turns a game's sound off or on (the game applies it within a second).
func (e *Engine) MuteCard(id int, muted bool) error {
	err := e.st.Update(func(c *store.Config) {
		forCard(c, id, func(s *store.Card) { s.Muted = muted })
	})
	e.changed()
	return err
}

// CardMuted tells a game whether its sound is off.
func (e *Engine) CardMuted(id int) bool {
	_, s, _ := e.st.Config().Card(id)
	return s.Muted
}

func cardTitle(id int, game string) string {
	t := "Deck " + strconv.Itoa(id)
	if game != "" {
		t += " - " + game
	}
	return t
}

// forCard changes one account of any game.
func forCard(c *store.Config, id int, fn func(*store.Card)) {
	for gi := range c.Games {
		for si := range c.Games[gi].Slots {
			if c.Games[gi].Slots[si].ID == id {
				fn(&c.Games[gi].Slots[si])
			}
		}
	}
}

// CloseChildren closes every window (when the program quits).
func (e *Engine) CloseChildren() {
	e.mu.Lock()
	list := []*Child{e.ui, e.kickChild}
	for _, c := range e.cards {
		list = append(list, c)
	}
	e.mu.Unlock()
	for _, c := range list {
		c.Close()
	}
}
