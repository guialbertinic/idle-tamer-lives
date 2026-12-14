// Package engine decides which live each account watches, keeps the
// downloads running, reads the points and handles logins.
package engine

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sort"
	"strconv"
	"sync"
	"time"

	"idle-tamer-lives/internal/hls"
	"idle-tamer-lives/internal/kick"
	"idle-tamer-lives/internal/netmeter"
	"idle-tamer-lives/internal/sources"
	"idle-tamer-lives/internal/store"
	"idle-tamer-lives/internal/twitch"
)

const (
	listEvery   = time.Minute
	checkEvery  = 2 * time.Minute
	pointsEvery = 150 * time.Second
	retryAfter  = 3 * time.Minute
)

type acct struct {
	store.Account
	tw      *twitch.Client
	kc      *kick.Client
	status  string // "checking" | "ok" | "login" | "error"
	errText string
	watches map[string]*watch // by channel login
	points  map[string]int
}

type watch struct {
	channel string
	id      string
	stream  *hls.Stream
	cancel  context.CancelFunc
	since   time.Time
}

type liveCheck struct {
	live bool
	at   time.Time
}

// Engine is the program's state. Every method is safe for concurrent use.
type Engine struct {
	st   *store.Store
	ctx  context.Context
	wake chan struct{}
	// recheck asks checkLive to run now (an account just became ok).
	recheck chan struct{}

	// Spawn starts a child window process (set by main).
	Spawn func(args ...string) (*Child, error)
	// OpenURL opens an address in the user's browser (set by main).
	OpenURL func(string)
	// OnChange is called when the tray status may have changed.
	OnChange func()

	mu        sync.Mutex
	accts     map[string]*acct
	order     []string
	lists     map[string][]sources.Channel
	listErr   map[string]string
	checked   map[string]liveCheck
	offUntil  map[string]time.Time
	twLogin   *twitchLogin
	kickState string
	kickChild *Child
	cards     map[int]*Child
	ui        *Child
	shop      shopCache
	buying    bool
	data      dataMeter
	upd       updState
	stats     stats
	wasLive   map[string]bool
	use       usage
}

func New(st *store.Store) *Engine {
	e := &Engine{
		st:       st,
		wake:     make(chan struct{}, 1),
		recheck:  make(chan struct{}, 1),
		accts:    map[string]*acct{},
		lists:    map[string][]sources.Channel{},
		listErr:  map[string]string{},
		checked:  map[string]liveCheck{},
		offUntil: map[string]time.Time{},
		cards:    map[int]*Child{},
		wasLive:  map[string]bool{},
	}
	e.data.load(st.Config())
	e.stats.load(st)
	return e
}

func newID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Wake asks the scheduler to run now.
func (e *Engine) Wake() {
	select {
	case e.wake <- struct{}{}:
	default:
	}
}

func (e *Engine) changed() {
	if e.OnChange != nil {
		go e.OnChange()
	}
}

// Run starts the loops; it returns when ctx ends.
func (e *Engine) Run(ctx context.Context) {
	e.ctx = ctx
	for _, a := range e.st.Config().Accounts {
		e.addAcct(a)
	}
	go e.loop(ctx, listEvery, e.refreshLists)
	go e.loopOr(ctx, checkEvery, e.recheck, e.checkLive)
	go e.loop(ctx, pointsEvery, e.readPoints)
	go e.loop(ctx, 30*time.Second, e.tickData)
	go e.loop(ctx, 2*time.Minute, e.readAvatars)
	go e.loop(ctx, 3*time.Second, e.readUsage)
	go e.updateLoop(ctx)

	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		e.schedule()
		select {
		case <-ctx.Done():
			e.stopAll()
			e.data.save(e.st)
			e.stats.save(e.st)
			return
		case <-e.wake:
		case <-t.C:
		}
	}
}

func (e *Engine) loop(ctx context.Context, every time.Duration, fn func(context.Context)) {
	e.loopOr(ctx, every, nil, fn)
}

// loopOr runs fn every interval, and also when now receives.
func (e *Engine) loopOr(ctx context.Context, every time.Duration, now <-chan struct{}, fn func(context.Context)) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		fn(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-now:
		}
	}
}

// addAcct builds the client of a stored account and checks its login.
func (e *Engine) addAcct(a store.Account) *acct {
	x := &acct{Account: a, status: "checking", watches: map[string]*watch{}, points: map[string]int{}}
	secret := e.st.Secret(a.ID)
	switch a.Platform {
	case "twitch":
		s := twitch.DecodeSecret(secret)
		x.tw = twitch.NewClient(s, a.Login, a.UserID)
		id := a.ID
		x.tw.OnRefresh = func(s twitch.Secret) { _ = e.st.SetSecret(id, s.Encode()) }
	case "kick":
		x.kc = kick.New(secret)
	}
	e.mu.Lock()
	if old := e.accts[a.ID]; old != nil {
		e.stopAcctLocked(old)
	} else {
		e.order = append(e.order, a.ID)
	}
	e.accts[a.ID] = x
	e.mu.Unlock()
	if secret == "" {
		e.setStatus(x, "login", "")
		return x
	}
	go e.verify(x)
	return x
}

func (e *Engine) verify(x *acct) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var err error
	switch x.Platform {
	case "twitch":
		_, _, err = twitch.Validate(ctx, x.tw.Token())
		if errors.Is(err, twitch.ErrAuth) {
			err = x.tw.TryRefresh(ctx)
		}
		if err != nil && errors.Is(err, twitch.ErrAuth) {
			e.setStatus(x, "login", "")
			return
		}
	case "kick":
		_, _, err = x.kc.User(ctx)
		if errors.Is(err, kick.ErrAuth) {
			e.setStatus(x, "login", "")
			return
		}
	}
	if err != nil {
		// Network trouble: try to watch anyway; a real login problem shows up later.
		e.setStatus(x, "ok", err.Error())
	} else {
		e.setStatus(x, "ok", "")
	}
	e.Wake()
}

func (e *Engine) setStatus(x *acct, status, errText string) {
	e.mu.Lock()
	was := x.status
	x.status, x.errText = status, errText
	if status == "login" {
		e.stopAcctLocked(x)
	}
	e.mu.Unlock()
	if status == "login" && was != "login" {
		e.stats.event(Event{Kind: "login", Platform: x.Platform, Account: x.Login})
	}
	if status == "ok" && was != "ok" {
		select {
		case e.recheck <- struct{}{}:
		default:
		}
	}
	e.changed()
}

func (e *Engine) stopAcctLocked(x *acct) {
	for k, w := range x.watches {
		w.cancel()
		delete(x.watches, k)
	}
}

func (e *Engine) stopAll() {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, x := range e.accts {
		e.stopAcctLocked(x)
	}
}

// refreshLists reads the partner game's channel list from our server.
func (e *Engine) refreshLists(ctx context.Context) {
	for _, g := range e.st.Config().Games {
		if !g.Partner {
			continue
		}
		c, cancel := context.WithTimeout(ctx, 20*time.Second)
		list, err := sources.Fetch(c, store.PartnerListURL)
		cancel()
		e.mu.Lock()
		if err != nil {
			e.listErr[g.ID] = err.Error() // keep the last good list
		} else {
			e.lists[g.ID] = list
			delete(e.listErr, g.ID)
		}
		e.mu.Unlock()
	}
	e.Wake()
}

// candidate is a channel of a game, in the game's order, with its live state.
type candidate struct {
	sources.Channel
	live     bool
	known    bool
	game     int  // index in the config's games
	official bool // from the partner game's own list
}

// candidatesLocked lists each game's channels: the official list of the
// partner game, then the ones the player added. With onlyOn it lists only
// the games that are on, and a channel in two games counts for the first;
// otherwise each game lists all its channels.
func (e *Engine) candidatesLocked(cfg store.Config, onlyOn bool) []candidate {
	var out []candidate
	seen := map[string]int{}
	for gi, g := range cfg.Games {
		if onlyOn && !g.On {
			continue
		}
		var list []sources.Channel
		if g.Partner {
			list = append(list, e.lists[g.ID]...)
		}
		official := len(list)
		list = append(list, sources.ParseMine(g.Channels)...)
		for i, ch := range list {
			c := candidate{Channel: ch, game: gi, official: i < official}
			if ch.Live != nil {
				c.live, c.known = *ch.Live, true
			} else if lc, ok := e.checked[ch.Key()]; ok {
				c.live, c.known = lc.live, true
			}
			key := ch.Key()
			if !onlyOn {
				key = g.ID + "|" + key
			}
			if j, ok := seen[key]; ok {
				if !out[j].known && c.known {
					out[j].live, out[j].known = c.live, true
				}
				continue
			}
			seen[key] = len(out)
			out = append(out, c)
		}
	}
	return out
}

// schedule gives each account its first live channels and stops the rest.
func (e *Engine) schedule() {
	cfg := e.st.Config()
	e.mu.Lock()
	defer e.mu.Unlock()
	cands := e.candidatesLocked(cfg, true)
	now := time.Now()
	for _, c := range cands {
		if !c.known {
			continue
		}
		if was, ok := e.wasLive[c.Key()]; ok && !was && c.live {
			e.stats.event(Event{Kind: "live", Platform: c.Platform, Channel: c.Login})
		}
		e.wasLive[c.Key()] = c.live
	}
	for _, id := range e.order {
		x := e.accts[id]
		if x == nil {
			continue
		}
		if x.status != "ok" {
			e.stopAcctLocked(x)
			continue
		}
		picks := pickLives(cands, x.Platform, cfg.LivesPerAcct, func(login string) bool {
			return now.Before(e.offUntil[x.ID+"|"+login])
		})
		want := map[string]bool{}
		for _, c := range picks {
			want[c.Login] = true
		}
		for login, w := range x.watches {
			if !want[login] {
				w.cancel()
				delete(x.watches, login)
			}
		}
		for _, c := range picks {
			if x.watches[c.Login] == nil {
				e.startWatchLocked(x, c.Login)
			}
		}
	}
	go e.changed()
}

// pickLives chooses an account's live channels. The games that are on take
// turns, one live channel each per round: two games share an account's
// lives, and a game with nobody live leaves them all to the others.
func pickLives(cands []candidate, platform string, n int, resting func(login string) bool) []candidate {
	byGame := map[int][]candidate{}
	var games []int
	for _, c := range cands {
		if c.Platform != platform || !c.live || resting(c.Login) {
			continue
		}
		if _, ok := byGame[c.game]; !ok {
			games = append(games, c.game)
		}
		byGame[c.game] = append(byGame[c.game], c)
	}
	var picks []candidate
	for round := 0; len(picks) < n; round++ {
		added := false
		for _, g := range games {
			if len(picks) < n && round < len(byGame[g]) {
				picks = append(picks, byGame[g][round])
				added = true
			}
		}
		if !added {
			break
		}
	}
	return picks
}

func (e *Engine) startWatchLocked(x *acct, channel string) {
	ctx, cancel := context.WithCancel(e.ctx)
	w := &watch{channel: channel, id: newID(), stream: &hls.Stream{}, cancel: cancel, since: time.Now()}
	x.watches[channel] = w
	go func() {
		var err error
		if x.tw != nil {
			err = x.tw.Watch(ctx, channel, w.stream)
		} else {
			err = x.kc.Watch(ctx, channel, w.stream)
		}
		byItself := ctx.Err() == nil
		cancel()
		e.mu.Lock()
		if x.watches[channel] == w {
			delete(x.watches, channel)
		}
		if byItself {
			e.offUntil[x.ID+"|"+channel] = time.Now().Add(retryAfter)
			if errors.Is(err, twitch.ErrOffline) || errors.Is(err, kick.ErrOffline) {
				e.checked[x.Platform+":"+channel] = liveCheck{live: false, at: time.Now()}
			}
		}
		e.mu.Unlock()
		if errors.Is(err, twitch.ErrAuth) || errors.Is(err, kick.ErrAuth) {
			e.setStatus(x, "login", "")
		}
		if byItself {
			e.Wake()
		}
	}()
}

// checkLive checks, with the accounts' own logins, the channels whose list
// does not say whether they are live (the ones pasted by hand).
func (e *Engine) checkLive(ctx context.Context) {
	cfg := e.st.Config()
	e.mu.Lock()
	var todo []sources.Channel
	for _, c := range e.candidatesLocked(cfg, true) {
		if c.Live == nil && len(todo) < 40 {
			todo = append(todo, c.Channel)
		}
	}
	var tw *twitch.Client
	var kc *kick.Client
	for _, id := range e.order {
		x := e.accts[id]
		if x == nil || x.status != "ok" {
			continue
		}
		if x.tw != nil && tw == nil {
			tw = x.tw
		}
		if x.kc != nil && kc == nil {
			kc = x.kc
		}
	}
	e.mu.Unlock()
	for _, ch := range todo {
		c, cancel := context.WithTimeout(ctx, 20*time.Second)
		live, ok := false, false
		switch {
		case ch.Platform == "twitch" && tw != nil:
			_, bid, err := tw.StreamInfo(c, ch.Login)
			live, ok = bid != "", err == nil
		case ch.Platform == "kick" && kc != nil:
			info, err := kc.Channel(c, ch.Login)
			if errors.Is(err, kick.ErrNotFound) {
				live, ok = false, true
			} else if err == nil {
				live, ok = info.LiveID != 0, true
			}
		}
		cancel()
		if ok {
			e.mu.Lock()
			e.checked[ch.Key()] = liveCheck{live: live, at: time.Now()}
			e.mu.Unlock()
		}
		if ctx.Err() != nil {
			return
		}
	}
	e.Wake()
}

// readPoints reads the balance of the channels being watched and collects
// Twitch's bonus chest.
func (e *Engine) readPoints(ctx context.Context) {
	type job struct {
		x       *acct
		channel string
	}
	var jobs []job
	e.mu.Lock()
	for _, id := range e.order {
		x := e.accts[id]
		if x == nil || x.status != "ok" {
			continue
		}
		for ch := range x.watches {
			jobs = append(jobs, job{x, ch})
		}
	}
	e.mu.Unlock()
	for _, j := range jobs {
		c, cancel := context.WithTimeout(ctx, 20*time.Second)
		bal, ok, chest := 0, false, false
		if j.x.tw != nil {
			if p, err := j.x.tw.Points(c, j.channel); err == nil {
				bal, ok = p.Balance, true
				if p.ClaimID != "" && j.x.tw.Claim(c, p.ChannelID, p.ClaimID) == nil {
					bal += 50
					chest = true
				}
			}
		} else if p, err := j.x.kc.Points(c, j.channel); err == nil {
			bal, ok = p, true
		}
		cancel()
		if ok {
			e.mu.Lock()
			old, had := j.x.points[j.channel]
			j.x.points[j.channel] = bal
			e.mu.Unlock()
			if had && bal > old {
				e.stats.gain(j.x.Platform, j.x.ID, j.channel, bal-old)
			}
			if chest {
				e.stats.chest(j.x.Login, j.channel)
			}
		}
	}
}

// ---- data usage ----

type dataMeter struct {
	mu        sync.Mutex
	day       string
	baseToday float64 // MB counted before this run, today
	startNet  int64   // netmeter total when "today" began in this run
	samples   []sample
	lastSave  time.Time
}

type sample struct {
	at    time.Time
	bytes int64
}

func today() string { return time.Now().Format("2006-01-02") }

func (d *dataMeter) load(cfg store.Config) {
	d.day = today()
	if cfg.DataDay == d.day {
		d.baseToday = cfg.DataMBToday
	}
}

func (d *dataMeter) tick() {
	d.mu.Lock()
	defer d.mu.Unlock()
	now, total := time.Now(), netmeter.Total()
	if t := today(); t != d.day {
		d.day, d.baseToday, d.startNet = t, 0, total
	}
	d.samples = append(d.samples, sample{now, total})
	for len(d.samples) > 1 && now.Sub(d.samples[0].at) > 10*time.Minute {
		d.samples = d.samples[1:]
	}
}

func (d *dataMeter) todayMB() float64 {
	return d.baseToday + float64(netmeter.Total()-d.startNet)/1e6
}

// perHour estimates MB per hour from the last minutes.
func (d *dataMeter) perHour() float64 {
	if len(d.samples) < 2 {
		return 0
	}
	a, b := d.samples[0], d.samples[len(d.samples)-1]
	secs := b.at.Sub(a.at).Seconds()
	if secs < 50 {
		return 0
	}
	return float64(b.bytes-a.bytes) / 1e6 / secs * 3600
}

func (d *dataMeter) save(st *store.Store) {
	d.mu.Lock()
	day, mb := d.day, d.todayMB()
	d.lastSave = time.Now()
	d.mu.Unlock()
	_ = st.Update(func(c *store.Config) { c.DataDay, c.DataMBToday = day, mb })
}

func (e *Engine) tickData(ctx context.Context) {
	e.data.tick()
	e.mu.Lock()
	n := 0
	for _, x := range e.accts {
		for _, w := range x.watches {
			if w.stream.Healthy() {
				n++
			}
		}
	}
	e.mu.Unlock()
	e.stats.watched(float64(n) / 2) // this runs every 30 s
	e.data.mu.Lock()
	due := time.Since(e.data.lastSave) > 5*time.Minute
	e.data.mu.Unlock()
	if due {
		e.data.save(e.st)
		e.stats.save(e.st)
	}
}

// Stream returns a stream being downloaded, by its id (for the player).
func (e *Engine) Stream(id string) *hls.Stream {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, x := range e.accts {
		for _, w := range x.watches {
			if w.id == id {
				return w.stream
			}
		}
	}
	return nil
}

func sortedKeys(m map[string]*watch) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func itoa(n int) string { return strconv.Itoa(n) }
