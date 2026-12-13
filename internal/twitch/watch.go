package twitch

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"idle-tamer-lives/internal/hls"
)

var ErrOffline = errors.New("offline")

// Watch downloads the live (video and audio, lowest quality) and sends the
// "minute-watched" event once a minute while segments keep arriving, like
// the website's player does. It returns when the live ends or ctx ends.
func (c *Client) Watch(ctx context.Context, channel string, s *hls.Stream) error {
	channelID, broadcastID, err := c.StreamInfo(ctx, channel)
	if err != nil {
		return err
	}
	if broadcastID == "" {
		return ErrOffline
	}
	s.Referer = "https://www.twitch.tv/"
	s.Master = func(ctx context.Context) (string, error) { return c.MasterURL(ctx, channel) }

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()

	minute := time.NewTicker(time.Minute)
	defer minute.Stop()
	check := time.NewTicker(3 * time.Minute)
	defer check.Stop()
	for {
		select {
		case err := <-done:
			if errors.Is(err, hls.ErrEnded) {
				return ErrOffline
			}
			return err
		case <-minute.C:
			if s.Healthy() {
				_ = c.minuteWatched(ctx, channel, channelID, broadcastID)
			}
		case <-check.C:
			_, bid, err := c.StreamInfo(ctx, channel)
			if errors.Is(err, ErrAuth) {
				return err
			}
			if err == nil {
				if bid == "" {
					return ErrOffline
				}
				broadcastID = bid
			}
		}
	}
}

func (c *Client) minuteWatched(ctx context.Context, channel, channelID, broadcastID string) error {
	spade, err := Spade(ctx, channel)
	if err != nil {
		return err
	}
	event := []map[string]any{{
		"event": "minute-watched",
		"properties": map[string]any{
			"channel_id":   channelID,
			"broadcast_id": broadcastID,
			"player":       "site",
			"user_id":      c.UserID,
			"live":         true,
			"channel":      strings.ToLower(channel),
		},
	}}
	raw, _ := json.Marshal(event)
	form := url.Values{"data": {base64.StdEncoding.EncodeToString(raw)}}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, spade, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", hls.UserAgent)
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		site.mu.Lock()
		site.spade = "" // read it again next time
		site.mu.Unlock()
	}
	return nil
}
