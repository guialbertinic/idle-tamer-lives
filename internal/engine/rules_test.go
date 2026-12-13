package engine

import "testing"

func TestBonusKind(t *testing.T) {
	cases := []struct {
		title string
		kind  string
		hours int
	}{
		{"Idle Tamer: +15% de XP (1 h)", "xp", 1},
		{"Idle Tamer: +15% de nascimento (2 h)", "birth", 2},
		{"idle tamer: +15% de Variante X (1h)", "variant", 1},
		{"Idle Tamer: +15% birth (3 h)", "birth", 3},
		{"Hydrate!", "", 0},
		{"Idle Tamer: +15% de XP", "", 0},
	}
	for _, c := range cases {
		kind, hours, ok := BonusKind(c.title)
		if kind != c.kind || hours != c.hours || ok != (c.kind != "") {
			t.Errorf("%q: got %q %d %v", c.title, kind, hours, ok)
		}
	}
}

func TestCardURL(t *testing.T) {
	ok := map[string]string{
		"":                    "https://play.idletamer.com",
		"example.com":         "https://example.com",
		" https://a.b/c?d=1 ": "https://a.b/c?d=1",
	}
	for in, want := range ok {
		if got, err := cardURL(in); err != nil || got != want {
			t.Errorf("%q: got %q %v, want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"http://example.com", "javascript:alert(1)", "file:///c:/x", "https://"} {
		if got, err := cardURL(in); err == nil {
			t.Errorf("%q: accepted as %q", in, got)
		}
	}
}
