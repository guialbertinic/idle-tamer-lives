package sources

import "testing"

func TestParseMine(t *testing.T) {
	got := ParseMine("https://www.twitch.tv/SomeOne/\nkick.com/other_one?x=1\n# note\nkick:third\nboth\n\nbad name!")
	want := []string{"twitch:someone", "kick:other_one", "kick:third", "twitch:both", "kick:both"}
	if len(got) != len(want) {
		t.Fatalf("got %d channels, want %d: %v", len(got), len(want), got)
	}
	for i, w := range want {
		if got[i].Key() != w {
			t.Errorf("channel %d: got %s, want %s", i, got[i].Key(), w)
		}
	}
}
