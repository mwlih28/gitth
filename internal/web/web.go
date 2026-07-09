// Package web, derlenmiş tek dosyalık ön yüzü binary'ye gömer ve sunar.
package web

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed static
var files embed.FS

// Handler, gömülü statik dosyaları sunan bir http.Handler döner.
// Bilinmeyen yollar index.html'e düşürülür (istemci tarafı yönlendirme yok,
// ama tek sayfa uygulaması kök dışında da açılabilsin diye güvenli varsayılan).
func Handler() http.Handler {
	sub, err := fs.Sub(files, "static")
	if err != nil {
		panic(err)
	}
	fileServer := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Güvenlik başlıkları: panel gömülü çalıştığından çerçevelemeye kapalı.
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if _, err := fs.Stat(sub, trimSlash(r.URL.Path)); err != nil && r.URL.Path != "/" {
			r.URL.Path = "/"
		}
		fileServer.ServeHTTP(w, r)
	})
}

func trimSlash(p string) string {
	if len(p) > 0 && p[0] == '/' {
		p = p[1:]
	}
	if p == "" {
		return "index.html"
	}
	return p
}
