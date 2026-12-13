package kick

import (
	"net"
	"time"

	http "github.com/bogdanfinn/fhttp"
	"github.com/bogdanfinn/fhttp/cookiejar"
	"github.com/bogdanfinn/fhttp/http2"
	tls "github.com/bogdanfinn/utls"
)

// newChromeClient is an HTTP/2 client that looks like Chrome to Kick's
// Cloudflare: Chrome's TLS hello and Chrome's HTTP/2 settings.
func newChromeClient() *http.Client {
	t := &http2.Transport{
		DialTLS: func(network, addr string, _ *tls.Config) (net.Conn, error) {
			raw, err := net.DialTimeout(network, addr, 15*time.Second)
			if err != nil {
				return nil, err
			}
			host, _, _ := net.SplitHostPort(addr)
			uc := tls.UClient(raw, &tls.Config{ServerName: host}, tls.HelloChrome_133, false, false, true)
			_ = uc.SetDeadline(time.Now().Add(15 * time.Second))
			if err := uc.Handshake(); err != nil {
				raw.Close()
				return nil, err
			}
			_ = uc.SetDeadline(time.Time{})
			return uc, nil
		},
		Settings: map[http2.SettingID]uint32{
			http2.SettingHeaderTableSize:   65536,
			http2.SettingEnablePush:        0,
			http2.SettingInitialWindowSize: 6291456,
			http2.SettingMaxHeaderListSize: 262144,
		},
		SettingsOrder: []http2.SettingID{
			http2.SettingHeaderTableSize,
			http2.SettingEnablePush,
			http2.SettingInitialWindowSize,
			http2.SettingMaxHeaderListSize,
		},
		PseudoHeaderOrder: []string{":method", ":authority", ":scheme", ":path"},
		ConnectionFlow:    15663105,
		HeaderPriority:    &http2.PriorityParam{StreamDep: 0, Exclusive: true, Weight: 255},
		IdleConnTimeout:   90 * time.Second,
		ReadIdleTimeout:   30 * time.Second,
	}
	jar, _ := cookiejar.New(nil)
	return &http.Client{Transport: t, Jar: jar, Timeout: 25 * time.Second}
}

// headerOrder is the order Chrome sends its headers in.
var headerOrder = []string{
	"accept", "accept-language", "authorization", "content-type", "origin", "referer",
	"user-agent", "x-client-token", "x-xsrf-token",
}
