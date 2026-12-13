package hls

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

const master = `#EXTM3U
#EXT-X-STREAM-INF:BANDWIDTH=8000000,RESOLUTION=1920x1080,CODECS="avc1.64002A,mp4a.40.2",VIDEO="chunked"
1080/index.m3u8
#EXT-X-STREAM-INF:BANDWIDTH=230000,RESOLUTION=284x160,CODECS="avc1.4D401F,mp4a.40.2",VIDEO="160p30"
https://cdn.example/160/index.m3u8
#EXT-X-STREAM-INF:BANDWIDTH=630000,RESOLUTION=640x360,CODECS="avc1.4D401F,mp4a.40.2",VIDEO="360p30"
360/index.m3u8
#EXT-X-STREAM-INF:BANDWIDTH=160000,CODECS="mp4a.40.2",VIDEO="audio_only"
audio/index.m3u8
`

func TestLowestVideo(t *testing.T) {
	u, q, err := lowestVideo("https://host/live/master.m3u8", master)
	if err != nil {
		t.Fatal(err)
	}
	if u != "https://cdn.example/160/index.m3u8" || q != "160p" {
		t.Fatalf("got %s %s", u, q)
	}
}

func TestParseMedia(t *testing.T) {
	pl := parseMedia("https://host/a/b/index.m3u8", `#EXTM3U
#EXT-X-TARGETDURATION:2
#EXT-X-MEDIA-SEQUENCE:100
#EXT-X-TWITCH-PREFETCH:https://host/p.ts
#EXTINF:2.000,live
s100.ts
#EXT-X-DISCONTINUITY
#EXTINF:1.500,
/abs/s101.ts
`)
	if pl.target != 2 || len(pl.segs) != 2 {
		t.Fatalf("bad playlist: %+v", pl)
	}
	if pl.segs[0].seq != 100 || pl.segs[0].uri != "https://host/a/b/s100.ts" {
		t.Fatalf("seg0 %+v", pl.segs[0])
	}
	if !pl.segs[1].disc || pl.segs[1].seq != 101 || pl.segs[1].uri != "https://host/abs/s101.ts" {
		t.Fatalf("seg1 %+v", pl.segs[1])
	}
}

func TestLocalPlaylist(t *testing.T) {
	s := &Stream{}
	for i := int64(1); i <= 7; i++ {
		s.push(segment{seq: i, dur: 2, disc: i == 3, data: []byte{byte(i)}}, 2)
	}
	pl, ok := s.Playlist()
	if !ok {
		t.Fatal("not ready")
	}
	if !strings.Contains(pl, "#EXT-X-MEDIA-SEQUENCE:3") || !strings.Contains(pl, "\n7.ts\n") {
		t.Fatalf("playlist:\n%s", pl)
	}
	if _, ok := s.Segment("2"); ok {
		t.Fatal("segment 2 should be gone")
	}
	if d, ok := s.Segment("7"); !ok || d[0] != 7 {
		t.Fatal("segment 7 missing")
	}
}

// TestLiveDownload downloads a real live for 30 s when ITL_TEST_MASTER is a
// master playlist URL (it is not run otherwise).
func TestLiveDownload(t *testing.T) {
	u := os.Getenv("ITL_TEST_MASTER")
	if u == "" {
		t.Skip("set ITL_TEST_MASTER to run")
	}
	s := &Stream{Master: func(context.Context) (string, error) { return u, nil }}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_ = s.Run(ctx)
	mb := float64(s.Counter.Bytes()) / 1e6
	t.Logf("quality %s, %.2f MB in 30 s = %.0f MB/h, healthy %v", s.Quality(), mb, mb*120, s.Healthy())
	if _, ok := s.Playlist(); !ok {
		t.Fatal("no segments")
	}
}
