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
	target := "/loc/" + r.PathValue("slug") + "/"
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	http.Redirect(w, r, target, http.StatusTemporaryRedirect)
}

// proxy: /loc/<slug>/path -> 127.0.0.1:<port>/path.
// Rewrite (Go 1.20+) сам корректно обрабатывает WebSocket-апгрейды;
// SetXForwarded проставляет X-Forwarded-For/Host/Proto, плюс X-Forwarded-Prefix.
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
	fmt.Fprintf(w, `<!DOCTYPE html><html lang="ru"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1"><title>%s — SIL Cloud</title>
<style>body{font-family:system-ui,sans-serif;display:flex;align-items:center;justify-content:center;
min-height:100vh;margin:0;background:#f4f6f4;color:#1b241d}
@media(prefers-color-scheme:dark){body{background:#0e1512;color:#e6efe9}.c{background:#15201b;border-color:#23342c}}
.c{max-width:420px;background:#fff;border:1px solid #dde5dd;border-radius:16px;padding:28px;text-align:center}
.b{display:inline-block;background:#107c10;color:#fff;font-size:11px;font-weight:700;padding:3px 10px;border-radius:999px}
h1{font-size:20px;margin:12px 0 8px}p{color:#5f6f63;font-size:14px;line-height:1.6;margin:0 0 16px}
a{color:#107c10;font-weight:600;text-decoration:none}</style></head>
<body><div class="c"><span class="b">SIL CLOUD</span><h1>%s</h1><p>%s</p>
<a href="/">← Открыть консоль</a></div></body></html>`, title, title, msg)
}