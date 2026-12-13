package kick

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"

	"idle-tamer-lives/internal/hls"
)

var ErrOffline = errors.New("offline")

// clientToken is the public token Kick's own web player sends to its
// viewer websocket (it is the same for everyone, not a user secret).
const clientToken = "e1393935a959b4020a4491574f6490129f678acdaa92760471263db43487f823"

// Watch downloads the live (video and audio, lowest quality) and keeps the
// viewer websocket open with the website's "watching" events.
func (c *Client) Watch(ctx context.Context, slug string, s *hls.Stream) error {
	ch, err := c.Channel(ctx, slug)
	if err != nil {
		return err
	}
	if ch.LiveID == 0 || ch.PlaybackURL == "" {
		return ErrOffline
	}
	s.Referer = "https://kick.com/"
	first := ch.PlaybackURL
	s.Master = func(ctx context.Context) (string, error) {
		if first != "" {
			u := first
			first = ""
			return u, nil
		}
		ch, err := c.Channel(ctx, slug)
		if err != nil {
			return "", err
		}
		if ch.LiveID == 0 || ch.PlaybackURL == "" {
			return "", hls.ErrEnded
		}
		return ch.PlaybackURL, nil
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	wsDone := make(chan error, 1)
	go func() { wsDone <- c.viewerLoop(ctx, slug, ch) }()

	check := time.NewTicker(2 * time.Minute)
	defer check.Stop()
	for {
		select {
		case err := <-done:
			if errors.Is(err, hls.ErrEnded) {
				return ErrOffline
			}
			return err
		case err := <-wsDone:
			if errors.Is(err, ErrAuth) {
				return err
			}
			wsDone = nil // the loop retries by itself; nil only when ctx ended
		case <-check.C:
			now, err := c.Channel(ctx, slug)
			if errors.Is(err, ErrAuth) {
				return err
			}
			if err == nil && now.LiveID == 0 {
				return ErrOffline
			}
			if err == nil && now.LiveID != ch.LiveID {
				ch.LiveID = now.LiveID
			}
		}
	}
}

func (c *Client) viewerToken(ctx context.Context, slug string) (string, error) {
	st, data, err := c.do(ctx, http.MethodGet, "https://websockets.kick.com/viewer/v1/token", slug, nil,
		map[string]string{"x-client-token": clientToken})
	if err != nil {
		return "", err
	}
	if st != http.StatusOK {
		return "", errors.New("kick viewer token: HTTP " + http.StatusText(st))
	}
	var d struct {
		Data *struct {
			Token string `json:"token"`
		} `json:"data"`
		Token string `json:"token"`
	}
	_ = json.Unmarshal(data, &d)
	if d.Data != nil && d.Data.Token != "" {
		return d.Data.Token, nil
	}
	if d.Token != "" {
		return d.Token, nil
	}
	return "", errors.New("kick: no viewer token")
}

func jitter(min, max float64) time.Duration {
	return time.Duration((min + rand.Float64()*(max-min)) * float64(time.Second))
}

// viewerLoop keeps the viewer websocket up, reconnecting with backoff.
func (c *Client) viewerLoop(ctx context.Context, slug string, ch *Channel) error {
	wait := 5 * time.Second
	for ctx.Err() == nil {
		err := c.viewerOnce(ctx, slug, ch)
		if errors.Is(err, ErrAuth) {
			return err
		}
		if ctx.Err() != nil {
			break
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
		if wait < 2*time.Minute {
			wait *= 2
		}
	}
	return ctx.Err()
}

func (c *Client) viewerOnce(ctx context.Context, slug string, ch *Channel) error {
	tok, err := c.viewerToken(ctx, slug)
	if err != nil {
		return err
	}
	hdr := http.Header{}
	hdr.Set("Origin", "https://kick.com")
	hdr.Set("User-Agent", userAgent)
	ws, _, err := websocket.Dial(ctx, "wss://websockets.kick.com/viewer/v1/connect?token="+tok, &websocket.DialOptions{HTTPHeader: hdr})
	if err != nil {
		return err
	}
	defer ws.CloseNow()
	ws.SetReadLimit(1 << 20)

	send := func(v any) error {
		b, _ := json.Marshal(v)
		wctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		return ws.Write(wctx, websocket.MessageText, b)
	}
	readErr := make(chan error, 1)
	pings := make(chan struct{}, 4)
	go func() {
		for {
			_, msg, err := ws.Read(ctx)
			if err != nil {
				readErr <- err
				return
			}
			if strings.Contains(string(msg), `"ping"`) || strings.TrimSpace(string(msg)) == "ping" {
				select {
				case pings <- struct{}{}:
				default:
				}
			}
		}
	}()

	nextHS, nextWatch := time.Now(), time.Now()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			ws.Close(websocket.StatusNormalClosure, "")
			return ctx.Err()
		case err := <-readErr:
			return err
		case <-pings:
			if err := send(map[string]string{"type": "pong"}); err != nil {
				return err
			}
		case now := <-tick.C:
			if !now.Before(nextHS) {
				if err := send(map[string]any{"type": "channel_handshake", "data": map[string]any{"message": map[string]any{"channelId": ch.ID}}}); err != nil {
					return err
				}
				if err := send(map[string]string{"type": "ping"}); err != nil {
					return err
				}
				nextHS = now.Add(jitter(25, 35))
			}
			if !now.Before(nextWatch) {
				if err := send(map[string]any{"type": "user_event", "data": map[string]any{"message": map[string]any{
					"name": "tracking.user.watch.livestream", "channel_id": ch.ID, "livestream_id": ch.LiveID,
				}}}); err != nil {
					return err
				}
				nextWatch = now.Add(jitter(9.5, 12.5))
			}
		}
	}
}
