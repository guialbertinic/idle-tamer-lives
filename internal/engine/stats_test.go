package engine

import "testing"

func TestStats(t *testing.T) {
	var s stats
	s.f = statsFile{Days: map[string]*dayStats{}, Total: map[string]int{}, Avatars: map[string]string{}}
	s.gain("twitch", "a1", "chan", 120)
	s.gain("kick", "a2", "other", 30)
	s.gain("twitch", "a1", "chan", -5)     // a spend is not a gain
	s.gain("twitch", "a1", "chan", 500000) // nor a jump that large
	s.chest("acct", "chan")
	s.chest("acct", "chan")
	s.chest("acct", "x")
	v := s.view()
	if v.Twitch != 120 || v.Kick != 30 || v.Today.Points != 150 || v.Today.Chests != 3 {
		t.Fatalf("today: %+v twitch=%d kick=%d", v.Today, v.Twitch, v.Kick)
	}
	if len(v.Activity) != 1 || v.Activity[0].N != 3 || v.Activity[0].Parts["chan"] != 2 {
		t.Fatalf("chests should merge into one event: %+v", v.Activity)
	}
	if s.todayIn("a1", "chan") != 120 || len(v.Top) != 2 || v.Top[0].Login != "chan" {
		t.Fatalf("per channel: %d %+v", s.todayIn("a1", "chan"), v.Top)
	}
	for i := 0; i < keepEvents+10; i++ {
		s.event(Event{Kind: "live", Channel: "c"})
	}
	if n := len(s.view().Activity); n != keepEvents {
		t.Fatalf("activity kept %d", n)
	}
}
