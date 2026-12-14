package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"idle-tamer-lives/internal/store"
	"idle-tamer-lives/internal/winutil"
)

//go:embed all:frontend
var frontend embed.FS

func childTitle(fallback string) string {
	if t := os.Getenv("ITL_TITLE"); t != "" {
		return t
	}
	return fallback
}

func webviewDir(name string) string { return filepath.Join(store.Dir(), "webview", name) }

// uiStart is the page the main window opens on.
var uiStart = "/"

// runUI is the main window. Its page talks to the background program
// through this process, which adds the secret key to every request.
func runUI() {
	addr, key := os.Getenv("ITL_ADDR"), os.Getenv("ITL_KEY")
	if addr == "" || key == "" {
		os.Exit(2)
	}
	var win *application.WebviewWindow
	emb := newEmbedder(func() uintptr {
		if win == nil {
			return 0
		}
		return uintptr(win.NativeWindow())
	})
	mux := http.NewServeMux()
	mux.Handle("/ui/layout", emb)
	mux.Handle("/", uiHandler(addr, key))
	app := application.New(application.Options{
		Name:    "Idle Tamer Lives UI",
		Icon:    trayIcon("ok", 64),
		Logger:  quietLogger(),
		Assets:  application.AssetOptions{Handler: mux},
		Windows: application.WindowsOptions{WebviewUserDataPath: webviewDir("ui")},
	})
	size := loadWinSize()
	opts := application.WebviewWindowOptions{
		Title:            childTitle("Idle Tamer Lives"),
		Width:            size.W,
		Height:           size.H,
		MinWidth:         minW,
		MinHeight:        minH,
		URL:              uiStart,
		BackgroundColour: application.NewRGB(0x0c, 0x0f, 0x14),
	}
	if size.Max {
		opts.StartState = application.WindowStateMaximised
	}
	win = app.Window.NewWithOptions(opts)
	keepWinSize(win, size)
	win.RegisterHook(events.Common.WindowClosing, func(*application.WindowEvent) { emb.releaseAll() })
	_ = app.Run()
}

// uiHandler serves the page and forwards /api and /hls to the background
// program with the key.
func uiHandler(addr, key string) http.Handler {
	sub, _ := fs.Sub(frontend, "frontend")
	return uiHandlerFS(addr, key, sub)
}

func uiHandlerFS(addr, key string, sub fs.FS) http.Handler {
	target, _ := url.Parse("http://" + addr)
	proxy := httputil.NewSingleHostReverseProxy(target)
	base := proxy.Director
	proxy.Director = func(r *http.Request) {
		base(r)
		r.Host = addr
		r.Header.Set("X-Key", key)
	}
	files := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/hls/") {
			if r.Method == http.MethodPost {
				// A click may open a window (deck, Kick, browser): let it
				// come to the front instead of opening behind this one.
				winutil.AllowForeground()
			}
			proxy.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		files.ServeHTTP(w, r)
	})
}

// runCard opens one deck card: the game with a browser profile of its own,
// so each card keeps its own login.
func runCard(id int, u string, embed bool) {
	if id < 1 || id > 16 {
		os.Exit(2)
	}
	if !strings.HasPrefix(u, "https://") {
		u = store.GameURL
	}
	app := application.New(application.Options{
		Name:   "Idle Tamer Card " + strconv.Itoa(id),
		Icon:   trayIcon("ok", 64),
		Logger: quietLogger(),
		Assets: application.AssetOptions{Handler: emptyHandler{}},
		Windows: application.WindowsOptions{
			WebviewUserDataPath: webviewDir("card" + strconv.Itoa(id)),
			// Idle games keep running while hidden or behind other windows.
			AdditionalBrowserArgs: []string{
				"--disable-background-timer-throttling",
				"--disable-backgrounding-occluded-windows",
				"--disable-renderer-backgrounding",
			},
		},
	})
	title := childTitle("Idle Tamer " + strconv.Itoa(id))
	if !embed {
		go winutil.FocusWhenShown(title)
	}
	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Hidden:    embed, // the main window shows it inside
		Title:     title,
		Width:     1280,
		Height:    820,
		MinWidth:  360,
		MinHeight: 480,
		URL:       u,
	})
	if embed {
		go followEmbedder(win)
	}
	go syncSound(win, id)
	_ = app.Run()
}

// followEmbedder keeps the browser engine in step with what the main window
// does with this game: shown inside it, the game draws; hidden (another tab,
// another page, or the main window closed or minimized), it stops drawing
// like a minimized browser, while its timers and connection keep running.
func followEmbedder(win *application.WebviewWindow) {
	shown, first := false, true
	for {
		time.Sleep(250 * time.Millisecond)
		h := uintptr(win.NativeWindow())
		if h == 0 {
			continue
		}
		if now := winutil.OnScreen(h); now != shown || first {
			shown, first = now, false
			if now {
				win.Show()
			} else {
				win.Hide()
			}
			application.InvokeSync(func() { _ = setMemoryLow(win, !now) })
		}
	}
}

// syncSound asks the program every second whether this game's sound is off.
func syncSound(win *application.WebviewWindow, id int) {
	addr, key := os.Getenv("ITL_ADDR"), os.Getenv("ITL_KEY")
	if addr == "" {
		return
	}
	client := &http.Client{Timeout: 3 * time.Second}
	was := false
	for {
		time.Sleep(time.Second)
		req, _ := http.NewRequest("GET", "http://"+addr+"/api/deck/muted?id="+strconv.Itoa(id), nil)
		req.Header.Set("X-Key", key)
		res, err := client.Do(req)
		if err != nil {
			continue
		}
		var b struct{ Muted bool }
		err = json.NewDecoder(io.LimitReader(res.Body, 1024)).Decode(&b)
		res.Body.Close()
		if err != nil {
			continue
		}
		if b.Muted != was {
			var err error
			application.InvokeSync(func() { err = setMuted(win, b.Muted) })
			if err == nil {
				was = b.Muted
			}
		}
	}
}

// kickTokenRe accepts what a Kick session looks like (its format has
// changed over time); the program checks it with Kick before keeping it.
var kickTokenRe = regexp.MustCompile(`^[A-Za-z0-9_|.~-]{16,512}$`)

// kickCapture runs in every page of the Kick login window. It waits for
// the user to sign in on kick.com and sends the session to the program.
const kickCapture = `(function(){
  var h = location.hostname;
  if ((h !== 'kick.com' && h !== 'www.kick.com') || window.__itl) return;
  window.__itl = 1;
  var last = '';
  function send(t){
    try {
      t = decodeURIComponent(String(t)).replace(/^Bearer\s+/i, '').trim();
      if (!t || t.length > 512 || t === last) return;
      last = t;
      window.chrome.webview.postMessage('itl-kick:' + t);
    } catch (e) {}
  }
  function auth(v){ if (v && /^Bearer\s+\S{16,}/i.test(String(v))) send(v); }
  var f = window.fetch;
  if (f) window.fetch = function(i, o){
    try { var hd = (o && o.headers) || (i && i.headers);
      if (hd) auth(hd.get ? hd.get('authorization') : (hd.Authorization || hd.authorization)); } catch (e) {}
    return f.apply(this, arguments);
  };
  var sh = XMLHttpRequest.prototype.setRequestHeader;
  XMLHttpRequest.prototype.setRequestHeader = function(k, v){
    try { if (/^authorization$/i.test(k)) auth(v); } catch (e) {}
    return sh.apply(this, arguments);
  };
  var opened = false, tries = 0;
  // The login dialog blocks clicks outside it, so it only opens after the
  // user has answered Kick's cookie banner.
  function openLogin(){
    if (opened || tries++ > 300 || /(?:^|;\s*)session_token=/.test(document.cookie)) return;
    var b = document.querySelector('[data-testid="login"]');
    var all = document.querySelectorAll('button');
    for (var i = 0; i < all.length; i++) {
      var t = all[i].textContent.trim();
      if (/cookie/i.test(t) && all[i].offsetParent) return;
      if (!b && /^(log in|login|entrar|iniciar sesi[oó]n)$/i.test(t)) b = all[i];
    }
    if (b) { opened = true; b.click(); }
  }
  var dbg = '';
  setInterval(function(){
    if (window.__itlDebug) {
      var n = document.cookie.split(/;\s*/).map(function(c){ return c.split('=')[0]; }).sort().join(',');
      if (n !== dbg) { dbg = n; try { window.chrome.webview.postMessage('itl-dbg:' + n); } catch (e) {} }
    }
    var m = document.cookie.match(/(?:^|;\s*)session_token=([^;]+)/);
    if (m) send(m[1]); else openLogin();
  }, 1000);
})();`

// runKickLogin shows Kick's own login page. The program never sees the
// password: it only keeps the session Kick gives after the login.
func runKickLogin() {
	addr, key := os.Getenv("ITL_ADDR"), os.Getenv("ITL_KEY")
	if addr == "" || key == "" {
		os.Exit(2)
	}
	// The profile is kept between logins, so Kick sees the same device and
	// asks for fewer checks. Only its own session is cleared after a login.
	dir := webviewDir("kick")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		os.Exit(1)
	}

	var app *application.App
	var win *application.WebviewWindow
	var mu sync.Mutex
	tried := map[string]time.Time{}
	// offer sends a session to the program; a failed one is tried again
	// after a while (the program checks it with Kick before keeping it).
	offer := func(tok string) {
		if len(tok) > 512 || !kickTokenRe.MatchString(tok) {
			kickLog("session shape rejected: %s", tokenShape(tok))
			return
		}
		mu.Lock()
		if t, ok := tried[tok]; ok && time.Since(t) < 15*time.Second {
			mu.Unlock()
			return
		}
		tried[tok] = time.Now()
		mu.Unlock()
		go func() {
			ok, why := sendKickToken(addr, key, tok)
			kickLog("session sent: ok=%v %s", ok, why)
			if ok {
				// Sign the window out (the kept session still works), so
				// "+ Kick" can add another account next time.
				win.ExecJS(kickSignOut)
				time.Sleep(700 * time.Millisecond)
				app.Quit()
			}
		}()
	}
	debug := os.Getenv("ITL_DEBUG_KICK") != ""
	handle := func(_ application.Window, msg string, origin *application.OriginInfo) {
		// On Windows the message comes only from the main page (frames have
		// their own channel), and Origin is the page's address.
		if origin == nil || !kickPage(origin.Origin) || !kickPage(origin.TopOrigin) {
			return
		}
		if tok, ok := strings.CutPrefix(msg, "itl-kick:"); ok {
			offer(tok)
		} else if names, ok := strings.CutPrefix(msg, "itl-dbg:"); ok && debug {
			_ = os.WriteFile(filepath.Join(os.TempDir(), "itl-kick-debug.txt"), []byte(names+"\n"), 0o600)
		}
	}
	js := kickCapture
	if debug {
		js = "window.__itlDebug=1;" + js
	}
	app = application.New(application.Options{
		Name:              "Idle Tamer Kick Login",
		Icon:              trayIcon("ok", 64),
		Logger:            quietLogger(),
		Assets:            application.AssetOptions{Handler: emptyHandler{}},
		Windows:           application.WindowsOptions{WebviewUserDataPath: dir},
		RawMessageHandler: handle,
	})
	title := childTitle("Kick - Idle Tamer Lives")
	go winutil.FocusWhenShown(title)
	win = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  title,
		Width:  1100,
		Height: 800,
		HTML:   `<!doctype html><meta charset="utf-8"><script>location.replace("https://kick.com/")</script>`,
		JS:     js,
	})
	_ = app.Run()
}

// kickPage tells whether a page address is on kick.com.
func kickPage(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && (u.Host == "kick.com" || u.Host == "www.kick.com")
}

// kickSignOut removes the session cookies the page can reach.
const kickSignOut = `(function(){
  ['session_token','kick_session','XSRF-TOKEN'].forEach(function(n){
    ['', '; domain=.kick.com', '; domain=kick.com'].forEach(function(d){
      document.cookie = n + '=; Max-Age=0; path=/' + d;
    });
  });
})();`

func sendKickToken(addr, key, tok string) (bool, string) {
	body, _ := json.Marshal(map[string]string{"token": tok})
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+addr+"/api/kick/token", bytes.NewReader(body))
	req.Header.Set("X-Key", key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false, err.Error()
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
	return resp.StatusCode == http.StatusOK, strconv.Itoa(resp.StatusCode) + " " + strings.TrimSpace(string(b))
}

// kickLog writes what the login window did when ITL_DEBUG_KICK is set; it
// never writes the session itself.
func kickLog(format string, a ...any) {
	if os.Getenv("ITL_DEBUG_KICK") == "" {
		return
	}
	f, err := os.OpenFile(filepath.Join(os.TempDir(), "itl-kick-log.txt"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, time.Now().Format("15:04:05 ")+format+"\n", a...)
}

// tokenShape describes a session without showing it: digits become 9,
// letters a, the rest stays.
func tokenShape(t string) string {
	var b strings.Builder
	for _, r := range t {
		switch {
		case r >= '0' && r <= '9':
			b.WriteByte('9')
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
			b.WriteByte('a')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
