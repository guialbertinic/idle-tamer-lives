// Package hls downloads a live HLS stream in its lowest video quality, like a
// player would, and keeps the last few segments in memory so the window can
// play them from localhost without downloading the live twice.
package hls

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"idle-tamer-lives/internal/netmeter"
)

const keepSegments = 5

var ErrEnded = errors.New("live ended")

// UserAgent is the browser the program presents itself as.
const UserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

var Client = &http.Client{Timeout: 30 * time.Second}

type segment struct {
	seq  int64
	dur  float64
	disc bool
	data []byte
}

// Stream is one live being downloaded.
type Stream struct {
	// Master returns the master playlist URL; it is called again when the
	// playlist stops answering (an expired token, for example).
	Master  func(ctx context.Context) (string, error)
	Referer string
	Counter netmeter.Counter

	mu       sync.Mutex
	segs     []segment
	discSeq  int64
	initData []byte
	target   float64
	quality  string
	lastSeg  time.Time
	errText  string
}

func (s *Stream) Quality() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.quality
}

// Healthy reports whether a segment arrived recently.
func (s *Stream) Healthy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Since(s.lastSeg) < 30*time.Second
}

func (s *Stream) Err() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.errText
}

func (s *Stream) setErr(err error) {
	s.mu.Lock()
	if err == nil {
		s.errText = ""
	} else {
		s.errText = err.Error()
	}
	s.mu.Unlock()
}

func (s *Stream) get(ctx context.Context, u string, count bool) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "*/*")
	if s.Referer != "" {
		req.Header.Set("Referer", s.Referer)
		req.Header.Set("Origin", strings.TrimSuffix(s.Referer, "/"))
	}
	resp, err := Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var body io.Reader = resp.Body
	body = netmeter.Reader(body, &s.Counter)
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(body, 4096))
		return nil, httpError(resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(body, 32<<20))
}

type httpError int

func (e httpError) Error() string { return "HTTP " + strconv.Itoa(int(e)) }

// Run downloads the live until it ends or ctx is cancelled.
func (s *Stream) Run(ctx context.Context) error {
	failures := 0
	for ctx.Err() == nil {
		err := s.runOnce(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, ErrEnded) {
			s.setErr(err)
			return err
		}
		s.setErr(err)
		failures++
		if failures >= 6 {
			return fmt.Errorf("stream: %w", err)
		}
		if !sleep(ctx, time.Duration(failures*5)*time.Second) {
			return ctx.Err()
		}
	}
	return ctx.Err()
}

func (s *Stream) runOnce(ctx context.Context) error {
	master, err := s.Master(ctx)
	if err != nil {
		return err
	}
	body, err := s.get(ctx, master, true)
	if err != nil {
		if e, ok := err.(httpError); ok && e == 404 {
			return ErrEnded
		}
		return err
	}
	media, quality, err := lowestVideo(master, string(body))
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.quality = quality
	s.mu.Unlock()

	var lastSeq int64 = -1
	var mapURI string
	bad := 0
	for ctx.Err() == nil {
		body, err := s.get(ctx, media, true)
		if err != nil {
			bad++
			if bad >= 3 {
				return err
			}
			if !sleep(ctx, 2*time.Second) {
				return ctx.Err()
			}
			continue
		}
		bad = 0
		pl := parseMedia(media, string(body))
		if pl.mapURI != "" && pl.mapURI != mapURI {
			if data, err := s.get(ctx, pl.mapURI, true); err == nil {
				mapURI = pl.mapURI
				s.mu.Lock()
				s.initData = data
				s.mu.Unlock()
			}
		}
		news := pl.segs
		if lastSeq < 0 && len(news) > 2 {
			news = news[len(news)-2:] // start at the live edge, like a player
		}
		for _, sg := range news {
			if sg.seq <= lastSeq {
				continue
			}
			data, err := s.get(ctx, sg.uri, true)
			if err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				continue
			}
			lastSeq = sg.seq
			s.push(segment{seq: sg.seq, dur: sg.dur, disc: sg.disc, data: data}, pl.target)
		}
		if pl.ended {
			return ErrEnded
		}
		wait := time.Duration(pl.target * float64(time.Second) / 2)
		if wait < time.Second {
			wait = time.Second
		}
		if !sleep(ctx, wait) {
			return ctx.Err()
		}
	}
	return ctx.Err()
}

func (s *Stream) push(sg segment, target float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.target = target
	s.lastSeg = time.Now()
	s.errText = ""
	s.segs = append(s.segs, sg)
	for len(s.segs) > keepSegments {
		if s.segs[1].disc {
			s.discSeq++
		}
		s.segs[0].data = nil
		s.segs = s.segs[1:]
	}
}

// Playlist is the local playlist served to the window's player.
func (s *Stream) Playlist() (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.segs) < 2 {
		return "", false
	}
	var b strings.Builder
	b.WriteString("#EXTM3U\n#EXT-X-VERSION:6\n")
	fmt.Fprintf(&b, "#EXT-X-TARGETDURATION:%d\n", int(math.Ceil(math.Max(s.target, 1))))
	fmt.Fprintf(&b, "#EXT-X-MEDIA-SEQUENCE:%d\n", s.segs[0].seq)
	fmt.Fprintf(&b, "#EXT-X-DISCONTINUITY-SEQUENCE:%d\n", s.discSeq)
	if s.initData != nil {
		b.WriteString("#EXT-X-MAP:URI=\"init.mp4\"\n")
	}
	for i, sg := range s.segs {
		if sg.disc && i > 0 {
			b.WriteString("#EXT-X-DISCONTINUITY\n")
		}
		fmt.Fprintf(&b, "#EXTINF:%.3f,\n%d.ts\n", sg.dur, sg.seq)
	}
	return b.String(), true
}

// Segment returns a kept segment ("init" for the EXT-X-MAP data).
func (s *Stream) Segment(name string) ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if name == "init" {
		return s.initData, s.initData != nil
	}
	seq, err := strconv.ParseInt(name, 10, 64)
	if err != nil {
		return nil, false
	}
	for _, sg := range s.segs {
		if sg.seq == seq {
			return sg.data, true
		}
	}
	return nil, false
}

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func resolve(base, ref string) string {
	b, err := url.Parse(base)
	if err != nil {
		return ref
	}
	r, err := url.Parse(strings.TrimSpace(ref))
	if err != nil {
		return ref
	}
	return b.ResolveReference(r).String()
}

func attrs(line string) map[string]string {
	out := map[string]string{}
	i := strings.IndexByte(line, ':')
	if i < 0 {
		return out
	}
	rest := line[i+1:]
	for len(rest) > 0 {
		eq := strings.IndexByte(rest, '=')
		if eq < 0 {
			break
		}
		key := strings.TrimSpace(rest[:eq])
		rest = rest[eq+1:]
		var val string
		if strings.HasPrefix(rest, "\"") {
			end := strings.IndexByte(rest[1:], '"')
			if end < 0 {
				val, rest = rest[1:], ""
			} else {
				val, rest = rest[1:end+1], rest[end+2:]
			}
		} else {
			end := strings.IndexByte(rest, ',')
			if end < 0 {
				val, rest = rest, ""
			} else {
				val, rest = rest[:end], rest[end:]
			}
		}
		out[key] = val
		rest = strings.TrimPrefix(rest, ",")
	}
	return out
}

// lowestVideo picks the variant with the smallest picture that still has video.
func lowestVideo(base, master string) (string, string, error) {
	type variant struct {
		uri   string
		h, bw int
		name  string
	}
	var best *variant
	var pending map[string]string
	sc := bufio.NewScanner(strings.NewReader(master))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case strings.HasPrefix(line, "#EXT-X-STREAM-INF"):
			pending = attrs(line)
		case line == "" || strings.HasPrefix(line, "#"):
		case pending != nil:
			a := pending
			pending = nil
			res := a["RESOLUTION"]
			if res == "" || strings.Contains(strings.ToLower(a["VIDEO"]), "audio") {
				continue
			}
			h := 0
			if x := strings.IndexByte(res, 'x'); x >= 0 {
				h, _ = strconv.Atoi(res[x+1:])
			}
			bw, _ := strconv.Atoi(a["BANDWIDTH"])
			v := variant{uri: resolve(base, line), h: h, bw: bw, name: fmt.Sprintf("%dp", h)}
			if best == nil || v.h < best.h || (v.h == best.h && v.bw < best.bw) {
				best = &v
			}
		}
	}
	if best == nil {
		if strings.Contains(master, "#EXTINF") {
			return base, "", nil // already a media playlist
		}
		return "", "", errors.New("no video variant")
	}
	return best.uri, best.name, nil
}

type mediaSeg struct {
	seq  int64
	dur  float64
	disc bool
	uri  string
}

type mediaPlaylist struct {
	target float64
	segs   []mediaSeg
	mapURI string
	ended  bool
}

func parseMedia(base, text string) mediaPlaylist {
	var pl mediaPlaylist
	var seq int64
	var dur float64
	disc := false
	sc := bufio.NewScanner(strings.NewReader(text))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case strings.HasPrefix(line, "#EXT-X-TARGETDURATION:"):
			pl.target, _ = strconv.ParseFloat(line[len("#EXT-X-TARGETDURATION:"):], 64)
		case strings.HasPrefix(line, "#EXT-X-MEDIA-SEQUENCE:"):
			seq, _ = strconv.ParseInt(line[len("#EXT-X-MEDIA-SEQUENCE:"):], 10, 64)
		case strings.HasPrefix(line, "#EXT-X-MAP:"):
			if u := attrs(line)["URI"]; u != "" {
				pl.mapURI = resolve(base, u)
			}
		case strings.HasPrefix(line, "#EXTINF:"):
			v := line[len("#EXTINF:"):]
			if c := strings.IndexByte(v, ','); c >= 0 {
				v = v[:c]
			}
			dur, _ = strconv.ParseFloat(v, 64)
		case line == "#EXT-X-DISCONTINUITY":
			disc = true
		case line == "#EXT-X-ENDLIST":
			pl.ended = true
		case line == "" || strings.HasPrefix(line, "#"):
		default:
			pl.segs = append(pl.segs, mediaSeg{seq: seq, dur: dur, disc: disc, uri: resolve(base, line)})
			seq++
			dur, disc = 0, false
		}
	}
	if pl.target <= 0 {
		pl.target = 2
	}
	return pl
}
