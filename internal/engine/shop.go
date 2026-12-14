package engine

import (
	"context"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"idle-tamer-lives/internal/store"
	"idle-tamer-lives/internal/twitch"
)

// The game's rewards are named like "Idle Tamer: +15% de XP (5 h)".
var reBonus = regexp.MustCompile(`(?i)^\s*idle\s*tamer\s*:\s*\+\s*\d+\s*%\s*(.+?)\s*\(\s*(\d+)\s*h\s*\)`)

// BonusKind returns "xp", "birth" or "variant" and the hours of a reward title.
func BonusKind(title string) (string, int, bool) {
	m := reBonus.FindStringSubmatch(title)
	if m == nil {
		return "", 0, false
	}
	what := strings.ToLower(m[1])
	hours, _ := strconv.Atoi(m[2])
	switch {
	case strings.Contains(what, "variant"):
		return "variant", hours, hours > 0
	case strings.Contains(what, "nasc") || strings.Contains(what, "birth") || strings.Contains(what, "nacim"):
		return "birth", hours, hours > 0
	case strings.Contains(what, "xp"):
		return "xp", hours, hours > 0
	}
	return "", 0, false
}

// ShopItem is one reward on sale in a channel: an Idle Tamer bonus (with
// its kind and hours) or, in other games, any reward.
type ShopItem struct {
	Kind    string `json:"kind,omitempty"`
	Hours   int    `json:"hours,omitempty"`
	Cost    int    `json:"cost"`
	Title   string `json:"title"`
	Key     string `json:"key"`               // the title folded, to group the channels' rewards
	Input   bool   `json:"input,omitempty"`   // asks for a text (a nick)
	Blocked bool   `json:"blocked,omitempty"` // cannot be bought from here (Kick with a text)
	id      string
	tw      twitch.Reward
}

// ShopChannel is one channel's balance and bonuses for one account.
type ShopChannel struct {
	Channel string     `json:"channel"`
	Points  int        `json:"points"`
	Items   []ShopItem `json:"items"`
	twID    string
}

type ShopAccount struct {
	ID       string        `json:"id"`
	Platform string        `json:"platform"`
	Login    string        `json:"login"`
	Channels []ShopChannel `json:"channels"`
	Error    string        `json:"error,omitempty"`
}

type shopCache struct {
	mu   sync.Mutex
	at   map[string]time.Time
	data map[string][]ShopAccount
}

func (e *Engine) invalidateShop() {
	e.shop.mu.Lock()
	e.shop.at = nil
	e.shop.mu.Unlock()
}

// Shop reads, for every account, the points and the rewards of each channel
// of a game (in Idle Tamer, only its bonuses). It is read only when the
// Bonus page asks, and kept for a minute.
func (e *Engine) Shop(ctx context.Context, gameID string, fresh bool) []ShopAccount {
	e.shop.mu.Lock()
	defer e.shop.mu.Unlock()
	if e.shop.at == nil {
		e.shop.at, e.shop.data = map[string]time.Time{}, map[string][]ShopAccount{}
	}
	if !fresh && time.Since(e.shop.at[gameID]) < time.Minute && e.shop.data[gameID] != nil {
		return e.shop.data[gameID]
	}
	cfg := e.st.Config()
	gi := -1
	for i, g := range cfg.Games {
		if g.ID == gameID {
			gi = i
		}
	}
	if gi < 0 {
		return []ShopAccount{}
	}
	partner := cfg.Games[gi].Partner
	e.mu.Lock()
	var cands []candidate
	for _, c := range e.candidatesLocked(cfg, false) {
		if c.game == gi {
			cands = append(cands, c)
		}
	}
	var accts []*acct
	for _, id := range e.order {
		if x := e.accts[id]; x != nil && x.status == "ok" {
			accts = append(accts, x)
		}
	}
	e.mu.Unlock()

	out := make([]ShopAccount, len(accts))
	var wg sync.WaitGroup
	for i, x := range accts {
		wg.Add(1)
		go func(i int, x *acct) {
			defer wg.Done()
			sa := ShopAccount{ID: x.ID, Platform: x.Platform, Login: x.Login}
			n := 0
			for _, c := range cands {
				if c.Platform != x.Platform || n >= 30 || ctx.Err() != nil {
					continue
				}
				n++
				sc, err := e.readShop(ctx, x, c.Login, partner)
				if err != nil {
					if isAuth(err) {
						sa.Error = "login"
						break
					}
					continue
				}
				if sc.Points > 0 || len(sc.Items) > 0 {
					sa.Channels = append(sa.Channels, *sc)
				}
			}
			out[i] = sa
		}(i, x)
	}
	wg.Wait()
	e.shop.data[gameID], e.shop.at[gameID] = out, time.Now()
	return out
}

func isAuth(err error) bool {
	return err != nil && (errors.Is(err, twitch.ErrAuth) || strings.Contains(err.Error(), "login expired"))
}

// readShop reads one channel's balance and rewards for an account. In the
// partner game only its bonuses count; elsewhere every reward on sale.
func (e *Engine) readShop(ctx context.Context, x *acct, channel string, partner bool) (*ShopChannel, error) {
	c, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	sc := &ShopChannel{Channel: channel}
	if x.tw != nil {
		p, err := x.tw.Points(c, channel)
		if err != nil {
			return nil, err
		}
		sc.Points, sc.twID = p.Balance, p.ChannelID
		for _, r := range p.Rewards {
			if !r.Enabled || r.Paused || !r.InStock {
				continue
			}
			it := ShopItem{Cost: r.Cost, Title: r.Title, Key: rewardKey(r.Title), Input: r.InputRequired, id: r.ID, tw: r}
			if partner {
				kind, hours, ok := BonusKind(r.Title)
				if !ok || r.InputRequired {
					continue
				}
				it.Kind, it.Hours = kind, hours
			}
			sc.Items = append(sc.Items, it)
		}
	} else {
		rewards, err := x.kc.Rewards(c, channel)
		if err != nil {
			return nil, err
		}
		for _, r := range rewards {
			if (r.Enabled != nil && !*r.Enabled) || r.Paused {
				continue
			}
			// How Kick takes the text of a reward is not known: those are
			// listed but not bought from here.
			it := ShopItem{Cost: r.Cost, Title: r.Title, Key: rewardKey(r.Title), Input: r.InputRequired, Blocked: r.InputRequired, id: r.ID}
			if partner {
				kind, hours, ok := BonusKind(r.Title)
				if !ok || r.InputRequired {
					continue
				}
				it.Kind, it.Hours = kind, hours
			}
			sc.Items = append(sc.Items, it)
		}
		e.mu.Lock()
		watched := x.watches[channel] != nil
		e.mu.Unlock()
		if len(sc.Items) > 0 || watched {
			pts, err := x.kc.Points(c, channel)
			if err != nil {
				return nil, err
			}
			sc.Points = pts
		}
	}
	sort.SliceStable(sc.Items, func(i, j int) bool {
		if sc.Items[i].Hours != sc.Items[j].Hours {
			return sc.Items[i].Hours < sc.Items[j].Hours
		}
		return sc.Items[i].Cost < sc.Items[j].Cost
	})
	return sc, nil
}

// PlanLine is one purchase of a plan.
type PlanLine struct {
	Channel string `json:"channel"`
	Hours   int    `json:"hours"`
	Cost    int    `json:"cost"`
	Status  string `json:"status,omitempty"` // "ok" or an error, after buying
	item    ShopItem
	ch      *ShopChannel
}

type PlanAccount struct {
	ID       string     `json:"id"`
	Platform string     `json:"platform"`
	Login    string     `json:"login"`
	Hours    int        `json:"hours"`
	Cost     int        `json:"cost"`
	Channels int        `json:"channels"`
	Lines    []PlanLine `json:"lines"`
}

type Plan struct {
	Kind     string        `json:"kind"`
	Hours    int           `json:"hours"`
	Accounts []PlanAccount `json:"accounts"`
	Cost     int           `json:"cost"`
	Channels int           `json:"channels"`
}

// plan buys "hours" of a bonus per account: the biggest packs that fit,
// the cheapest per hour first, from the channels with points.
func plan(sa ShopAccount, kind string, hours int, skip map[string]bool) PlanAccount {
	pa := PlanAccount{ID: sa.ID, Platform: sa.Platform, Login: sa.Login}
	chans := make([]*ShopChannel, len(sa.Channels))
	for i := range sa.Channels {
		c := sa.Channels[i]
		chans[i] = &c
	}
	left := hours
	used := map[string]bool{}
	for left > 0 {
		var best *PlanLine
		for _, c := range chans {
			for _, it := range c.Items {
				if it.Kind != kind || it.Hours > left || it.Cost > c.Points || skip[c.Channel+"|"+it.id] {
					continue
				}
				l := &PlanLine{Channel: c.Channel, Hours: it.Hours, Cost: it.Cost, item: it, ch: c}
				if best == nil || better(l, best) {
					best = l
				}
			}
		}
		if best == nil {
			break
		}
		best.ch.Points -= best.Cost
		left -= best.Hours
		pa.Hours += best.Hours
		pa.Cost += best.Cost
		used[best.Channel] = true
		pa.Lines = append(pa.Lines, *best)
	}
	pa.Channels = len(used)
	return pa
}

func better(a, b *PlanLine) bool {
	if a.Hours != b.Hours {
		return a.Hours > b.Hours
	}
	if a.Cost*b.Hours != b.Cost*a.Hours {
		return a.Cost*b.Hours < b.Cost*a.Hours
	}
	return a.ch.Points > b.ch.Points
}

func summarize(p *Plan) {
	chans := map[string]bool{}
	for _, a := range p.Accounts {
		p.Cost += a.Cost
		for _, l := range a.Lines {
			chans[a.Platform+":"+l.Channel] = true
		}
	}
	p.Channels = len(chans)
}

// Check works out a purchase without spending anything.
func (e *Engine) Check(ctx context.Context, kind string, hours int, accounts []string) (*Plan, error) {
	if hours < 1 || hours > 200 || (kind != "xp" && kind != "birth" && kind != "variant") {
		return nil, errors.New("bad request")
	}
	want := map[string]bool{}
	for _, id := range accounts {
		want[id] = true
	}
	p := &Plan{Kind: kind, Hours: hours}
	for _, sa := range e.Shop(ctx, store.PartnerID, true) {
		if want[sa.ID] {
			p.Accounts = append(p.Accounts, plan(sa, kind, hours, nil))
		}
	}
	summarize(p)
	return p, nil
}

// Buy reads the balances again and buys. When a pack fails (limit,
// cooldown, removed) it covers the same hours with other packs.
func (e *Engine) Buy(ctx context.Context, kind string, hours int, accounts []string) (*Plan, error) {
	e.mu.Lock()
	if e.buying {
		e.mu.Unlock()
		return nil, errors.New("busy")
	}
	e.buying = true
	e.mu.Unlock()
	defer func() {
		e.mu.Lock()
		e.buying = false
		e.mu.Unlock()
		e.invalidateShop()
	}()
	if hours < 1 || hours > 200 || (kind != "xp" && kind != "birth" && kind != "variant") {
		return nil, errors.New("bad request")
	}
	want := map[string]bool{}
	for _, id := range accounts {
		want[id] = true
	}
	e.mu.Lock()
	byID := map[string]*acct{}
	for id, x := range e.accts {
		byID[id] = x
	}
	e.mu.Unlock()

	result := &Plan{Kind: kind, Hours: hours}
	for _, sa := range e.Shop(ctx, store.PartnerID, true) {
		x := byID[sa.ID]
		if !want[sa.ID] || x == nil {
			continue
		}
		done := PlanAccount{ID: sa.ID, Platform: sa.Platform, Login: sa.Login}
		skip := map[string]bool{}
		bought := map[string]int{} // points spent per channel
		for tries := 0; tries < 30 && done.Hours < hours; tries++ {
			cur := sa
			cur.Channels = make([]ShopChannel, len(sa.Channels))
			copy(cur.Channels, sa.Channels)
			for i := range cur.Channels {
				cur.Channels[i].Points -= bought[cur.Channels[i].Channel]
			}
			p := plan(cur, kind, hours-done.Hours, skip)
			if len(p.Lines) == 0 {
				break
			}
			l := p.Lines[0]
			err := e.redeem(ctx, x, l, "")
			if err != nil {
				l.Status = err.Error()
				skip[l.Channel+"|"+l.item.id] = true
			} else {
				l.Status = "ok"
				bought[l.Channel] += l.Cost
				done.Hours += l.Hours
				done.Cost += l.Cost
			}
			done.Lines = append(done.Lines, l)
			time.Sleep(time.Second)
		}
		chans := map[string]bool{}
		for _, l := range done.Lines {
			if l.Status == "ok" {
				chans[l.Channel] = true
			}
		}
		done.Channels = len(chans)
		result.Accounts = append(result.Accounts, done)
		if done.Hours > 0 {
			e.stats.event(Event{Kind: "bonus", Platform: sa.Platform, Account: sa.Login, N: done.Hours, Detail: kind})
		}
	}
	summarize(result)
	return result, nil
}

func (e *Engine) redeem(ctx context.Context, x *acct, l PlanLine, text string) error {
	c, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if x.tw != nil {
		return x.tw.Redeem(c, l.ch.twID, l.item.tw, text)
	}
	return x.kc.Redeem(c, l.Channel, l.item.id)
}
