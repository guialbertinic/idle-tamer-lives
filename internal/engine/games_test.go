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
	// Two games on: one live each.
	cands := []candidate{c(0, "a1", true), c(0, "a2", true), c(1, "b1", true)}
	if got := names(pickLives(cands, "twitch", 2, never)); got != "a1 b1 " {
		t.Errorf("shared: %q", got)
	}
	// The second game has nobody live: the first takes both.
	cands = []candidate{c(0, "a1", true), c(0, "a2", true), c(1, "b1", false)}
	if got := names(pickLives(cands, "twitch", 2, never)); got != "a1 a2 " {
		t.Errorf("alone: %q", got)
	}
	// A resting channel is skipped; other platforms are not picked.
	cands = []candidate{c(0, "a1", true), c(0, "a2", true), {Channel: sources.Channel{Platform: "kick", Login: "k"}, live: true, known: true}}
	if got := names(pickLives(cands, "twitch", 2, func(l string) bool { return l == "a1" })); got != "a2 " {
		t.Errorf("resting: %q", got)
	}
}
