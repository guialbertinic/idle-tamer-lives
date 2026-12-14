// Package store keeps the settings (config.json) and the login tokens
// (secrets.bin, encrypted with DPAPI) in %APPDATA%\IdleTamerLives.
package store

import (
	"encoding/json"
	"os"
	"path/filepath"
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

// Source is a list of channels. Kind: "partners" (our list), "mine"
// (pasted by hand) or "url" (another game's list, same JSON format).
type Source struct {
	Kind    string `json:"kind"`
	On      bool   `json:"on"`
	URL     string `json:"url,omitempty"`
	Text    string `json:"text,omitempty"` // "mine": one channel per line
	Label   string `json:"label,omitempty"`
	partner bool
}

// Card is one deck card: a game login with its own browser profile.
type Card struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	URL   string `json:"url"`
	Color string `json:"color,omitempty"`
	Muted bool   `json:"muted,omitempty"`
}

type Config struct {
	Lang         string    `json:"lang"`
	LivesPerAcct int       `json:"livesPerAccount"`
	Sources      []Source  `json:"sources"`
	Accounts     []Account `json:"accounts"`
	Deck         []Card    `json:"deck"`
	Autostart    bool      `json:"autostart"`
	DataMBTotal  float64   `json:"dataMbTotal"`
	DataDay      string    `json:"dataDay"`
	DataMBToday  float64   `json:"dataMbToday"`
}

const GameURL = "https://play.idletamer.com"

func Default() Config {
	deck := make([]Card, 4)
	for i := range deck {
		deck[i] = Card{ID: i + 1, URL: GameURL}
	}
	return Config{
		Lang:         "",
		LivesPerAcct: 1,
		Sources: []Source{
			{Kind: "partners", On: true, URL: PartnerListURL},
			{Kind: "mine", On: true},
			{Kind: "url", On: false},
		},
		Deck: deck,
	}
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
	s := &Store{dir: Dir(), cfg: Default(), secrets: map[string]string{}}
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
	has := map[string]bool{}
	for _, src := range c.Sources {
		has[src.Kind] = true
	}
	for _, d := range Default().Sources {
		if !has[d.Kind] {
			c.Sources = append(c.Sources, d)
		}
	}
	for i := range c.Sources {
		if c.Sources[i].Kind == "partners" {
			c.Sources[i].URL = PartnerListURL
		}
	}
	for len(c.Deck) < 4 {
		c.Deck = append(c.Deck, Card{ID: len(c.Deck) + 1, URL: GameURL})
	}
	for i := range c.Deck {
		if c.Deck[i].URL == "" {
			c.Deck[i].URL = GameURL
		}
	}
	return c
}

func (s *Store) Path(name string) string { return filepath.Join(s.dir, name) }

// Config returns a copy of the settings.
func (s *Store) Config() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.cfg
	c.Sources = append([]Source(nil), s.cfg.Sources...)
	c.Accounts = append([]Account(nil), s.cfg.Accounts...)
	c.Deck = append([]Card(nil), s.cfg.Deck...)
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
