// Package store keeps the settings (config.json) and the login tokens
// (secrets.bin, encrypted with DPAPI) in %APPDATA%\IdleTamerLives.
package store

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"idle-tamer-lives/internal/secure"
)

const PartnerListURL = "https://play.idletamer.com/api/streams/channels"

// Account is a Twitch or Kick login. The token lives in the secrets file.
type Account struct {
	ID       string `json:"id"`
	Platform string `json:"platform"` // "twitch" | "kick"
	Login    string `json:"login"`
	UserID   string `json:"userId"`
}

// Source was a channel list of the first versions (read once, to move its
// channels into the Idle Tamer game).
type Source struct {
	Kind string `json:"kind"`
	On   bool   `json:"on"`
	Text string `json:"text,omitempty"`
}

// Card is one account of a game: its own browser profile (folder
// webview/card<ID>), so each keeps its own login.
type Card struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Muted bool   `json:"muted,omitempty"`
	Float bool   `json:"float,omitempty"` // in a window of its own
	URL   string `json:"url,omitempty"`   // first versions only
}

// Game is a package: the game's site, its accounts and its streamers. The
// partner game (Idle Tamer) brings its own channel list, kept up to date by
// our server.
type Game struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	Partner  bool   `json:"partner,omitempty"`
	Channels string `json:"channels,omitempty"` // added by the player, one per line
	Slots    []Card `json:"slots"`
	// Rewards are the channel rewards the player marked as this game's
	// (their titles, folded); Nicks the game nick of each Twitch or Kick
	// account, sent with the rewards that ask for a text.
	Rewards []string          `json:"rewards,omitempty"`
	Nicks   map[string]string `json:"nicks,omitempty"`
}

const (
	PartnerID  = "idletamer"
	GameURL    = "https://play.idletamer.com"
	MaxGames   = 8
	MaxSlots   = 4  // accounts in one game
	MaxCards   = 16 // accounts in all games
	MaxRewards = 50 // rewards marked as a game's
)

type Config struct {
	Lang         string    `json:"lang"`
	LivesPerAcct int       `json:"livesPerAccount"`
	Games        []Game    `json:"games"`
	LiveGame     string    `json:"liveGame"` // the game whose streamers the lives play
	Accounts     []Account `json:"accounts"`
	Autostart    bool      `json:"autostart"`
	DataMBTotal  float64   `json:"dataMbTotal"`
	DataDay      string    `json:"dataDay"`
	DataMBToday  float64   `json:"dataMbToday"`
	Sources      []Source  `json:"sources,omitempty"` // first versions only
	Deck         []Card    `json:"deck,omitempty"`    // first versions only
}

func Default() Config {
	return Config{LivesPerAcct: 1}
}

// Card finds an account of any game.
func (c Config) Card(id int) (Game, Card, bool) {
	for _, g := range c.Games {
		for _, s := range g.Slots {
			if s.ID == id {
				return g, s, true
			}
		}
	}
	return Game{}, Card{}, false
}

// Game finds a game by its id.
func (c Config) Game(id string) (Game, bool) {
	for _, g := range c.Games {
		if g.ID == id {
			return g, true
		}
	}
	return Game{}, false
}

// FreeCardID is the lowest account number not in use (0 when all are).
func (c Config) FreeCardID() int {
	used := map[int]bool{}
	for _, g := range c.Games {
		for _, s := range g.Slots {
			used[s.ID] = true
		}
	}
	for id := 1; id <= MaxCards; id++ {
		if !used[id] {
			return id
		}
	}
	return 0
}

// Store guards the config and the secrets on disk.
type Store struct {
	mu      sync.Mutex
	dir     string
	cfg     Config
	secrets map[string]string
}

func Dir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		base = os.TempDir()
	}
	return filepath.Join(base, "IdleTamerLives")
}

func Open() (*Store, error) {
	s := &Store{dir: Dir(), cfg: normalize(Default()), secrets: map[string]string{}}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return nil, err
	}
	if b, err := os.ReadFile(filepath.Join(s.dir, "config.json")); err == nil {
		c := Default()
		if json.Unmarshal(b, &c) == nil {
			s.cfg = normalize(c)
		}
	}
	if b, err := os.ReadFile(filepath.Join(s.dir, "secrets.bin")); err == nil {
		if plain, err := secure.Unprotect(b); err == nil {
			_ = json.Unmarshal(plain, &s.secrets)
		}
	}
	return s, nil
}

func normalize(c Config) Config {
	if c.LivesPerAcct < 1 || c.LivesPerAcct > 2 {
		c.LivesPerAcct = 1
	}
	if len(c.Games) == 0 {
		c.Games = migrate(c)
	}
	c.Deck, c.Sources = nil, nil
	// The partner game is always there, first, with its own name and site.
	var partner *Game
	var games []Game
	for _, g := range c.Games {
		if g.ID == PartnerID {
			if partner == nil {
				g := g
				partner = &g
			}
			continue
		}
		if g.ID == "" || len(games) >= MaxGames-1 {
			continue
		}
		g.Partner = false
		games = append(games, g)
	}
	if partner == nil {
		partner = &Game{ID: PartnerID, Slots: []Card{{ID: 1}}}
	}
	partner.Name, partner.URL, partner.Partner = "Idle Tamer", GameURL, true
	c.Games = append([]Game{*partner}, games...)
	if _, ok := c.Game(c.LiveGame); !ok {
		c.LiveGame = PartnerID
	}
	// Each account number belongs to one account only.
	used := map[int]bool{}
	for i := range c.Games {
		g := &c.Games[i]
		if len(g.Channels) > 20000 {
			g.Channels = g.Channels[:20000]
		}
		if len(g.Rewards) > MaxRewards {
			g.Rewards = g.Rewards[:MaxRewards]
		}
		for k, v := range g.Nicks {
			if v == "" || len(g.Nicks) > 64 {
				delete(g.Nicks, k)
			}
		}
		var slots []Card
		for _, s := range g.Slots {
			if s.ID < 1 || s.ID > MaxCards || used[s.ID] || len(slots) >= MaxSlots {
				continue
			}
			used[s.ID] = true
			s.URL = ""
			slots = append(slots, s)
		}
		g.Slots = slots
	}
	return c
}

// migrate turns the first versions' deck and channel lists into games.
func migrate(c Config) []Game {
	it := Game{ID: PartnerID}
	for _, s := range c.Sources {
		if s.Kind == "mine" && s.On {
			it.Channels = s.Text
		}
	}
	var others []Game
	for _, d := range c.Deck {
		if d.URL == "" || d.URL == GameURL {
			it.Slots = append(it.Slots, Card{ID: d.ID, Name: d.Name, Muted: d.Muted, Float: d.Float})
			continue
		}
		others = append(others, Game{ID: "g" + strconv.Itoa(d.ID), Name: hostName(d.URL), URL: d.URL,
			Slots: []Card{{ID: d.ID, Name: d.Name, Muted: d.Muted, Float: d.Float}}})
	}
	if len(c.Deck) == 0 {
		it.Slots = []Card{{ID: 1}}
	}
	return append([]Game{it}, others...)
}

func hostName(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	return strings.TrimPrefix(u.Host, "www.")
}

func (s *Store) Path(name string) string { return filepath.Join(s.dir, name) }

// Config returns a copy of the settings.
func (s *Store) Config() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.cfg
	c.Accounts = append([]Account(nil), s.cfg.Accounts...)
	c.Games = make([]Game, len(s.cfg.Games))
	for i, g := range s.cfg.Games {
		g.Slots = append([]Card(nil), g.Slots...)
		g.Rewards = append([]string(nil), g.Rewards...)
		if g.Nicks != nil {
			nicks := make(map[string]string, len(g.Nicks))
			for k, v := range g.Nicks {
				nicks[k] = v
			}
			g.Nicks = nicks
		}
		c.Games[i] = g
	}
	return c
}

// Update changes the settings and saves them.
func (s *Store) Update(fn func(*Config)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.cfg)
	s.cfg = normalize(s.cfg)
	return s.saveConfig()
}

func (s *Store) saveConfig() error {
	b, err := json.MarshalIndent(s.cfg, "", " ")
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(s.dir, "config.json"), b)
}

func (s *Store) Secret(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.secrets[id]
}

// SetSecret stores (or, with an empty value, deletes) a token.
func (s *Store) SetSecret(id, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if value == "" {
		delete(s.secrets, id)
	} else {
		s.secrets[id] = value
	}
	plain, err := json.Marshal(s.secrets)
	if err != nil {
		return err
	}
	enc, err := secure.Protect(plain)
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(s.dir, "secrets.bin"), enc)
}

func writeAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// WriteFile saves one of the program's own files (in its folder) safely.
func (s *Store) WriteFile(name string, b []byte) error { return writeAtomic(s.Path(name), b) }
