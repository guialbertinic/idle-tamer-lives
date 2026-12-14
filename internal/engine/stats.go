package engine

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"idle-tamer-lives/internal/store"
)

// The points the accounts earn, the chests and the watch time, by day, plus
// the activity list and the channels' pictures. Kept in stats.json, small:
// 90 days, 60 events, 400 pictures.
const (
	keepDays    = 90
	keepEvents  = 60
	keepAvatars = 400
	chestMerge  = time.Hour
)

type dayStats struct {
	Twitch   int            `json:"twitch,omitempty"`
	Kick     int            `json:"kick,omitempty"`
	Chests   int            `json:"chests,omitempty"`
	Minutes  float64        `json:"minutes,omitempty"`
	Channels map[string]int `json:"channels,omitempty"` // "platform:login" -> points earned
	Accts    map[string]int `json:"accts,omitempty"`    // "accountID|login" -> points earned (today only)
}

// Event is one line of the activity list. The window writes the text.
type Event struct {
	At       int64          `json:"at"`
	Kind     string         `json:"kind"` // live | chest | bonus | login | account | update
	Platform string         `json:"platform,omitempty"`
	Channel  string         `json:"channel,omitempty"`
	Account  string         `json:"account,omitempty"`
	N        int            `json:"n,omitempty"`
	Detail   string         `json:"detail,omitempty"`
	Parts    map[string]int `json:"parts,omitempty"`
}

type statsFile struct {
	Days     map[string]*dayStats `json:"days"`
	Total    map[string]int       `json:"total"` // "platform:login" -> points earned, all time
	Avatars  map[string]string    `json:"avatars"`
	Activity []Event              `json:"activity"`
}

type stats struct {
	mu    sync.Mutex
	f     statsFile
	dirty bool
	tried map[string]time.Time // avatar lookups, so a missing one is not asked again soon
}

func (s *stats) load(st *store.Store) {
	s.f = statsFile{}
	if b, err := os.ReadFile(st.Path("stats.json")); err == nil {
		_ = json.Unmarshal(b, &s.f)
	}
	if s.f.Days == nil {
		s.f.Days = map[string]*dayStats{}
	}
	if s.f.Total == nil {
		s.f.Total = map[string]int{}
	}
	if s.f.Avatars == nil {
		s.f.Avatars = map[string]string{}
	}
	s.tried = map[string]time.Time{}
}

func (s *stats) save(st *store.Store) {
	s.mu.Lock()
	if !s.dirty {
		s.mu.Unlock()
		return
	}
	s.trimLocked()
	b, err := json.Marshal(s.f)
	s.dirty = false
	s.mu.Unlock()
	if err == nil {
		_ = st.WriteFile("stats.json", b)
	}
}

// trimLocked drops old days, the per-account detail of past days and the
// extra pictures.
func (s *stats) trimLocked() {
	day := today()
	cut := time.Now().AddDate(0, 0, -keepDays).Format("2006-01-02")
	for k, d := range s.f.Days {
		if k < cut {
			delete(s.f.Days, k)
		} else if k != day {
			d.Accts = nil
		}
	}
	if len(s.f.Avatars) > keepAvatars {
		s.f.Avatars = map[string]string{}
	}
	if len(s.f.Total) > 2000 {
		s.f.Total = map[string]int{}
	}
}

func (s *stats) dayLocked() *dayStats {
	d := s.f.Days[today()]
	if d == nil {
		d = &dayStats{}
		s.f.Days[today()] = d
	}
	if d.Channels == nil {
		d.Channels = map[string]int{}
	}
	if d.Accts == nil {
		d.Accts = map[string]int{}
	}
	return d
}

// gain adds points an account earned in a channel.
func (s *stats) gain(platform, acctID, login string, n int) {
	if n <= 0 || n > 100000 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.dayLocked()
	if platform == "twitch" {
		d.Twitch += n
	} else {
		d.Kick += n
	}
	key := platform + ":" + login
	d.Channels[key] += n
	d.Accts[acctID+"|"+login] += n
	s.f.Total[key] += n
	s.dirty = true
}

func (s *stats) chest(acct, login string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dayLocked().Chests++
	now := time.Now()
	if n := len(s.f.Activity); n > 0 {
		ev := &s.f.Activity[0]
		if ev.Kind == "chest" && now.Sub(time.Unix(ev.At, 0)) < chestMerge {
			ev.N++
			if ev.Parts == nil {
				ev.Parts = map[string]int{}
			}
			ev.Parts[login]++
			ev.At = now.Unix()
			s.dirty = true
			return
		}
	}
	s.addLocked(Event{Kind: "chest", Platform: "twitch", N: 1, Parts: map[string]int{login: 1}})
}

func (s *stats) watched(minutes float64) {
	if minutes <= 0 {
		return
	}
	s.mu.Lock()
	s.dayLocked().Minutes += minutes
	s.dirty = true
	s.mu.Unlock()
}

func (s *stats) event(ev Event) {
	s.mu.Lock()
	s.addLocked(ev)
	s.mu.Unlock()
}

func (s *stats) addLocked(ev Event) {
	if ev.At == 0 {
		ev.At = time.Now().Unix()
	}
	s.f.Activity = append([]Event{ev}, s.f.Activity...)
	if len(s.f.Activity) > keepEvents {
		s.f.Activity = s.f.Activity[:keepEvents]
	}
	s.dirty = true
}

func (s *stats) avatar(key string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.f.Avatars[key]
}

func (s *stats) setAvatars(platform string, m map[string]string) {
	if len(m) == 0 {
		return
	}
	s.mu.Lock()
	for login, u := range m {
		s.f.Avatars[platform+":"+strings.ToLower(login)] = u
	}
	s.dirty = true
	s.mu.Unlock()
}

// ---- what the window gets ----

type DayView struct {
	Day     string `json:"day"`
	Points  int    `json:"points"`
	Chests  int    `json:"chests"`
	Minutes int    `json:"minutes"`
}

type ChannelTotal struct {
	Platform string `json:"platform"`
	Login    string `json:"login"`
	Points   int    `json:"points"`
	Avatar   string `json:"avatar,omitempty"`
}

type StatsView struct {
	Today    DayView        `json:"today"`
	Twitch   int            `json:"twitch"`
	Kick     int            `json:"kick"`
	History  []DayView      `json:"history"` // oldest first, 30 days, today last
	Top      []ChannelTotal `json:"top"`     // all time, the 8 best
	Activity []Event        `json:"activity"`
}

func (s *stats) view() StatsView {
	s.mu.Lock()
	defer s.mu.Unlock()
	var v StatsView
	now := time.Now()
	for i := 29; i >= 0; i-- {
		k := now.AddDate(0, 0, -i).Format("2006-01-02")
		dv := DayView{Day: k}
		if d := s.f.Days[k]; d != nil {
			dv.Points, dv.Chests, dv.Minutes = d.Twitch+d.Kick, d.Chests, int(d.Minutes)
			if i == 0 {
				v.Twitch, v.Kick = d.Twitch, d.Kick
			}
		}
		v.History = append(v.History, dv)
	}
	v.Today = v.History[len(v.History)-1]
	for k, n := range s.f.Total {
		p, login, _ := strings.Cut(k, ":")
		v.Top = append(v.Top, ChannelTotal{Platform: p, Login: login, Points: n, Avatar: s.f.Avatars[k]})
	}
	sort.Slice(v.Top, func(i, j int) bool { return v.Top[i].Points > v.Top[j].Points })
	if len(v.Top) > 8 {
		v.Top = v.Top[:8]
	}
	v.Activity = append([]Event(nil), s.f.Activity...)
	return v
}

// todayIn returns what each account earned today in a channel.
func (s *stats) todayIn(acctID, login string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d := s.f.Days[today()]; d != nil {
		return d.Accts[acctID+"|"+login]
	}
	return 0
}

func (s *stats) channelToday(key string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d := s.f.Days[today()]; d != nil {
		return d.Channels[key]
	}
	return 0
}
