package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"net/http"
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

// trayIcon draws the program's icon: a rounded square in the status
// colour with a white "play" triangle.
func trayIcon(status string, size int) []byte {
	col := map[string]color.NRGBA{
		"ok":    {0x2e, 0xa0, 0x43, 0xff}, // green: watching
		"login": {0xd4, 0x9a, 0x06, 0xff}, // amber: an account needs to sign in
		"idle":  {0x7a, 0x80, 0x88, 0xff}, // grey: nobody live
	}[status]
	if col.A == 0 {
		col = color.NRGBA{0x7a, 0x80, 0x88, 0xff}
	}
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	s := float64(size)
	r := s * 0.22
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			// rounded square coverage
			dx := math.Max(math.Max(r-px, px-(s-r)), 0)
			dy := math.Max(math.Max(r-py, py-(s-r)), 0)
			d := math.Hypot(dx, dy) - r
			a := clamp(0.5 - d)
			if a <= 0 {
				continue
			}
			c := col
			// play triangle
			tx, ty := (px-s*0.36)/(s*0.36), (py-s*0.5)/(s*0.3)
			if tx >= 0 && tx <= 1 && math.Abs(ty) <= 1-tx {
				c = color.NRGBA{0xff, 0xff, 0xff, 0xff}
			}
			c.A = uint8(float64(c.A) * a)
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func clamp(v float64) float64 { return math.Min(1, math.Max(0, v)) }

type emptyHandler struct{}

func (emptyHandler) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

// pickLang uses the saved language or, the first time, Windows' own.
func pickLang(saved string) string {
	if saved == "pt" || saved == "en" || saved == "es" {
		return saved
	}
	if v := os.Getenv("ITL_LANG"); v == "pt" || v == "en" || v == "es" {
		return v
	}
	langs, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err == nil && len(langs) > 0 {
		l := strings.ToLower(langs[0])
		switch {
		case strings.HasPrefix(l, "pt"):
			return "pt"
		case strings.HasPrefix(l, "es"):
			return "es"
		}
	}
	return "en"
}

var trayTexts = map[string]map[string]string{
	"pt": {"open": "Abrir", "quit": "Sair", "status.ok": "assistindo", "status.login": "falta entrar numa conta", "status.idle": "ninguém ao vivo"},
	"en": {"open": "Open", "quit": "Quit", "status.ok": "watching", "status.login": "an account needs to sign in", "status.idle": "nobody live"},
	"es": {"open": "Abrir", "quit": "Salir", "status.ok": "viendo", "status.login": "falta entrar en una cuenta", "status.idle": "nadie en vivo"},
}

func trayText(lang, key string) string {
	if t, ok := trayTexts[lang][key]; ok {
		return t
	}
	return trayTexts["en"][key]
}
