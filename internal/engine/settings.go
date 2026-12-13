package engine

import (
	"errors"
	"net/url"
	"strings"

	"idle-tamer-lives/internal/sources"
	"idle-tamer-lives/internal/store"
)

func parseMineCount(text string) []sources.Channel { return sources.ParseMine(text) }

// Settings is what the window can change. Nil fields stay as they are.
type Settings struct {
	Lang         *string        `json:"lang"`
	LivesPerAcct *int           `json:"livesPerAccount"`
	Autostart    *bool          `json:"autostart"`
	Sources      []store.Source `json:"sources"`
	Card         *store.Card    `json:"card"`
}

// SetAutostart is set by main (it needs the window toolkit).
var SetAutostart func(on bool) error

func (e *Engine) Apply(s Settings) error {
	if s.Autostart != nil && SetAutostart != nil {
		if err := SetAutostart(*s.Autostart); err != nil {
			return err
		}
	}
	if s.Sources != nil {
		if len(s.Sources) > 8 {
			return errors.New("too many sources")
		}
		for i := range s.Sources {
			src := &s.Sources[i]
			src.URL = strings.TrimSpace(src.URL)
			if len(src.Text) > 20000 {
				src.Text = src.Text[:20000]
			}
			if src.Kind == "url" && src.URL != "" {
				u, err := url.Parse(src.URL)
				if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
					return errors.New("bad url")
				}
			}
			if src.Kind != "partners" && src.Kind != "mine" && src.Kind != "url" {
				return errors.New("bad source")
			}
		}
	}
	if s.Card != nil {
		s.Card.Name = strings.TrimSpace(s.Card.Name)
		if len([]rune(s.Card.Name)) > 24 {
			s.Card.Name = string([]rune(s.Card.Name)[:24])
		}
		u, err := cardURL(s.Card.URL)
		if err != nil {
			return err
		}
		s.Card.URL = u
	}
	err := e.st.Update(func(c *store.Config) {
		if s.Lang != nil && (*s.Lang == "pt" || *s.Lang == "en" || *s.Lang == "es") {
			c.Lang = *s.Lang
		}
		if s.LivesPerAcct != nil {
			c.LivesPerAcct = *s.LivesPerAcct
		}
		if s.Autostart != nil {
			c.Autostart = *s.Autostart
		}
		if s.Sources != nil {
			c.Sources = s.Sources
		}
		if s.Card != nil {
			for i := range c.Deck {
				if c.Deck[i].ID == s.Card.ID {
					c.Deck[i].Name = s.Card.Name
					c.Deck[i].URL = s.Card.URL
				}
			}
		}
	})
	if err != nil {
		return err
	}
	if s.Sources != nil {
		go e.refreshLists(e.ctx)
	}
	e.invalidateShop()
	e.Wake()
	return nil
}

// cardURL checks the site of a deck card: any https address; empty means
// the Idle Tamer game.
func cardURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return store.GameURL, nil
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || len(raw) > 300 {
		return "", errors.New("bad card url")
	}
	return u.String(), nil
}
