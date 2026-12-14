package engine

import (
	"errors"
	"net/url"
	"os"
	"strings"
	"time"

	"idle-tamer-lives/internal/store"
)

// The games: packages of a site, its accounts (each with its own browser
// profile) and its streamers. Several games can run at once, but the lives
// play the streamers of one game only, the one in Config.LiveGame.

var (
	// The texts are codes: the window shows them in the player's language.
	errNoGame    = errors.New("noGame")
	errPartner   = errors.New("partner")
	errFull      = errors.New("full")
	errTooMany   = errors.New("tooMany")
	errBadSite   = errors.New("badSite")
	errNoAccount = errors.New("noAccount")
)

// ProfileDir is the browser profile folder of an account (set by main).
var ProfileDir func(id int) string

// siteURL checks a game's site: any https address.
func siteURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errBadSite
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || len(raw) > 300 {
		return "", errBadSite
	}
	return u.String(), nil
}

func cleanName(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > max {
		s = string(r[:max])
	}
	return s
}

func hostOf(site string) string {
	u, err := url.Parse(site)
	if err != nil {
		return site
	}
	return strings.TrimPrefix(u.Host, "www.")
}

// NewGame is what the "Add game" window sends.
type NewGame struct {
	Name     string `json:"name"`
	URL      string `json:"url"`
	Channels string `json:"channels"`
	Accounts int    `json:"accounts"`
}

// AddGame adds a game (stopped) and returns its id.
func (e *Engine) AddGame(n NewGame) (string, error) {
	site, err := siteURL(n.URL)
	if err != nil {
		return "", err
	}
	name := cleanName(n.Name, 32)
	if name == "" {
		name = hostOf(site)
	}
	if n.Accounts < 1 || n.Accounts > store.MaxSlots {
		n.Accounts = 1
	}
	if len(n.Channels) > 20000 {
		n.Channels = n.Channels[:20000]
	}
	id := "g" + newID()
	cfg := e.st.Config()
	if len(cfg.Games) >= store.MaxGames {
		return "", errTooMany
	}
	free := 0
	for i := 1; i <= store.MaxCards; i++ {
		if _, _, used := cfg.Card(i); !used {
			free++
		}
	}
	if free < n.Accounts {
		return "", errFull
	}
	e.cleanProfiles() // a new account starts without anyone's login
	err = e.st.Update(func(c *store.Config) {
		g := store.Game{ID: id, Name: name, URL: site, Channels: n.Channels}
		c.Games = append(c.Games, g)
		for i := 0; i < n.Accounts; i++ {
			if cid := c.FreeCardID(); cid > 0 {
				last := &c.Games[len(c.Games)-1]
				last.Slots = append(last.Slots, store.Card{ID: cid})
			}
		}
	})
	e.changed()
	return id, err
}

// EditGame changes a game's name and site.
func (e *Engine) EditGame(id, name, site string) error {
	if id == store.PartnerID {
		return errPartner
	}
	u, err := siteURL(site)
	if err != nil {
		return err
	}
	name = cleanName(name, 32)
	if name == "" {
		name = hostOf(u)
	}
	return e.updateGame(id, func(g *store.Game) { g.Name, g.URL = name, u })
}

// RemoveGame closes a game's accounts and deletes them with their logins.
func (e *Engine) RemoveGame(id string) error {
	if id == store.PartnerID {
		return errPartner
	}
	g, ok := e.st.Config().Game(id)
	if !ok {
		return errNoGame
	}
	e.livesLeave(id, true)
	err := e.st.Update(func(c *store.Config) {
		for i := range c.Games {
			if c.Games[i].ID == id {
				c.Games = append(c.Games[:i], c.Games[i+1:]...)
				break
			}
		}
	})
	for _, s := range g.Slots {
		e.dropCard(s.ID)
	}
	e.Wake()
	return err
}

// StartGame opens all of a game's accounts.
func (e *Engine) StartGame(id string) error {
	g, ok := e.st.Config().Game(id)
	if !ok {
		return errNoGame
	}
	for _, s := range g.Slots {
		e.OpenCard(s.ID, s.Float)
	}
	e.changed()
	return nil
}

// StopGame closes all of a game's accounts.
func (e *Engine) StopGame(id string) error {
	g, ok := e.st.Config().Game(id)
	if !ok {
		return errNoGame
	}
	e.livesLeave(id, true)
	for _, s := range g.Slots {
		e.CloseCard(s.ID)
	}
	e.changed()
	return nil
}

// SetLiveGame makes the lives play a game's streamers.
func (e *Engine) SetLiveGame(id string) error {
	if _, ok := e.st.Config().Game(id); !ok {
		return errNoGame
	}
	return e.setLive(id)
}

func (e *Engine) setLive(id string) error {
	if e.st.Config().LiveGame == id {
		return nil
	}
	err := e.st.Update(func(c *store.Config) { c.LiveGame = id })
	e.afterChannels(false)
	e.changed()
	return err
}

// livesFollow moves the lives to a game that started running, unless the
// game that has them is running too (then the player chooses).
func (e *Engine) livesFollow(id string) {
	cfg := e.st.Config()
	if cfg.LiveGame == id {
		return
	}
	e.mu.Lock()
	busy := e.runningLocked(cfg, cfg.LiveGame)
	e.mu.Unlock()
	if !busy {
		_ = e.setLive(id)
	}
}

// livesLeave moves the lives from a game that stopped (or is stopping) to
// another game still running. With no other game running they stay, so the
// lives go on with no game open.
func (e *Engine) livesLeave(id string, stopping bool) {
	cfg := e.st.Config()
	if cfg.LiveGame != id {
		return
	}
	e.mu.Lock()
	next := ""
	if stopping || !e.runningLocked(cfg, id) {
		for _, g := range cfg.Games {
			if g.ID != id && e.runningLocked(cfg, g.ID) {
				next = g.ID
				break
			}
		}
	}
	e.mu.Unlock()
	if next != "" {
		_ = e.setLive(next)
	}
}

// runningLocked reports whether some of a game's accounts are open.
func (e *Engine) runningLocked(cfg store.Config, id string) bool {
	g, ok := cfg.Game(id)
	if !ok {
		return false
	}
	for _, s := range g.Slots {
		if e.cards[s.ID].Alive() {
			return true
		}
	}
	return false
}

// SetChannels replaces the streamers the player added to a game.
func (e *Engine) SetChannels(id, text string) error {
	if len(text) > 20000 {
		return errors.New("tooLong")
	}
	if err := e.updateGame(id, func(g *store.Game) { g.Channels = text }); err != nil {
		return err
	}
	e.afterChannels(false)
	return nil
}

func (e *Engine) afterChannels(partner bool) {
	if partner {
		go e.refreshLists(e.ctx)
	}
	select {
	case e.recheck <- struct{}{}:
	default:
	}
	e.Wake()
}

// AddSlot gives a game one more account and returns its number.
func (e *Engine) AddSlot(gameID string) (int, error) {
	cfg := e.st.Config()
	g, ok := cfg.Game(gameID)
	if !ok {
		return 0, errNoGame
	}
	id := cfg.FreeCardID()
	if id == 0 || len(g.Slots) >= store.MaxSlots {
		return 0, errFull
	}
	e.cleanProfiles() // a new account starts without anyone's login
	err := e.updateGame(gameID, func(g *store.Game) { g.Slots = append(g.Slots, store.Card{ID: id}) })
	return id, err
}

// RemoveSlot closes an account and deletes it with its login.
func (e *Engine) RemoveSlot(id int) error {
	if _, _, ok := e.st.Config().Card(id); !ok {
		return errNoAccount
	}
	err := e.st.Update(func(c *store.Config) {
		for gi := range c.Games {
			slots := c.Games[gi].Slots[:0]
			for _, s := range c.Games[gi].Slots {
				if s.ID != id {
					slots = append(slots, s)
				}
			}
			c.Games[gi].Slots = slots
		}
	})
	e.dropCard(id)
	return err
}

// RenameSlot names an account (empty: "Account N").
func (e *Engine) RenameSlot(id int, name string) error {
	return e.updateCard(id, func(s *store.Card) { s.Name = cleanName(name, 24) })
}

// SetFloat keeps an account in a window of its own (or inside the main one).
func (e *Engine) SetFloat(id int, float bool) error {
	return e.updateCard(id, func(s *store.Card) { s.Float = float })
}

func (e *Engine) updateGame(id string, fn func(*store.Game)) error {
	if _, ok := e.st.Config().Game(id); !ok {
		return errNoGame
	}
	err := e.st.Update(func(c *store.Config) {
		for i := range c.Games {
			if c.Games[i].ID == id {
				fn(&c.Games[i])
			}
		}
	})
	e.changed()
	return err
}

func (e *Engine) updateCard(id int, fn func(*store.Card)) error {
	if _, _, ok := e.st.Config().Card(id); !ok {
		return errNoAccount
	}
	err := e.st.Update(func(c *store.Config) { forCard(c, id, fn) })
	e.changed()
	return err
}

// dropCard closes an account's window and, once it is gone, deletes its
// browser profile (the login), so a new account with the same number
// starts clean.
func (e *Engine) dropCard(id int) {
	e.mu.Lock()
	c := e.cards[id]
	delete(e.cards, id)
	e.mu.Unlock()
	go func() {
		if c.Alive() {
			c.Close()
			c.Wait(10 * time.Second)
		}
		// The browser engine may hold its files a few seconds longer.
		for i := 0; i < 15; i++ {
			if e.cleanProfiles() {
				return
			}
			time.Sleep(2 * time.Second)
		}
	}()
}

// cleanProfiles deletes the browser profiles of accounts that no longer
// exist (also those left by a removal the program could not finish). It
// reports whether none is left.
func (e *Engine) cleanProfiles() bool {
	if ProfileDir == nil {
		return true
	}
	cfg := e.st.Config()
	clean := true
	for id := 1; id <= store.MaxCards; id++ {
		if _, _, used := cfg.Card(id); used {
			continue
		}
		e.mu.Lock()
		alive := e.cards[id].Alive()
		e.mu.Unlock()
		dir := ProfileDir(id)
		if _, err := os.Stat(dir); alive || err != nil {
			continue
		}
		if os.RemoveAll(dir) != nil {
			clean = false
		}
	}
	return clean
}
