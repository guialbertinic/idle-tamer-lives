package engine

import (
	"idle-tamer-lives/internal/store"
)

// Settings is what the window can change. Nil fields stay as they are.
type Settings struct {
	Lang         *string `json:"lang"`
	LivesPerAcct *int    `json:"livesPerAccount"`
	Autostart    *bool   `json:"autostart"`
}

// SetAutostart is set by main (it needs the window toolkit).
var SetAutostart func(on bool) error

func (e *Engine) Apply(s Settings) error {
	if s.Autostart != nil && SetAutostart != nil {
		if err := SetAutostart(*s.Autostart); err != nil {
			return err
		}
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
	})
	if err != nil {
		return err
	}
	e.invalidateShop()
	e.Wake()
	return nil
}
