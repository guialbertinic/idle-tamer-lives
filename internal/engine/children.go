package engine

import (
	neturl "net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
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
	cfg := e.st.Config()
	var title, url string
	for _, c := range cfg.Deck {
		if c.ID == id {
			title, url = cardTitle(c.ID, c.Name, c.URL), c.URL
		}
	}
	if url == "" {
		return
	}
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
	c, err := spawn(title, e.changed, args...)
	if err != nil {
		return
	}
	e.mu.Lock()
	e.cards[id] = c
	e.mu.Unlock()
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
		for i := range c.Deck {
			if c.Deck[i].ID == id {
				c.Deck[i].Muted = muted
			}
		}
	})
	e.changed()
	return err
}

// CardMuted tells a game whether its sound is off.
func (e *Engine) CardMuted(id int) bool {
	for _, c := range e.st.Config().Deck {
		if c.ID == id {
			return c.Muted
		}
	}
	return false
}

func cardTitle(id int, name, site string) string {
	if name == "" {
		if u, err := neturl.Parse(site); err == nil {
			name = strings.TrimPrefix(u.Host, "www.")
		}
	}
	t := "Deck " + strconv.Itoa(id)
	if name != "" {
		t += " - " + name
	}
	return t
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
