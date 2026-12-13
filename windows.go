package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"idle-tamer-lives/internal/store"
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

// runUI is the main window. Its page talks to the background program
// through this process, which adds the secret key to every request.
func runUI() {
	addr, key := os.Getenv("ITL_ADDR"), os.Getenv("ITL_KEY")
	if addr == "" || key == "" {
		os.Exit(2)
	}
	mux := uiHandler(addr, key)
	app := application.New(application.Options{
		Name:    "Idle Tamer Lives UI",
		Icon:    trayIcon("ok", 64),
		Logger:  quietLogger(),
		Assets:  application.AssetOptions{Handler: mux},
		Windows: application.WindowsOptions{WebviewUserDataPath: webviewDir("ui")},
	})
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            childTitle("Idle Tamer Lives"),
		Width:            480,
		Height:           780,
		MinWidth:         400,
		MinHeight:        520,
		URL:              "/",
		BackgroundColour: application.NewRGB(0x14, 0x16, 0x1a),
	})
	_ = app.Run()
}

// uiHandler serves the page and forwards /api and /hls to the background
// program with the key.
func uiHandler(addr, key string) http.Handler {
	target, _ := url.Parse("http://" + addr)
	proxy := httputil.NewSingleHostReverseProxy(target)
	base := proxy.Director
	proxy.Director = func(r *http.Request) {
		base(r)
		r.Host = addr
		r.Header.Set("X-Key", key)
	}
	sub, _ := fs.Sub(frontend, "frontend")
	files := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/hls/") {
			proxy.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		files.ServeHTTP(w, r)
	})
}

// runCard opens one deck card: the game with a browser profile of its own,
// so each card keeps its own login.
func runCard(id int, u string) {
	if id < 1 || id > 16 {
		os.Exit(2)
	}
	if !strings.HasPrefix(u, "https://") {
		u = store.GameURL
	}
	app := application.New(application.Options{
		Name:    "Idle Tamer Card " + strconv.Itoa(id),
		Icon:    trayIcon("ok", 64),
		Logger:  quietLogger(),
		Assets:  application.AssetOptions{Handler: emptyHandler{}},
		Windows: application.WindowsOptions{WebviewUserDataPath: webviewDir("card" + strconv.Itoa(id))},
	})
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     childTitle("Idle Tamer " + strconv.Itoa(id)),
		Width:     1280,
		Height:    820,
		MinWidth:  360,
		MinHeight: 480,
		URL:       u,
	})
	_ = app.Run()
}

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
      if (!/^\d+\|\S+$/.test(t) || t === last) return;
      last = t;
      window.chrome.webview.postMessage('itl-kick:' + t);
    } catch (e) {}
  }
  function auth(v){ if (v && /^Bearer\s+\d+\|/i.test(String(v))) send(v); }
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
  setInterval(function(){
    var m = document.cookie.match(/(?:^|;\s*)session_token=([^;]+)/);
    if (m) send(m[1]);
  }, 1000);
})();`

// runKickLogin shows Kick's own login page. The program never sees the
// password: it only keeps the session Kick gives after the login.
func runKickLogin() {
	addr, key := os.Getenv("ITL_ADDR"), os.Getenv("ITL_KEY")
	if addr == "" || key == "" {
		os.Exit(2)
	}
	dir, err := os.MkdirTemp("", "itl-kick-")
	if err != nil {
		os.Exit(1)
	}
	defer cleanDir(dir)

	var app *application.App
	var mu sync.Mutex
	tried := map[string]bool{}
	handle := func(_ application.Window, msg string, origin *application.OriginInfo) {
		if origin == nil || !origin.IsMainFrame {
			return
		}
		if o := strings.TrimSuffix(origin.Origin, "/"); o != "https://kick.com" && o != "https://www.kick.com" {
			return
		}
		tok, ok := strings.CutPrefix(msg, "itl-kick:")
		if !ok || len(tok) > 512 {
			return
		}
		mu.Lock()
		if tried[tok] {
			mu.Unlock()
			return
		}
		tried[tok] = true
		mu.Unlock()
		go func() {
			if sendKickToken(addr, key, tok) {
				app.Quit()
			}
		}()
	}
	app = application.New(application.Options{
		Name:              "Idle Tamer Kick Login",
		Icon:              trayIcon("ok", 64),
		Logger:            quietLogger(),
		Assets:            application.AssetOptions{Handler: emptyHandler{}},
		Windows:           application.WindowsOptions{WebviewUserDataPath: dir},
		RawMessageHandler: handle,
	})
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  childTitle("Kick - Idle Tamer Lives"),
		Width:  1100,
		Height: 800,
		HTML:   `<!doctype html><meta charset="utf-8"><script>location.replace("https://kick.com/")</script>`,
		JS:     kickCapture,
	})
	_ = app.Run()
}

func sendKickToken(addr, key, tok string) bool {
	body, _ := json.Marshal(map[string]string{"token": tok})
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+addr+"/api/kick/token", bytes.NewReader(body))
	req.Header.Set("X-Key", key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// cleanDir removes the login window's browser data once its processes end.
func cleanDir(dir string) {
	for i := 0; i < 20; i++ {
		if os.RemoveAll(dir) == nil {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
}
