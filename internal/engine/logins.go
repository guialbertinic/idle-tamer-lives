package engine

import (
	"context"
	"errors"
	"strconv"
	"time"

	"idle-tamer-lives/internal/kick"
	"idle-tamer-lives/internal/store"
	"idle-tamer-lives/internal/twitch"
)

type twitchLogin struct {
	code    string
	uri     string
	expires time.Time
	errText string
	cancel  context.CancelFunc
}

// StartTwitchLogin asks Twitch for a code and opens twitch.tv/activate.
func (e *Engine) StartTwitchLogin(ctx context.Context) error {
	e.mu.Lock()
	if l := e.twLogin; l != nil && l.code != "" && time.Now().Before(l.expires) {
		e.mu.Unlock()
		e.openActivate(l.code)
		return nil
	}
	e.mu.Unlock()
	dc, err := twitch.StartDevice(ctx)
	if err != nil {
		return err
	}
	wctx, cancel := context.WithTimeout(context.Background(), time.Duration(dc.ExpiresIn)*time.Second)
	l := &twitchLogin{code: dc.UserCode, uri: dc.VerificationURI, expires: time.Now().Add(time.Duration(dc.ExpiresIn) * time.Second), cancel: cancel}
	e.mu.Lock()
	if old := e.twLogin; old != nil && old.cancel != nil {
		old.cancel()
	}
	e.twLogin = l
	e.mu.Unlock()
	e.openActivate(dc.UserCode)
	go func() {
		defer cancel()
		secret, err := twitch.WaitDevice(wctx, dc)
		if err == nil {
			err = e.addTwitch(wctx, secret)
		}
		e.mu.Lock()
		if e.twLogin == l {
			if err != nil && !errors.Is(err, context.Canceled) {
				l.code, l.errText = "", "twitch"
			} else {
				e.twLogin = nil
			}
		}
		e.mu.Unlock()
		e.changed()
	}()
	return nil
}

func (e *Engine) openActivate(code string) {
	if e.OpenURL != nil {
		e.OpenURL("https://www.twitch.tv/activate?device-code=" + code)
	}
}

func (e *Engine) CancelTwitchLogin() {
	e.mu.Lock()
	if l := e.twLogin; l != nil && l.cancel != nil {
		l.cancel()
	}
	e.twLogin = nil
	e.mu.Unlock()
}

func (e *Engine) addTwitch(ctx context.Context, s twitch.Secret) error {
	login, userID, err := twitch.Validate(ctx, s.Access)
	if err != nil {
		return err
	}
	return e.saveAccount(store.Account{Platform: "twitch", Login: login, UserID: userID}, s.Encode())
}

// saveAccount adds an account, or renews the token of one already added.
func (e *Engine) saveAccount(a store.Account, secret string) error {
	cfg := e.st.Config()
	a.ID = ""
	for _, old := range cfg.Accounts {
		if old.Platform == a.Platform && old.UserID == a.UserID {
			a.ID = old.ID
		}
	}
	if a.ID == "" {
		a.ID = a.Platform + "-" + newID()
	}
	if err := e.st.SetSecret(a.ID, secret); err != nil {
		return err
	}
	err := e.st.Update(func(c *store.Config) {
		for i, old := range c.Accounts {
			if old.ID == a.ID {
				c.Accounts[i] = a
				return
			}
		}
		c.Accounts = append(c.Accounts, a)
	})
	if err != nil {
		return err
	}
	e.addAcct(a)
	e.invalidateShop()
	e.stats.event(Event{Kind: "account", Platform: a.Platform, Account: a.Login})
	return nil
}

// StartKickLogin opens Kick's own login page in a window of its own; the
// window sends the session back through AddKickToken.
func (e *Engine) StartKickLogin() error {
	e.mu.Lock()
	if e.kickChild.Alive() {
		c := e.kickChild
		e.mu.Unlock()
		c.Focus()
		return nil
	}
	e.kickState = "waiting"
	e.mu.Unlock()
	var c *Child
	c, err := spawn("Kick - Idle Tamer Lives", func() {
		e.mu.Lock()
		if e.kickChild == c && e.kickState == "waiting" {
			e.kickState = ""
		}
		e.mu.Unlock()
		e.changed()
	}, "--kick-login")
	if err != nil {
		e.mu.Lock()
		e.kickState = ""
		e.mu.Unlock()
		return err
	}
	e.mu.Lock()
	e.kickChild = c
	e.mu.Unlock()
	return nil
}

// AddKickToken checks a Kick session and adds its account.
func (e *Engine) AddKickToken(ctx context.Context, token string) error {
	kc := kick.New(token)
	id, name, err := kc.User(ctx)
	if err != nil {
		return err
	}
	if err := e.saveAccount(store.Account{Platform: "kick", Login: name, UserID: strconv.FormatInt(id, 10)}, kick.CleanToken(token)); err != nil {
		return err
	}
	e.mu.Lock()
	e.kickState = ""
	e.mu.Unlock()
	return nil
}

// RemoveAccount signs an account out and forgets its token.
func (e *Engine) RemoveAccount(id string) error {
	e.mu.Lock()
	if x := e.accts[id]; x != nil {
		e.stopAcctLocked(x)
		delete(e.accts, id)
	}
	for i, v := range e.order {
		if v == id {
			e.order = append(e.order[:i], e.order[i+1:]...)
			break
		}
	}
	e.mu.Unlock()
	_ = e.st.SetSecret(id, "")
	err := e.st.Update(func(c *store.Config) {
		for i, a := range c.Accounts {
			if a.ID == id {
				c.Accounts = append(c.Accounts[:i], c.Accounts[i+1:]...)
				return
			}
		}
	})
	e.invalidateShop()
	e.changed()
	return err
}
