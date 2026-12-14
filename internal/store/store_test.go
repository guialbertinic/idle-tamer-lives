package store

import "testing"

func TestMigrateAndNormalize(t *testing.T) {
	old := Config{
		Sources: []Source{{Kind: "partners", On: true}, {Kind: "mine", On: true, Text: "twitch.tv/x"}},
		Deck:    []Card{{ID: 1, URL: GameURL, Name: "Main"}, {ID: 2, URL: GameURL}, {ID: 3, URL: "https://www.other.io/play"}, {ID: 4, URL: GameURL}},
	}
	c := normalize(old)
	if len(c.Games) != 2 || c.Games[0].ID != PartnerID || !c.Games[0].Partner || !c.Games[0].On {
		t.Fatalf("games: %+v", c.Games)
	}
	if len(c.Games[0].Slots) != 3 || c.Games[0].Slots[0].Name != "Main" || c.Games[0].Channels != "twitch.tv/x" {
		t.Errorf("idle tamer: %+v", c.Games[0])
	}
	if c.Games[1].Name != "other.io" || c.Games[1].Slots[0].ID != 3 || c.Games[1].On {
		t.Errorf("other: %+v", c.Games[1])
	}
	if c.Deck != nil || c.Sources != nil {
		t.Error("old fields kept")
	}
	// Fresh install: Idle Tamer with one account.
	f := normalize(Default())
	if len(f.Games) != 1 || len(f.Games[0].Slots) != 1 || f.FreeCardID() != 2 {
		t.Errorf("fresh: %+v", f.Games)
	}
	// The partner game cannot be renamed or lose its place; account numbers stay unique.
	f.Games = append([]Game{{ID: "g1", Name: "X", URL: "https://x.io", Slots: []Card{{ID: 1}, {ID: 5}}}}, f.Games...)
	f.Games[1].Name = "Fake"
	f = normalize(f)
	if f.Games[0].ID != PartnerID || f.Games[0].Name != "Idle Tamer" || len(f.Games[1].Slots) != 1 || f.Games[1].Slots[0].ID != 5 {
		t.Errorf("order: %+v", f.Games)
	}
}
