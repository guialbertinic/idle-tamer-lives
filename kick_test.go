package main

import "testing"

func TestKickPage(t *testing.T) {
	for _, u := range []string{"https://kick.com/", "https://www.kick.com/some/channel?x=1"} {
		if !kickPage(u) {
			t.Errorf("%s should be a Kick page", u)
		}
	}
	for _, u := range []string{"http://kick.com/", "https://kick.com.evil.io/", "https://evilkick.com/", "", "about:blank"} {
		if kickPage(u) {
			t.Errorf("%s should not be a Kick page", u)
		}
	}
}

func TestKickTokenShape(t *testing.T) {
	for _, s := range []string{"123456|abcdefghijklmnopqrstuvwxyz", "abc_defghijklmnopqrstuvwxyz_1abc_a1b"} {
		if !kickTokenRe.MatchString(s) {
			t.Errorf("%q should be accepted", s)
		}
	}
	for _, s := range []string{"", "short", "has space in it 1234567890", "quote\"1234567890123456"} {
		if kickTokenRe.MatchString(s) {
			t.Errorf("%q should be refused", s)
		}
	}
	if got := tokenShape("ab_12|Z"); got != "aa_99|a" {
		t.Errorf("tokenShape: %q", got)
	}
}
