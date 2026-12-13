// Package sources reads channel lists: the Idle Tamer partners, another
// game's list in the same JSON format, and channels pasted by hand.
package sources

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Channel is one live channel candidate. Live is nil when the list does
// not say (channels pasted by hand): the engine then checks it itself.
type Channel struct {
	Platform string `json:"platform"`
	Login    string `json:"login"`
	URL      string `json:"url"`
	Live     *bool  `json:"live"`
}

func (c Channel) Key() string { return c.Platform + ":" + c.Login }

var reLogin = regexp.MustCompile(`^[a-z0-9_][a-z0-9_-]{1,39}$`)

func clean(platform, login string) (Channel, bool) {
	platform = strings.ToLower(strings.TrimSpace(platform))
	login = strings.ToLower(strings.TrimSpace(login))
	if platform != "twitch" && platform != "kick" {
		return Channel{}, false
	}
	if !reLogin.MatchString(login) {
		return Channel{}, false
	}
	ch := Channel{Platform: platform, Login: login}
	if platform == "twitch" {
		ch.URL = "https://www.twitch.tv/" + login
	} else {
		ch.URL = "https://kick.com/" + login
	}
	return ch, true
}

var client = &http.Client{Timeout: 20 * time.Second}

// Fetch reads a list in the Idle Tamer format: {"channels":[{platform,login,url,live}]}.
func Fetch(ctx context.Context, listURL string) ([]Channel, error) {
	u, err := url.Parse(listURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return nil, errors.New("bad address")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, listURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "IdleTamerLives")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var body struct {
		Channels []struct {
			Platform string `json:"platform"`
			Login    string `json:"login"`
			Live     *bool  `json:"live"`
		} `json:"channels"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&body); err != nil {
		return nil, err
	}
	out := make([]Channel, 0, len(body.Channels))
	for _, c := range body.Channels {
		if ch, ok := clean(c.Platform, c.Login); ok {
			ch.Live = c.Live
			out = append(out, ch)
		}
		if len(out) >= 300 {
			break
		}
	}
	return out, nil
}

// ParseMine reads channels pasted by hand, one per line: a link
// (twitch.tv/name, kick.com/name), "twitch:name", "kick:name", or a bare
// name, which is tried on both platforms.
func ParseMine(text string) []Channel {
	var out []Channel
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		l := strings.ToLower(line)
		for _, p := range []string{"https://", "http://", "www.", "m."} {
			l = strings.TrimPrefix(l, p)
		}
		l = strings.TrimRight(l, "/")
		add := func(platform, login string) {
			if i := strings.IndexAny(login, "/?#"); i >= 0 {
				login = login[:i]
			}
			if ch, ok := clean(platform, login); ok {
				out = append(out, ch)
			}
		}
		switch {
		case strings.HasPrefix(l, "twitch.tv/"):
			add("twitch", l[len("twitch.tv/"):])
		case strings.HasPrefix(l, "kick.com/"):
			add("kick", l[len("kick.com/"):])
		case strings.HasPrefix(l, "twitch:"):
			add("twitch", l[len("twitch:"):])
		case strings.HasPrefix(l, "kick:"):
			add("kick", l[len("kick:"):])
		default:
			add("twitch", l)
			add("kick", l)
		}
	}
	return out
}
