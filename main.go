// Idle Tamer Lives: watches the partners' lives on Twitch and Kick with
// several accounts and keeps a deck of Idle Tamer logins.
//
// One background process (this one) downloads the lives and owns the tray
// icon. Every window (the main screen, each deck card, the Kick login) is
// a child process of the same .exe, so a closed window gives all of its
// memory back to Windows.
package main

import (
	"context"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"idle-tamer-lives/internal/api"
	"idle-tamer-lives/internal/engine"
	"idle-tamer-lives/internal/store"
	"idle-tamer-lives/internal/winutil"
)

var version = "dev"

// updateRepo is the GitHub repository updates come from, set by the release
// workflow (-X main.updateRepo=owner/name). Local builds have none.
var updateRepo = ""

// devUI is set only in development builds (devserve.go).
var devUI func(addr, key string)

func arg(name string) (string, bool) {
	for i, a := range os.Args[1:] {
		if a == name {
			if i+2 < len(os.Args) {
				return os.Args[i+2], true
			}
			return "", true
		}
	}
	return "", false
}

func quietLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func main() {
	engine.Version = version
	engine.UpdateRepo = updateRepo
	if _, ok := arg("--ui"); ok {
		runUI()
		return
	}
	if id, ok := arg("--card"); ok {
		n, _ := strconv.Atoi(id)
		u, _ := arg("--url")
		_, embed := arg("--embed")
		runCard(n, u, embed)
		return
	}
	if _, ok := arg("--kick-login"); ok {
		runKickLogin()
		return
	}
	runMain()
}

func runMain() {
	// After an update: wait for the old version to close before taking
	// its place (only one copy runs at a time).
	if pid, ok := arg("--wait-pid"); ok {
		if n, err := strconv.Atoi(pid); err == nil {
			winutil.WaitExit(n, 30*time.Second)
		}
	}
	st, err := store.Open()
	if err != nil {
		os.Exit(1)
	}
	e := engine.New(st)
	engine.ProfileDir = func(id int) string { return webviewDir("card" + strconv.Itoa(id)) }
	srv := &api.Server{E: e, Key: api.NewKey()}
	if err := srv.Start(); err != nil {
		os.Exit(1)
	}
	engine.ChildEnv = []string{"ITL_ADDR=" + srv.Addr, "ITL_KEY=" + srv.Key, "ITL_LANG=" + st.Config().Lang}
	if devUI != nil {
		devUI(srv.Addr, srv.Key)
	}

	app := application.New(application.Options{
		Name:     "Idle Tamer Lives",
		Icon:     trayIcon("ok", 64),
		Logger:   quietLogger(),
		LogLevel: slog.LevelError,
		Assets:   application.AssetOptions{Handler: emptyHandler{}},
		Windows:  application.WindowsOptions{DisableQuitOnLastWindowClosed: true},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               "idle-tamer-lives",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) { e.OpenUI() },
		},
	})
	e.OpenURL = func(u string) { _ = app.Browser.OpenURL(u) }
	engine.SetAutostart = func(on bool) error {
		if on {
			return app.Autostart.EnableWithOptions(application.AutostartOptions{Identifier: "IdleTamerLives", Arguments: []string{"--tray"}})
		}
		return app.Autostart.Disable()
	}

	ctx, cancel := context.WithCancel(context.Background())
	quit := func() {
		e.CloseChildren()
		cancel()
		app.Quit()
	}
	srv.Quit = quit
	engine.Restart = func(path string, withUI bool) {
		args := []string{"--wait-pid", strconv.Itoa(os.Getpid())}
		if !withUI {
			args = append(args, "--tray")
		}
		if err := exec.Command(path, args...).Start(); err != nil {
			return
		}
		quit()
	}

	tray := app.SystemTray.New()
	var trayMu sync.Mutex
	shown := ""
	updateTray := func() {
		status := e.Status()
		trayMu.Lock()
		defer trayMu.Unlock()
		if status == shown {
			return
		}
		shown = status
		lang := pickLang(st.Config().Lang)
		application.InvokeAsync(func() {
			tray.SetIcon(trayIcon(status, 32))
			tray.SetTooltip("Idle Tamer Lives - " + trayText(lang, "status."+status))
		})
	}
	lang := pickLang(st.Config().Lang)
	menu := app.NewMenu()
	menu.Add(trayText(lang, "open")).OnClick(func(*application.Context) { e.OpenUI() })
	menu.AddSeparator()
	menu.Add(trayText(lang, "quit")).OnClick(func(*application.Context) { quit() })
	tray.SetMenu(menu)
	tray.OnClick(func() { e.OpenUI() })
	tray.SetIcon(trayIcon("login", 32))
	tray.SetTooltip("Idle Tamer Lives")
	e.OnChange = updateTray

	go e.Run(ctx)
	if _, autostarted := arg("--tray"); !autostarted {
		go e.OpenUI()
	}
	_ = app.Run()
	cancel()
	e.CloseChildren()
}
