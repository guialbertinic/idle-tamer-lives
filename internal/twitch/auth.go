// Package twitch talks to Twitch the way its website and TV app do:
// device-code login, GQL for points and rewards, and the "minute-watched"
// event while the live is downloaded.
package twitch

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ClientID is Twitch's own TV app, which signs in with a code typed on
// twitch.tv/activate: the program never sees the password.
const ClientID = "ue6666qo983tsx6so1t0vnawi233wa"

const tvUserAgent = "Mozilla/5.0 (Linux; Android 7.1; Smart Box C1) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/108.0.0.0 Safari/537.36"

var ErrAuth = errors.New("twitch: login expired")

var httpClient = &http.Client{Timeout: 25 * time.Second}

// Secret is what is stored (encrypted) for a Twitch account.
type Secret struct {
	Access   string `json:"access"`
	Refresh  string `json:"refresh,omitempty"`
	DeviceID string `json:"device"`
}

func (s Secret) Encode() string { b, _ := json.Marshal(s); return string(b) }

func DecodeSecret(v string) Secret {
	var s Secret
	_ = json.Unmarshal([]byte(v), &s)
	return s
}

func NewDeviceID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// DeviceCode is a pending login: the user types UserCode on twitch.tv/activate.
type DeviceCode struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
	DeviceID        string `json:"-"`
}

func postForm(ctx context.Context, u string, form url.Values, deviceID string) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(form.Encode()))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Client-Id", ClientID)
	req.Header.Set("Origin", "https://android.tv.twitch.tv")
	req.Header.Set("Referer", "https://android.tv.twitch.tv/")
	req.Header.Set("User-Agent", tvUserAgent)
	req.Header.Set("X-Device-Id", deviceID)
	resp, err := httpClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, b, err
}

// StartDevice asks Twitch for a code to type on twitch.tv/activate.
func StartDevice(ctx context.Context) (*DeviceCode, error) {
	dev := NewDeviceID()
	st, b, err := postForm(ctx, "https://id.twitch.tv/oauth2/device", url.Values{
		"client_id": {ClientID},
		"scopes":    {"channel_read chat:read user_blocks_edit user_blocks_read user_follows_edit user_read"},
	}, dev)
	if err != nil {
		return nil, err
	}
	if st != http.StatusOK {
		return nil, fmt.Errorf("twitch device: HTTP %d", st)
	}
	var dc DeviceCode
	if err := json.Unmarshal(b, &dc); err != nil || dc.DeviceCode == "" {
		return nil, errors.New("twitch device: bad answer")
	}
	if dc.Interval < 1 {
		dc.Interval = 5
	}
	dc.DeviceID = dev
	return &dc, nil
}

// WaitDevice polls until the user types the code (or it expires).
func WaitDevice(ctx context.Context, dc *DeviceCode) (Secret, error) {
	deadline := time.Now().Add(time.Duration(dc.ExpiresIn) * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return Secret{}, ctx.Err()
		case <-time.After(time.Duration(dc.Interval) * time.Second):
		}
		st, b, err := postForm(ctx, "https://id.twitch.tv/oauth2/token", url.Values{
			"client_id":   {ClientID},
			"device_code": {dc.DeviceCode},
			"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
		}, dc.DeviceID)
		if err != nil || st != http.StatusOK {
			continue // 400 = not typed yet
		}
		var tok struct {
			Access  string `json:"access_token"`
			Refresh string `json:"refresh_token"`
		}
		if json.Unmarshal(b, &tok) == nil && tok.Access != "" {
			return Secret{Access: tok.Access, Refresh: tok.Refresh, DeviceID: dc.DeviceID}, nil
		}
	}
	return Secret{}, errors.New("twitch: code expired")
}

// Refresh trades the refresh token for a new access token.
func Refresh(ctx context.Context, s Secret) (Secret, error) {
	if s.Refresh == "" {
		return s, ErrAuth
	}
	st, b, err := postForm(ctx, "https://id.twitch.tv/oauth2/token", url.Values{
		"client_id":     {ClientID},
		"refresh_token": {s.Refresh},
		"grant_type":    {"refresh_token"},
	}, s.DeviceID)
	if err != nil {
		return s, err
	}
	if st != http.StatusOK {
		return s, ErrAuth
	}
	var tok struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
	}
	if json.Unmarshal(b, &tok) != nil || tok.Access == "" {
		return s, ErrAuth
	}
	s.Access = tok.Access
	if tok.Refresh != "" {
		s.Refresh = tok.Refresh
	}
	return s, nil
}

// Validate returns the login and user id of a token.
func Validate(ctx context.Context, access string) (login, userID string, err error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://id.twitch.tv/oauth2/validate", nil)
	req.Header.Set("Authorization", "OAuth "+access)
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return "", "", ErrAuth
	}
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("twitch validate: HTTP %d", resp.StatusCode)
	}
	var v struct {
		Login  string `json:"login"`
		UserID string `json:"user_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		return "", "", err
	}
	return v.Login, v.UserID, nil
}
