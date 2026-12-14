package engine

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"idle-tamer-lives/internal/store"
)

// The rewards of the other games: the player marks which of the rewards on
// sale in a game's channels belong to the game, then buys one of them a
// number of times in the accounts chosen. As with the Idle Tamer bonus,
// "Check" spends nothing and "Confirm" buys.

// rewardKey folds a reward's title, so the same reward in several channels
// groups together.
func rewardKey(title string) string {
	return strings.ToLower(strings.Join(strings.Fields(title), " "))
}

// MarkReward marks (or unmarks) a reward as the game's.
func (e *Engine) MarkReward(gameID, title string, on bool) error {
	key := rewardKey(title)
	if key == "" || utf8.RuneCountInString(key) > 120 {
		return errors.New("bad request")
	}
	return e.updateGame(gameID, func(g *store.Game) {
		kept := g.Rewards[:0]
		for _, k := range g.Rewards {
			if k != key {
				kept = append(kept, k)
			}
		}
		g.Rewards = kept
		if on {
			g.Rewards = append(g.Rewards, key)
		}
	})
}

// SetNick keeps an account's nick in a game, sent with the rewards that ask
// for a text.
func (e *Engine) SetNick(gameID, account, nick string) error {
	nick = strings.TrimSpace(nick)
	if utf8.RuneCountInString(nick) > 40 || account == "" {
		return errors.New("tooLong")
	}
	return e.updateGame(gameID, func(g *store.Game) {
		if g.Nicks == nil {
			g.Nicks = map[string]string{}
		}
		if nick == "" {
			delete(g.Nicks, account)
		} else {
			g.Nicks[account] = nick
		}
	})
}

// RewardPlan is a purchase of one reward, a number of times per account.
type RewardPlan struct {
	Key      string          `json:"key"`
	Times    int             `json:"times"`
	Accounts []RewardAccount `json:"accounts"`
	Cost     int             `json:"cost"`
	Channels int             `json:"channels"`
}

type RewardAccount struct {
	ID       string     `json:"id"`
	Platform string     `json:"platform"`
	Login    string     `json:"login"`
	Count    int        `json:"count"`
	Cost     int        `json:"cost"`
	NeedNick bool       `json:"needNick,omitempty"` // only the channels that ask for a text have it
	Lines    []PlanLine `json:"lines"`
}

// planReward buys a reward "times" times in one account: a different
// channel each time when it can (rewards often have a limit per person),
// the cheapest first.
func planReward(sa ShopAccount, key string, times int, nick string, skip map[string]bool) RewardAccount {
	ra := RewardAccount{ID: sa.ID, Platform: sa.Platform, Login: sa.Login}
	chans := make([]*ShopChannel, len(sa.Channels))
	for i := range sa.Channels {
		c := sa.Channels[i]
		chans[i] = &c
	}
	used := map[string]int{}
	for ra.Count < times {
		var best *PlanLine
		for _, c := range chans {
			for _, it := range c.Items {
				if it.Key != key || it.Blocked || it.Cost > c.Points || skip[c.Channel+"|"+it.id] {
					continue
				}
				if it.Input && nick == "" {
					ra.NeedNick = true
					continue
				}
				l := &PlanLine{Channel: c.Channel, Cost: it.Cost, item: it, ch: c}
				if best == nil || used[l.Channel] < used[best.Channel] ||
					(used[l.Channel] == used[best.Channel] && l.Cost < best.Cost) {
					best = l
				}
			}
		}
		if best == nil {
			break
		}
		best.ch.Points -= best.Cost
		used[best.Channel]++
		ra.Count++
		ra.Cost += best.Cost
		ra.Lines = append(ra.Lines, *best)
	}
	if ra.Count > 0 {
		ra.NeedNick = false
	}
	return ra
}

func (p *RewardPlan) sum() {
	chans := map[string]bool{}
	for _, a := range p.Accounts {
		p.Cost += a.Cost
		for _, l := range a.Lines {
			if l.Status == "" || l.Status == "ok" {
				chans[a.Platform+":"+l.Channel] = true
			}
		}
	}
	p.Channels = len(chans)
}

func rewardArgs(title string, times int) (string, error) {
	key := rewardKey(title)
	if key == "" || times < 1 || times > 20 {
		return "", errors.New("bad request")
	}
	return key, nil
}

// RewardCheck works out a purchase without spending anything.
func (e *Engine) RewardCheck(ctx context.Context, gameID, title string, times int, accounts []string) (*RewardPlan, error) {
	key, err := rewardArgs(title, times)
	if err != nil {
		return nil, err
	}
	g, ok := e.st.Config().Game(gameID)
	if !ok {
		return nil, errNoGame
	}
	want := map[string]bool{}
	for _, id := range accounts {
		want[id] = true
	}
	p := &RewardPlan{Key: key, Times: times}
	for _, sa := range e.Shop(ctx, gameID, true) {
		if want[sa.ID] {
			p.Accounts = append(p.Accounts, planReward(sa, key, times, g.Nicks[sa.ID], nil))
		}
	}
	p.sum()
	return p, nil
}

// RewardBuy reads the balances again and buys. When a purchase fails
// (limit, cooldown, removed) it tries another channel.
func (e *Engine) RewardBuy(ctx context.Context, gameID, title string, times int, accounts []string) (*RewardPlan, error) {
	key, err := rewardArgs(title, times)
	if err != nil {
		return nil, err
	}
	g, ok := e.st.Config().Game(gameID)
	if !ok {
		return nil, errNoGame
	}
	e.mu.Lock()
	if e.buying {
		e.mu.Unlock()
		return nil, errors.New("busy")
	}
	e.buying = true
	byID := map[string]*acct{}
	for id, x := range e.accts {
		byID[id] = x
	}
	e.mu.Unlock()
	defer func() {
		e.mu.Lock()
		e.buying = false
		e.mu.Unlock()
		e.invalidateShop()
	}()
	want := map[string]bool{}
	for _, id := range accounts {
		want[id] = true
	}
	result := &RewardPlan{Key: key, Times: times}
	for _, sa := range e.Shop(ctx, gameID, true) {
		x := byID[sa.ID]
		if !want[sa.ID] || x == nil {
			continue
		}
		nick := g.Nicks[sa.ID]
		done := RewardAccount{ID: sa.ID, Platform: sa.Platform, Login: sa.Login}
		skip := map[string]bool{}
		spent := map[string]int{}
		for tries := 0; tries < 30 && done.Count < times && ctx.Err() == nil; tries++ {
			cur := sa
			cur.Channels = make([]ShopChannel, len(sa.Channels))
			copy(cur.Channels, sa.Channels)
			for i := range cur.Channels {
				cur.Channels[i].Points -= spent[cur.Channels[i].Channel]
			}
			p := planReward(cur, key, times-done.Count, nick, skip)
			if len(p.Lines) == 0 {
				done.NeedNick = done.Count == 0 && p.NeedNick
				break
			}
			l := p.Lines[0]
			text := ""
			if l.item.Input {
				text = nick
			}
			if err := e.redeem(ctx, x, l, text); err != nil {
				l.Status = err.Error()
				skip[l.Channel+"|"+l.item.id] = true
			} else {
				l.Status = "ok"
				spent[l.Channel] += l.Cost
				done.Count++
				done.Cost += l.Cost
			}
			done.Lines = append(done.Lines, l)
			time.Sleep(time.Second)
		}
		result.Accounts = append(result.Accounts, done)
		if done.Count > 0 {
			e.stats.event(Event{Kind: "reward", Platform: sa.Platform, Account: sa.Login, N: done.Count, Detail: l0title(sa, key)})
		}
	}
	result.sum()
	return result, nil
}

// l0title is the reward's title as a channel shows it, for the activity list.
func l0title(sa ShopAccount, key string) string {
	for _, c := range sa.Channels {
		for _, it := range c.Items {
			if it.Key == key {
				return it.Title
			}
		}
	}
	return key
}
