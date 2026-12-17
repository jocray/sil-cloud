package api

import (
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jocray/sil-cloud/internal/location"
)

var proxyTransport = func() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DialContext = (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	t.MaxIdleConns = 64
	t.IdleConnTimeout = 60 * time.Second
	return t
}()

func openFile(abs string) (*os.File, error) { return os.Open(abs) }

func (a *API) proxyRedirect(w http.ResponseWriter, r *http.Request) {
	if _, err := a.m.View(r.PathValue("slug")); errors.Is(err, location.ErrNotFound) {
		proxyPage(w, http.StatusNotFound, "Локация не найдена",
			"Локации с таким slug нет в этом SIL Cloud.")
		return
	}
	slug := r.PathValue("slug")
	target := "/loc/" + slug + "/"
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	http.Redirect(w, r, target, http.StatusTemporaryRedirect)
}

func (a *API) proxy(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	target, ok := a.m.ProxyTarget(slug)
	if !ok {
		if _, err := a.m.View(slug); errors.Is(err, location.ErrNotFound) {
			proxyPage(w, http.StatusNotFound, "Локация не найдена",
				"Локации с таким slug нет в этом SIL Cloud.")
			return
		}
		proxyPage(w, http.StatusServiceUnavailable, "Локация остановлена",
			"Запустите «"+slug+"» в консоли SIL Cloud и обновите страницу.")
		return
	}
	prefix := "/loc/" + slug
	rp := &httputil.ReverseProxy{
		Transport:     proxyTransport,
		FlushInterval: 100 * time.Millisecond,
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(&url.URL{Scheme: "http", Host: target})
			p := strings.TrimPrefix(pr.In.URL.Path, prefix)
			if p == "" || p[0] != '/' {
				p = "/" + p
			}
			pr.Out.URL.Path = p
			pr.Out.URL.RawPath = ""
			pr.SetXForwarded()
			pr.Out.Header.Set("X-Forwarded-Prefix", prefix)
			pr.Out.Host = pr.In.Host
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log.Printf("[sil] proxy %s: %v", slug, err)
			proxyPage(w, http.StatusBadGateway, "Локация не отвечает",
				"Приложение не приняло соединение на своём порту. Загляните в логи локации.")
		},
	}
	rp.ServeHTTP(w, r)
}

func proxyPage(w http.ResponseWriter, status int, title, msg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	fmt.Fprintf(w, `<!doctype html>
<html lang="ru">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>%s — SIL CLOUD</title>
<style>
*{box-sizing:border-box}
body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;background:#050505;color:#ffffff;font-family:system-ui,-apple-system,"Segoe UI",Roboto,Arial,sans-serif}
.card{max-width:560px;margin:24px;padding:32px;background:#0d0d0f;border:1px solid rgba(255,255,255,0.1);border-radius:16px;text-align:center}
.badge{display:inline-block;padding:6px 14px;background:#ffffff;color:#050505;font-size:12px;font-weight:700;letter-spacing:.14em;border-radius:999px}
h1{margin:18px 0 10px;font-size:24px;color:#ffffff}
p{margin:0 0 22px;line-height:1.55;color:rgba(255,255,255,0.75)}
a{color:#ffffff}
</style>
</head>
<body>
<main class="card">
<div class="badge">SIL CLOUD</div>
<h1>%s</h1>
<p>%s</p>
<a href="/">← Открыть консоль</a>
</main>
</body>
</html>
`, title, title, msg)
}