package engine

import (
	"testing"

	"idle-tamer-lives/internal/sources"
)

func TestPickLives(t *testing.T) {
	c := func(game int, login string, live bool) candidate {
		return candidate{Channel: sources.Channel{Platform: "twitch", Login: login}, live: live, known: true, game: game}
	}
	never := func(string) bool { return false }
	names := func(p []candidate) (s string) {
		for _, c := range p {
			s += c.Login + " "
		}
		return
	}
	// The first live ones, in the list's order.
	cands := []candidate{c(0, "a1", false), c(0, "a2", true), c(0, "a3", true), c(0, "a4", true)}
	if got := names(pickLives(cands, "twitch", 2, never)); got != "a2 a3 " {
		t.Errorf("first live: %q", got)
	}
	// A resting channel is skipped; other platforms are not picked.
	cands = []candidate{c(0, "a1", true), c(0, "a2", true), {Channel: sources.Channel{Platform: "kick", Login: "k"}, live: true, known: true}}
	if got := names(pickLives(cands, "twitch", 2, func(l string) bool { return l == "a1" })); got != "a2 " {
		t.Errorf("resting: %q", got)
	}
}

func TestPlanReward(t *testing.T) {
	item := func(id string, cost int, input bool) ShopItem {
		return ShopItem{Key: "skin", Title: "Skin", Cost: cost, Input: input, id: id}
	}
	sa := ShopAccount{ID: "a", Channels: []ShopChannel{
		{Channel: "c1", Points: 1000, Items: []ShopItem{item("1", 300, false)}},
		{Channel: "c2", Points: 1000, Items: []ShopItem{item("2", 200, false)}},
		{Channel: "c3", Points: 100, Items: []ShopItem{item("3", 50, false), {Key: "other", Cost: 1, id: "x"}}},
	}}
	// A different channel each time, the cheapest first.
	p := planReward(sa, "skin", 3, "", nil)
	if p.Count != 3 || p.Cost != 550 || p.Lines[0].Channel != "c3" || p.Lines[1].Channel != "c2" || p.Lines[2].Channel != "c1" {
		t.Errorf("spread: %+v", p)
	}
	// Then the same channels again, while the points last.
	p = planReward(sa, "skin", 6, "", nil)
	if p.Count != 6 || p.Cost != 550+50+200+300 {
		t.Errorf("again: count %d cost %d", p.Count, p.Cost)
	}
	// A reward that asks for a text needs the nick.
	in := ShopAccount{ID: "a", Channels: []ShopChannel{{Channel: "c1", Points: 1000, Items: []ShopItem{item("1", 100, true)}}}}
	if p := planReward(in, "skin", 1, "", nil); p.Count != 0 || !p.NeedNick {
		t.Errorf("no nick: %+v", p)
	}
	if p := planReward(in, "skin", 1, "Ash", nil); p.Count != 1 || p.NeedNick {
		t.Errorf("nick: %+v", p)
	}
}
