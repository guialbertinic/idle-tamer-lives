package engine

import (
	"time"

	"idle-tamer-lives/internal/netmeter"
	"idle-tamer-lives/internal/store"
)

type LiveView struct {
	Channel string  `json:"channel"`
	Stream  string  `json:"stream"`
	Quality string  `json:"quality"`
	MB      float64 `json:"mb"`
	Minutes int     `json:"minutes"`
	Points  *int    `json:"points"`
	Today   int     `json:"today"`
	Avatar  string  `json:"avatar,omitempty"`
	OK      bool    `json:"ok"`
}

type AccountView struct {
	ID       string     `json:"id"`
	Platform string     `json:"platform"`
	Login    string     `json:"login"`
	Status   string     `json:"status"`
	Lives    []LiveView `json:"lives"`
}

type ChannelView struct {
	Platform string `json:"platform"`
	Login    string `json:"login"`
	URL      string `json:"url"`
	Live     *bool  `json:"live"`
	Source   string `json:"source"`
	Avatar   string `json:"avatar,omitempty"`
	Today    int    `json:"today"`
	// Accts is each account of the same site in this channel.
	Accts []ChanAcct `json:"accts"`
}

type ChanAcct struct {
	Login    string `json:"login"`
	Points   *int   `json:"points"`
	Today    int    `json:"today"`
	Watching bool   `json:"watching"`
}

type SourceView struct {
	store.Source
	Count int    `json:"count"`
	Error string `json:"error,omitempty"`
}

type CardView struct {
	store.Card
	Open  bool   `json:"open"`
	Title string `json:"title"`
	MB    int    `json:"mb"`
}

type State struct {
	Version      string        `json:"version"`
	Status       string        `json:"status"` // "ok" | "login" | "idle"
	Accounts     []AccountView `json:"accounts"`
	Channels     []ChannelView `json:"channels"`
	Sources      []SourceView  `json:"sources"`
	Deck         []CardView    `json:"deck"`
	Lang         string        `json:"lang"`
	LivesPerAcct int           `json:"livesPerAccount"`
	Autostart    bool          `json:"autostart"`
	MBSession    float64       `json:"mbSession"`
	MBToday      float64       `json:"mbToday"`
	MBPerHour    float64       `json:"mbPerHour"`
	TwitchCode   string        `json:"twitchCode,omitempty"`
	TwitchURI    string        `json:"twitchUri,omitempty"`
	TwitchError  bool          `json:"twitchError,omitempty"`
	KickWaiting  bool          `json:"kickWaiting,omitempty"`
	Update       UpdateView    `json:"update"`
	Stats        StatsView     `json:"stats"`
	Usage        UsageView     `json:"usage"`
}

var Version = "dev"

// Status is what the tray icon shows: "login" (an account needs to sign
// in), "idle" (nobody live) or "ok".
func (e *Engine) Status() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.statusLocked()
}

func (e *Engine) statusLocked() string {
	if len(e.accts) == 0 {
		return "login"
	}
	watching := 0
	for _, x := range e.accts {
		if x.status == "login" {
			return "login"
		}
		watching += len(x.watches)
	}
	if watching == 0 {
		return "idle"
	}
	return "ok"
}

// Snapshot is everything the window shows.
func (e *Engine) Snapshot() State {
	cfg := e.st.Config()
	e.data.mu.Lock()
	today, perHour := e.data.todayMB(), e.data.perHour()
	e.data.mu.Unlock()

	e.mu.Lock()
	defer e.mu.Unlock()
	s := State{
		Version:      Version,
		Status:       e.statusLocked(),
		Lang:         cfg.Lang,
		LivesPerAcct: cfg.LivesPerAcct,
		Autostart:    cfg.Autostart,
		MBSession:    float64(netmeter.Total()) / 1e6,
		MBToday:      today,
		MBPerHour:    perHour,
		KickWaiting:  e.kickState == "waiting",
	}
	if l := e.twLogin; l != nil {
		s.TwitchCode, s.TwitchURI, s.TwitchError = l.code, l.uri, l.errText != ""
	}
	for _, id := range e.order {
		x := e.accts[id]
		if x == nil {
			continue
		}
		av := AccountView{ID: x.ID, Platform: x.Platform, Login: x.Login, Status: x.status, Lives: []LiveView{}}
		for _, ch := range sortedKeys(x.watches) {
			w := x.watches[ch]
			lv := LiveView{
				Channel: ch, Stream: w.id, Quality: w.stream.Quality(),
				MB: float64(w.stream.Counter.Bytes()) / 1e6, Minutes: int(time.Since(w.since).Minutes()),
				OK: w.stream.Healthy(), Today: e.stats.todayIn(x.ID, ch),
				Avatar: e.stats.avatar(x.Platform + ":" + ch),
			}
			if p, ok := x.points[ch]; ok {
				lv.Points = &p
			}
			av.Lives = append(av.Lives, lv)
		}
		s.Accounts = append(s.Accounts, av)
	}
	for _, c := range e.candidatesLocked(cfg) {
		cv := ChannelView{Platform: c.Platform, Login: c.Login, URL: c.URL, Source: cfg.Sources[c.source].Kind,
			Avatar: e.stats.avatar(c.Key()), Today: e.stats.channelToday(c.Key()), Accts: []ChanAcct{}}
		if c.known {
			live := c.live
			cv.Live = &live
		}
		for _, id := range e.order {
			x := e.accts[id]
			if x == nil || x.Platform != c.Platform {
				continue
			}
			ca := ChanAcct{Login: x.Login, Today: e.stats.todayIn(x.ID, c.Login), Watching: x.watches[c.Login] != nil}
			if p, ok := x.points[c.Login]; ok {
				ca.Points = &p
			}
			cv.Accts = append(cv.Accts, ca)
		}
		s.Channels = append(s.Channels, cv)
	}
	for _, src := range cfg.Sources {
		sv := SourceView{Source: src}
		if src.Kind == "mine" {
			sv.Count = len(parseMineCount(src.Text))
		} else {
			sv.Count = len(e.lists[sourceID(src)])
			sv.Error = e.listErr[sourceID(src)]
		}
		s.Sources = append(s.Sources, sv)
	}
	for _, c := range cfg.Deck {
		s.Deck = append(s.Deck, CardView{Card: c, Open: e.cards[c.ID].Alive(),
			Title: cardTitle(c.ID, c.Name, c.URL), MB: e.use.view.CardMB[c.ID]})
	}
	s.Update = e.updateViewLocked()
	s.Stats = e.stats.view()
	s.Usage = e.use.view
	return s
}
