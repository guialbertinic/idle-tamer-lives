// Package api is the local HTTP interface between the background program
// and its windows. It listens only on 127.0.0.1 and every request must
// carry the random key the program gives to its own windows.
package api

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"idle-tamer-lives/internal/engine"
)

type Server struct {
	E    *engine.Engine
	Key  string
	Addr string
	// Quit ends the program (tray "Quit" or the window's button).
	Quit func()
}

func NewKey() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Start listens on a random local port.
func (s *Server) Start() error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	s.Addr = ln.Addr().String()
	srv := &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(ln)
	return nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Key")), []byte(s.Key)) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/hls/") {
		s.hls(w, r)
		return
	}
	ctx := r.Context()
	switch r.Method + " " + r.URL.Path {
	case "GET /api/state":
		reply(w, s.E.Snapshot(), nil)
	case "POST /api/twitch/login":
		c, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		reply(w, ok, s.E.StartTwitchLogin(c))
	case "POST /api/twitch/cancel":
		s.E.CancelTwitchLogin()
		reply(w, ok, nil)
	case "POST /api/kick/login":
		reply(w, ok, s.E.StartKickLogin())
	case "POST /api/kick/token":
		var b struct{ Token string }
		if read(w, r, &b) {
			c, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			reply(w, ok, s.E.AddKickToken(c, b.Token))
		}
	case "POST /api/account/remove":
		var b struct{ ID string }
		if read(w, r, &b) {
			reply(w, ok, s.E.RemoveAccount(b.ID))
		}
	case "POST /api/settings":
		var b engine.Settings
		if read(w, r, &b) {
			reply(w, ok, s.E.Apply(b))
		}
	case "GET /api/shop":
		c, cancel := context.WithTimeout(ctx, 90*time.Second)
		defer cancel()
		reply(w, s.E.Shop(c, r.URL.Query().Get("fresh") == "1"), nil)
	case "POST /api/buy/check", "POST /api/buy/confirm":
		var b struct {
			Kind     string
			Hours    int
			Accounts []string
		}
		if read(w, r, &b) {
			c, cancel := context.WithTimeout(ctx, 3*time.Minute)
			defer cancel()
			if strings.HasSuffix(r.URL.Path, "check") {
				p, err := s.E.Check(c, b.Kind, b.Hours, b.Accounts)
				reply(w, p, err)
			} else {
				p, err := s.E.Buy(c, b.Kind, b.Hours, b.Accounts)
				reply(w, p, err)
			}
		}
	case "POST /api/deck/open", "POST /api/deck/close":
		var b struct {
			ID    int
			Float bool
		}
		if read(w, r, &b) {
			if strings.HasSuffix(r.URL.Path, "open") {
				s.E.OpenCard(b.ID, b.Float)
			} else {
				s.E.CloseCard(b.ID)
			}
			reply(w, ok, nil)
		}
	case "POST /api/deck/mute":
		var b struct {
			ID    int
			Muted bool
		}
		if read(w, r, &b) {
			reply(w, ok, s.E.MuteCard(b.ID, b.Muted))
		}
	case "GET /api/deck/muted":
		id, _ := strconv.Atoi(r.URL.Query().Get("id"))
		reply(w, map[string]bool{"muted": s.E.CardMuted(id)}, nil)
	case "POST /api/update/check":
		reply(w, ok, s.E.CheckUpdate(ctx))
	case "POST /api/update/install":
		c, cancel := context.WithTimeout(ctx, 10*time.Minute)
		defer cancel()
		reply(w, ok, s.E.InstallUpdate(c))
	case "POST /api/open":
		var b struct{ URL string }
		if read(w, r, &b) {
			if allowedLink(b.URL) && s.E.OpenURL != nil {
				s.E.OpenURL(b.URL)
			}
			reply(w, ok, nil)
		}
	case "POST /api/quit":
		reply(w, ok, nil)
		if s.Quit != nil {
			go s.Quit()
		}
	default:
		http.NotFound(w, r)
	}
}

var ok = map[string]bool{"ok": true}

func allowedLink(u string) bool {
	for _, p := range []string{"https://www.twitch.tv/", "https://kick.com/", "https://play.idletamer.com", "https://github.com/"} {
		if strings.HasPrefix(u, p) {
			return true
		}
	}
	return false
}

func read(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(v); err != nil {
		http.Error(w, `{"error":"bad request"}`, http.StatusBadRequest)
		return false
	}
	return true
}

func reply(w http.ResponseWriter, v any, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(v)
}

// hls serves /hls/<stream>/index.m3u8 and its segments from memory.
func (s *Server) hls(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/hls/"), "/")
	if len(parts) != 2 {
		http.NotFound(w, r)
		return
	}
	st := s.E.Stream(parts[0])
	if st == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	name := parts[1]
	switch {
	case name == "index.m3u8":
		pl, ok := st.Playlist()
		if !ok {
			http.Error(w, "not ready", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		_, _ = w.Write([]byte(pl))
	case name == "init.mp4":
		data, ok := st.Segment("init")
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "video/mp4")
		_, _ = w.Write(data)
	case strings.HasSuffix(name, ".ts"):
		seq := strings.TrimSuffix(name, ".ts")
		if _, err := strconv.ParseInt(seq, 10, 64); err != nil {
			http.NotFound(w, r)
			return
		}
		data, ok := st.Segment(seq)
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "video/mp2t")
		_, _ = w.Write(data)
	default:
		http.NotFound(w, r)
	}
}
