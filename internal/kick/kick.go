// Package kick talks to Kick like its website: Chrome's TLS fingerprint
// (Kick sits behind Cloudflare), the viewer websocket that counts the view,
// channel points and the points shop.
package kick

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"sync"
	"time"

	http "github.com/bogdanfinn/fhttp"
)

const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/133.0.0.0 Safari/537.36"

var (
	ErrAuth     = errors.New("kick: login expired")
	ErrNotFound = errors.New("kick: not found")
)

// Client is one signed-in Kick account.
type Client struct {
	token string
	mu    sync.Mutex
	http  *http.Client
}

// CleanToken accepts the session cookie as stored by the browser.
func CleanToken(raw string) string {
	t := strings.TrimSpace(raw)
	if u, err := url.QueryUnescape(t); err == nil {
		t = u
	}
	return strings.TrimSpace(strings.TrimPrefix(t, "Bearer "))
}

func New(token string) *Client { return &Client{token: CleanToken(token)} }

func (c *Client) client() (*http.Client, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.http != nil {
		return c.http, nil
	}
	h := newChromeClient()
	c.http = h
	// Visit the home page once, like a browser, to get Cloudflare's cookies.
	if req, err := http.NewRequest(http.MethodGet, "https://kick.com/", nil); err == nil {
		req.Header = http.Header{
			"accept":            {"text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"},
			"accept-language":   {"en-US,en;q=0.9"},
			"user-agent":        {userAgent},
			http.HeaderOrderKey: {"accept", "accept-language", "user-agent"},
		}
		if resp, err := h.Do(req); err == nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<20))
			resp.Body.Close()
		}
	}
	return h, nil
}

func (c *Client) reset() {
	c.mu.Lock()
	c.http = nil
	c.mu.Unlock()
}

func (c *Client) xsrf(h *http.Client) string {
	u, _ := url.Parse("https://kick.com/")
	for _, ck := range h.Jar.Cookies(u) {
		if ck.Name == "XSRF-TOKEN" {
			v, _ := url.QueryUnescape(ck.Value)
			return v
		}
	}
	return ""
}

// do sends a request to kick.com (or websockets.kick.com) and returns the body.
func (c *Client) do(ctx context.Context, method, full, slug string, body any, extra map[string]string) (int, []byte, error) {
	for attempt := 0; attempt < 2; attempt++ {
		h, err := c.client()
		if err != nil {
			return 0, nil, err
		}
		var rd io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = bytes.NewReader(b)
		}
		req, err := http.NewRequestWithContext(ctx, method, full, rd)
		if err != nil {
			return 0, nil, err
		}
		ref := "https://kick.com/"
		if slug != "" {
			ref += slug
		}
		req.Header = http.Header{
			"accept":            {"application/json, text/plain, */*"},
			"accept-language":   {"en-US,en;q=0.9"},
			"authorization":     {"Bearer " + c.token},
			"origin":            {"https://kick.com"},
			"referer":           {ref},
			"user-agent":        {userAgent},
			http.HeaderOrderKey: headerOrder,
		}
		if body != nil {
			req.Header.Set("content-type", "application/json")
			if x := c.xsrf(h); x != "" {
				req.Header.Set("x-xsrf-token", x)
			}
		}
		for k, v := range extra {
			req.Header.Set(k, v)
		}
		resp, err := h.Do(req)
		if err != nil {
			return 0, nil, err
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if err != nil {
			return 0, nil, err
		}
		if resp.StatusCode == http.StatusForbidden && attempt == 0 && !bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) {
			c.reset() // Cloudflare page: start a fresh session
			continue
		}
		if resp.StatusCode == http.StatusUnauthorized {
			return resp.StatusCode, data, ErrAuth
		}
		return resp.StatusCode, data, nil
	}
	return http.StatusForbidden, nil, errors.New("kick: blocked")
}

func (c *Client) getJSON(ctx context.Context, path, slug string, out any) error {
	st, data, err := c.do(ctx, http.MethodGet, "https://kick.com"+path, slug, nil, nil)
	if err != nil {
		return err
	}
	if st == http.StatusNotFound {
		return ErrNotFound
	}
	if st != http.StatusOK {
		return fmt.Errorf("kick %s: HTTP %d", path, st)
	}
	return json.Unmarshal(data, out)
}

// User returns the signed-in account.
func (c *Client) User(ctx context.Context) (id int64, username string, err error) {
	var u struct {
		ID       int64  `json:"id"`
		Username string `json:"username"`
	}
	if err := c.getJSON(ctx, "/api/v1/user", "", &u); err != nil {
		return 0, "", err
	}
	if u.Username == "" {
		return 0, "", ErrAuth
	}
	return u.ID, u.Username, nil
}

// Channel is what the program needs of a Kick channel.
type Channel struct {
	ID          int64
	LiveID      int64
	PlaybackURL string
	Avatar      string
}

func (c *Client) Channel(ctx context.Context, slug string) (*Channel, error) {
	var d struct {
		ID          int64  `json:"id"`
		PlaybackURL string `json:"playback_url"`
		Livestream  *struct {
			ID     int64 `json:"id"`
			IsLive *bool `json:"is_live"`
		} `json:"livestream"`
		User *struct {
			Pic string `json:"profile_pic"`
		} `json:"user"`
	}
	if err := c.getJSON(ctx, "/api/v2/channels/"+slug, slug, &d); err != nil {
		return nil, err
	}
	ch := &Channel{ID: d.ID, PlaybackURL: d.PlaybackURL}
	if d.User != nil && strings.HasPrefix(d.User.Pic, "https://") {
		ch.Avatar = d.User.Pic
	}
	if d.Livestream != nil && (d.Livestream.IsLive == nil || *d.Livestream.IsLive) {
		ch.LiveID = d.Livestream.ID
	}
	return ch, nil
}

// Points is the account's balance in a channel.
func (c *Client) Points(ctx context.Context, slug string) (int, error) {
	var raw json.RawMessage
	if err := c.getJSON(ctx, "/api/v2/channels/"+slug+"/points", slug, &raw); err != nil {
		return 0, err
	}
	var wrap struct {
		Data *struct {
			Points int `json:"points"`
		} `json:"data"`
		Points *int `json:"points"`
	}
	_ = json.Unmarshal(raw, &wrap)
	switch {
	case wrap.Data != nil:
		return wrap.Data.Points, nil
	case wrap.Points != nil:
		return *wrap.Points, nil
	}
	return 0, nil
}

// Reward is one item of a channel's points shop.
type Reward struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	Cost          int    `json:"cost"`
	Enabled       *bool  `json:"is_enabled"`
	Paused        bool   `json:"is_paused"`
	InputRequired bool   `json:"is_user_input_required"`
}

func (c *Client) Rewards(ctx context.Context, slug string) ([]Reward, error) {
	var d struct {
		Data []Reward `json:"data"`
	}
	if err := c.getJSON(ctx, "/api/v2/channels/"+slug+"/rewards", slug, &d); err != nil {
		return nil, err
	}
	return d.Data, nil
}

// Redeem buys a reward with channel points.
func (c *Client) Redeem(ctx context.Context, slug, rewardID string) error {
	st, data, err := c.do(ctx, http.MethodPost,
		"https://kick.com/api/v2/channels/"+slug+"/rewards/"+rewardID+"/redeem", slug,
		map[string]string{"transaction_id": ulid()}, nil)
	if err != nil {
		return err
	}
	if st != http.StatusOK && st != http.StatusCreated {
		msg := strings.TrimSpace(string(data))
		if len(msg) > 120 {
			msg = msg[:120]
		}
		return fmt.Errorf("HTTP %d %s", st, msg)
	}
	return nil
}

// ulid makes a ULID (time + random), the id format Kick uses for redemptions.
func ulid() string {
	const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	var b [16]byte
	ms := uint64(time.Now().UnixMilli())
	for i := 5; i >= 0; i-- {
		b[i] = byte(ms)
		ms >>= 8
	}
	_, _ = rand.Read(b[6:])
	out := make([]byte, 26)
	// 128 bits -> 26 base32 chars (the first holds 3 bits).
	var acc uint64
	bits := 0
	idx := 25
	for i := 15; i >= 0; i-- {
		acc |= uint64(b[i]) << bits
		bits += 8
		for bits >= 5 && idx >= 0 {
			out[idx] = alphabet[acc&31]
			acc >>= 5
			bits -= 5
			idx--
		}
	}
	if idx >= 0 {
		out[idx] = alphabet[acc&31]
	}
	return string(out)
}
