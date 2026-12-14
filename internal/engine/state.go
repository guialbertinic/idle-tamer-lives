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
	Game     string `json:"game"`
	Official bool   `json:"official,omitempty"` // from the partner game's own list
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

type CardView struct {
	store.Card
	Game  string `json:"game"`
	Open  bool   `json:"open"`
	Title string `json:"title"`
	MB    int    `json:"mb"`
}

// GameView is a game with how its streamers are doing.
type GameView struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	URL      string            `json:"url"`
	Partner  bool              `json:"partner"`
	Running  bool              `json:"running"` // some of its accounts are open
	Channels string            `json:"channels"`
	Count    int               `json:"count"`    // streamers
	Live     int               `json:"live"`     // streamers live now
	Watching int               `json:"watching"` // streamers being watched
	Today    int               `json:"today"`    // points earned today in its streamers
	Slots    []int             `json:"slots"`    // its accounts, in order
	Open     int               `json:"open"`     // accounts open
	MB       int               `json:"mb"`       // memory of its open accounts
	Error    bool              `json:"error,omitempty"`
	Rewards  []string          `json:"rewards"` // marked as the game's
	Nicks    map[string]string `json:"nicks"`   // per Twitch or Kick account
}

type State struct {
	Version      string        `json:"version"`
	Status       string        `json:"status"` // "ok" | "login" | "idle"
	Accounts     []AccountView `json:"accounts"`
	Channels     []ChannelView `json:"channels"`
	Games        []GameView    `json:"games"`
	LiveGame     string        `json:"liveGame"` // the game whose streamers the lives play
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
	games := make([]GameView, len(cfg.Games))
	for i, g := range cfg.Games {
		games[i] = GameView{ID: g.ID, Name: g.Name, URL: g.URL, Partner: g.Partner, Channels: g.Channels, Rewards: append([]string{}, g.Rewards...), Nicks: g.Nicks,
			Slots: []int{}, Error: e.listErr[g.ID] != ""}
	}
	s.Channels = []ChannelView{}
	for _, c := range e.candidatesLocked(cfg, false) {
		cv := ChannelView{Platform: c.Platform, Login: c.Login, URL: c.URL, Game: cfg.Games[c.game].ID, Official: c.official,
			Avatar: e.stats.avatar(c.Key()), Today: e.stats.channelToday(c.Key()), Accts: []ChanAcct{}}
		if c.known {
			live := c.live
			cv.Live = &live
		}
		gv := &games[c.game]
		watching := false
		for _, id := range e.order {
			x := e.accts[id]
			if x == nil || x.Platform != c.Platform {
				continue
			}
			ca := ChanAcct{Login: x.Login, Today: e.stats.todayIn(x.ID, c.Login), Watching: x.watches[c.Login] != nil}
			if p, ok := x.points[c.Login]; ok {
				ca.Points = &p
			}
			watching = watching || ca.Watching
			cv.Accts = append(cv.Accts, ca)
		}
		gv.Count++
		if c.known && c.live {
			gv.Live++
		}
		if watching {
			gv.Watching++
		}
		gv.Today += cv.Today
		s.Channels = append(s.Channels, cv)
	}
	for i, g := range cfg.Games {
		for _, c := range g.Slots {
			open := e.cards[c.ID].Alive()
			mb := e.use.view.CardMB[c.ID]
			s.Deck = append(s.Deck, CardView{Card: c, Game: g.ID, Open: open, Title: cardTitle(c.ID, g.Name), MB: mb})
			games[i].Slots = append(games[i].Slots, c.ID)
			if open {
				games[i].Running = true
				games[i].Open++
				games[i].MB += mb
			}
		}
	}
	s.Games = games
	s.LiveGame = cfg.LiveGame
	s.Update = e.updateViewLocked()
	s.Stats = e.stats.view()
	s.Usage = e.use.view
	return s
}
