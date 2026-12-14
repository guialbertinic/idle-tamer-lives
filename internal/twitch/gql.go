package twitch

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"idle-tamer-lives/internal/hls"
)

const gqlURL = "https://gql.twitch.tv/gql"

// Persisted query hashes used by the Twitch website.
const (
	hashPointsContext = "7fe050e3761eb2cf258d70ee1a21cbd76fa8cf3d7e7b12fc437e7029d446b5e3"
	hashClaim         = "46aaeebe02c99afdf4fc97c7c0cba964124bf6b0af229395f1f6d1feed05b3d0"
	hashRedeem        = "d56249a7adb4978898ea3412e196688d4ac3cea1c0c2dfd65561d229ea5dcc42"
	hashPlayback      = "ed230aa1e33e07eebb8928504583da78a5173989fadfb1ac94be06a04f3cdbe9"
	hashStreamInfo    = "198492e0857f6aedead9665c81c5a06d67b25b58034649687124083ff288597d"
)

// Client is one signed-in Twitch account.
type Client struct {
	mu      sync.Mutex
	secret  Secret
	UserID  string
	Login   string
	session string
	// OnRefresh is called when the token is renewed, so it can be saved.
	OnRefresh func(Secret)
}

func NewClient(s Secret, login, userID string) *Client {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return &Client{secret: s, Login: login, UserID: userID, session: hex.EncodeToString(b)}
}

func (c *Client) token() Secret {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.secret
}

type gqlReq struct {
	Query         string         `json:"query,omitempty"`
	OperationName string         `json:"operationName,omitempty"`
	Variables     map[string]any `json:"variables"`
	Extensions    map[string]any `json:"extensions"`
}

func (c *Client) gql(ctx context.Context, op, hash string, vars map[string]any, out any) error {
	for attempt := 0; attempt < 2; attempt++ {
		status, body, err := c.gqlOnce(ctx, op, hash, vars)
		if err != nil {
			return err
		}
		if status == http.StatusUnauthorized && attempt == 0 {
			if err := c.refresh(ctx); err != nil {
				return ErrAuth
			}
			continue
		}
		if status != http.StatusOK {
			return fmt.Errorf("twitch %s: HTTP %d", op, status)
		}
		var env struct {
			Data   json.RawMessage `json:"data"`
			Errors []struct {
				Message string `json:"message"`
			} `json:"errors"`
		}
		if err := json.Unmarshal(body, &env); err != nil {
			return err
		}
		if len(env.Errors) > 0 && len(env.Data) == 0 {
			return fmt.Errorf("twitch %s: %s", op, env.Errors[0].Message)
		}
		if out != nil {
			return json.Unmarshal(env.Data, out)
		}
		return nil
	}
	return ErrAuth
}

func (c *Client) refresh(ctx context.Context) error {
	s, err := Refresh(ctx, c.token())
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.secret = s
	cb := c.OnRefresh
	c.mu.Unlock()
	if cb != nil {
		cb(s)
	}
	return nil
}

func (c *Client) gqlOnce(ctx context.Context, op, hash string, vars map[string]any) (int, []byte, error) {
	payload, _ := json.Marshal(gqlReq{
		OperationName: op,
		Variables:     vars,
		Extensions:    map[string]any{"persistedQuery": map[string]any{"version": 1, "sha256Hash": hash}},
	})
	if hash == "" { // a plain query (op is its text)
		payload, _ = json.Marshal(gqlReq{Query: op, Variables: vars})
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, gqlURL, bytes.NewReader(payload))
	if err != nil {
		return 0, nil, err
	}
	s := c.token()
	req.Header.Set("Authorization", "OAuth "+s.Access)
	req.Header.Set("Client-Id", ClientID)
	req.Header.Set("Client-Session-Id", c.session)
	req.Header.Set("X-Device-Id", s.DeviceID)
	req.Header.Set("User-Agent", hls.UserAgent)
	req.Header.Set("Content-Type", "text/plain;charset=UTF-8")
	if v := site.version(); v != "" {
		req.Header.Set("Client-Version", v)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return resp.StatusCode, b, err
}

// Reward is one item of a channel's points shop.
type Reward struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	Cost          int    `json:"cost"`
	Prompt        string `json:"prompt"`
	Enabled       bool   `json:"isEnabled"`
	Paused        bool   `json:"isPaused"`
	InStock       bool   `json:"isInStock"`
	InputRequired bool   `json:"isUserInputRequired"`
}

// Points is the balance and the shop of one channel for this account.
type Points struct {
	ChannelID string
	Balance   int
	ClaimID   string
	Rewards   []Reward
}

func (c *Client) Points(ctx context.Context, channel string) (*Points, error) {
	var out struct {
		Community struct {
			Channel *struct {
				ID   string `json:"id"`
				Self struct {
					CommunityPoints struct {
						Balance        int `json:"balance"`
						AvailableClaim *struct {
							ID string `json:"id"`
						} `json:"availableClaim"`
					} `json:"communityPoints"`
				} `json:"self"`
				Settings *struct {
					CustomRewards []Reward `json:"customRewards"`
				} `json:"communityPointsSettings"`
			} `json:"channel"`
		} `json:"community"`
	}
	if err := c.gql(ctx, "ChannelPointsContext", hashPointsContext, map[string]any{"channelLogin": channel}, &out); err != nil {
		return nil, err
	}
	ch := out.Community.Channel
	if ch == nil {
		return nil, errors.New("twitch: channel not found")
	}
	p := &Points{ChannelID: ch.ID, Balance: ch.Self.CommunityPoints.Balance}
	if cl := ch.Self.CommunityPoints.AvailableClaim; cl != nil {
		p.ClaimID = cl.ID
	}
	if ch.Settings != nil {
		p.Rewards = ch.Settings.CustomRewards
	}
	return p, nil
}

// Claim collects the bonus chest that appears while watching.
func (c *Client) Claim(ctx context.Context, channelID, claimID string) error {
	return c.gql(ctx, "ClaimCommunityPoints", hashClaim, map[string]any{
		"input": map[string]any{"channelID": channelID, "claimID": claimID},
	}, nil)
}

// Redeem buys a reward with channel points. It returns Twitch's error code, if any.
// Redeem buys a reward; text answers the rewards that ask for one.
func (c *Client) Redeem(ctx context.Context, channelID string, r Reward, text string) error {
	var prompt any
	if r.Prompt != "" {
		prompt = r.Prompt
	}
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	var out struct {
		Redeem *struct {
			Error *struct {
				Code string `json:"code"`
			} `json:"error"`
		} `json:"redeemCommunityPointsCustomReward"`
	}
	input := map[string]any{
		"channelID": channelID, "cost": r.Cost, "prompt": prompt,
		"rewardID": r.ID, "title": r.Title, "transactionID": hex.EncodeToString(b),
	}
	if text != "" {
		input["textInput"] = text
	}
	err := c.gql(ctx, "RedeemCustomReward", hashRedeem, map[string]any{"input": input}, &out)
	if err != nil {
		return err
	}
	if out.Redeem != nil && out.Redeem.Error != nil {
		return errors.New(out.Redeem.Error.Code)
	}
	return nil
}

// Avatars returns the profile picture of each channel (up to 100 at once).
func (c *Client) Avatars(ctx context.Context, logins []string) (map[string]string, error) {
	var out struct {
		Users []*struct {
			Login string `json:"login"`
			Image string `json:"profileImageURL"`
		} `json:"users"`
	}
	q := "query Avatars($logins:[String!]){users(logins:$logins){login profileImageURL(width:70)}}"
	if err := c.gql(ctx, q, "", map[string]any{"logins": logins}, &out); err != nil {
		return nil, err
	}
	m := map[string]string{}
	for _, u := range out.Users {
		if u != nil && strings.HasPrefix(u.Image, "https://") {
			m[strings.ToLower(u.Login)] = u.Image
		}
	}
	return m, nil
}

// StreamInfo returns the channel id and the broadcast id ("" when offline).
func (c *Client) StreamInfo(ctx context.Context, channel string) (channelID, broadcastID string, err error) {
	var out struct {
		User *struct {
			ID     string `json:"id"`
			Stream *struct {
				ID string `json:"id"`
			} `json:"stream"`
		} `json:"user"`
	}
	if err := c.gql(ctx, "VideoPlayerStreamInfoOverlayChannel", hashStreamInfo, map[string]any{"channel": channel}, &out); err != nil {
		return "", "", err
	}
	if out.User == nil {
		return "", "", errors.New("twitch: channel not found")
	}
	if out.User.Stream == nil {
		return out.User.ID, "", nil
	}
	return out.User.ID, out.User.Stream.ID, nil
}

// MasterURL returns the HLS master playlist of a live, signed for this account.
func (c *Client) MasterURL(ctx context.Context, channel string) (string, error) {
	var out struct {
		Token *struct {
			Value     string `json:"value"`
			Signature string `json:"signature"`
		} `json:"streamPlaybackAccessToken"`
	}
	err := c.gql(ctx, "PlaybackAccessToken", hashPlayback, map[string]any{
		"login": channel, "isLive": true, "isVod": false, "vodID": "", "playerType": "site", "platform": "web",
	}, &out)
	if err != nil {
		return "", err
	}
	if out.Token == nil || out.Token.Value == "" {
		return "", errors.New("twitch: no playback token")
	}
	q := make([]string, 0, 8)
	add := func(k, v string) { q = append(q, k+"="+urlEscape(v)) }
	add("sig", out.Token.Signature)
	add("token", out.Token.Value)
	add("allow_source", "true")
	add("fast_bread", "true")
	add("player_backend", "mediaplayer")
	add("playlist_include_framerate", "true")
	add("supported_codecs", "avc1")
	add("p", fmt.Sprint(time.Now().UnixNano()%9999999))
	return "https://usher.ttvnw.net/api/channel/hls/" + strings.ToLower(channel) + ".m3u8?" + strings.Join(q, "&"), nil
}

// siteInfo caches what the Twitch web page gives: the client version and
// the address of the "spade" event collector used for minute-watched.
type siteInfo struct {
	mu      sync.Mutex
	ver     string
	spade   string
	fetched time.Time
}

var site siteInfo

var (
	reBuild    = regexp.MustCompile(`twilightBuildID\s*=\s*"([0-9a-f-]+)"`)
	reSettings = regexp.MustCompile(`(https://(?:static\.twitchcdn\.net|assets\.twitch\.tv)/config/settings\.[^"']*?\.js)`)
	reSpade    = regexp.MustCompile(`"spade_url":"([^"]+)"`)
)

func (s *siteInfo) version() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ver
}

func getText(ctx context.Context, u string) (string, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	req.Header.Set("User-Agent", hls.UserAgent)
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return string(b), err
}

// Spade returns the event collector address, read from twitch.tv once an hour.
func Spade(ctx context.Context, channel string) (string, error) {
	site.mu.Lock()
	if site.spade != "" && time.Since(site.fetched) < time.Hour {
		u := site.spade
		site.mu.Unlock()
		return u, nil
	}
	site.mu.Unlock()
	page, err := getText(ctx, "https://www.twitch.tv/"+channel)
	if err != nil {
		return "", err
	}
	ver := ""
	if m := reBuild.FindStringSubmatch(page); m != nil {
		ver = m[1]
	}
	m := reSettings.FindStringSubmatch(page)
	if m == nil {
		return "", errors.New("twitch: settings not found")
	}
	settings, err := getText(ctx, m[1])
	if err != nil {
		return "", err
	}
	sp := reSpade.FindStringSubmatch(settings)
	if sp == nil {
		return "", errors.New("twitch: spade not found")
	}
	site.mu.Lock()
	site.spade, site.ver, site.fetched = sp[1], ver, time.Now()
	site.mu.Unlock()
	return sp[1], nil
}

func urlEscape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || strings.IndexByte("-_.~", ch) >= 0 {
			b.WriteByte(ch)
		} else {
			fmt.Fprintf(&b, "%%%02X", ch)
		}
	}
	return b.String()
}

// Token is the current access token.
func (c *Client) Token() string { return c.token().Access }

// TryRefresh renews the access token with the refresh token.
func (c *Client) TryRefresh(ctx context.Context) error { return c.refresh(ctx) }
