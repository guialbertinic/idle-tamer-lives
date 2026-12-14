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
