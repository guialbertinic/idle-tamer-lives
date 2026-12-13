// Package update looks for a newer release of the program on GitHub and
// swaps the running .exe for it when the user asks.
//
// The repository is set at build time (-X main.updateRepo=owner/name, from
// the workflow); without it, as in local builds, there are no updates.
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	assetExe  = "IdleTamerLives.exe"
	assetHash = "IdleTamerLives.exe.sha256"
	maxExe    = 64 << 20
)

// Release is a published version that can replace this one.
type Release struct {
	Version string `json:"version"`
	Page    string `json:"page"`
	exeURL  string
	hashURL string
}

var client = &http.Client{Timeout: 60 * time.Second}

// Latest returns the newest published release when it is newer than
// current, or nil.
func Latest(ctx context.Context, repo, current string) (*Release, error) {
	if repo == "" || !isVersion(current) {
		return nil, nil
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/repos/"+repo+"/releases/latest", nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "IdleTamerLives/"+current)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github: %s", resp.Status)
	}
	var r struct {
		Tag    string `json:"tag_name"`
		Page   string `json:"html_url"`
		Draft  bool   `json:"draft"`
		Pre    bool   `json:"prerelease"`
		Assets []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&r); err != nil {
		return nil, err
	}
	v := strings.TrimPrefix(r.Tag, "v")
	if r.Draft || r.Pre || !isVersion(v) || !Newer(v, current) {
		return nil, nil
	}
	rel := &Release{Version: v, Page: r.Page}
	for _, a := range r.Assets {
		switch a.Name {
		case assetExe:
			rel.exeURL = a.URL
		case assetHash:
			rel.hashURL = a.URL
		}
	}
	if rel.exeURL == "" || rel.hashURL == "" {
		return nil, nil
	}
	return rel, nil
}

// Install downloads the release, checks it against its SHA-256 and puts it
// in place of the running .exe (which Windows lets us rename, not
// overwrite). It returns the path to start; the old file is removed by
// CleanOld on the next start.
func Install(ctx context.Context, rel *Release) (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	self, _ = filepath.EvalSymlinks(self)
	want, err := fetchHash(ctx, rel.hashURL)
	if err != nil {
		return "", err
	}
	tmp := self + ".new"
	if err := download(ctx, rel.exeURL, tmp, want); err != nil {
		os.Remove(tmp)
		return "", err
	}
	old := self + ".old"
	os.Remove(old)
	if err := os.Rename(self, old); err != nil {
		os.Remove(tmp)
		return "", fmt.Errorf("could not replace the program file: %w", err)
	}
	if err := os.Rename(tmp, self); err != nil {
		os.Rename(old, self)
		os.Remove(tmp)
		return "", err
	}
	return self, nil
}

// CleanOld removes the file left by the last update.
func CleanOld() {
	if self, err := os.Executable(); err == nil {
		os.Remove(self + ".old")
		os.Remove(self + ".new")
	}
}

func fetchHash(ctx context.Context, u string) (string, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("hash: %s", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1024))
	if err != nil {
		return "", err
	}
	f := strings.Fields(string(b))
	if len(f) == 0 || len(f[0]) != 64 {
		return "", errors.New("hash: bad file")
	}
	if _, err := hex.DecodeString(f[0]); err != nil {
		return "", errors.New("hash: bad file")
	}
	return strings.ToLower(f[0]), nil
}

func download(ctx context.Context, u, path, want string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download: %s", resp.Status)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, maxExe+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if n > maxExe {
		return errors.New("download: file too big")
	}
	if hex.EncodeToString(h.Sum(nil)) != want {
		return errors.New("download: the file does not match its SHA-256")
	}
	return nil
}

func parts(v string) ([3]int, bool) {
	var out [3]int
	v = strings.SplitN(v, "-", 2)[0]
	p := strings.Split(v, ".")
	if len(p) != 3 {
		return out, false
	}
	for i, s := range p {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

func isVersion(v string) bool { _, ok := parts(v); return ok }

// Newer tells whether version a comes after b (both like 1.2.3).
func Newer(a, b string) bool {
	pa, ok1 := parts(a)
	pb, ok2 := parts(b)
	if !ok1 || !ok2 {
		return false
	}
	for i := 0; i < 3; i++ {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return false
}
