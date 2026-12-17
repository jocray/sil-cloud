// Package api — REST API, токен-аутентификация и раздача встроенной консоли.
//
// Карта пакета:
//
//	api.go       — роутинг, токен-аутентификация, хелперы ответов, status/events
//	locations.go — обработчики локаций: CRUD, действия, логи, файлы, снапшоты, демо
//	proxy.go     — reverse proxy /loc/<slug>/ к приложению локации
//	gateway.go   — шлюз кластера: настройки, интеграции, маршрутизация на узлы
package api

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"

	"github.com/jocray/sil-cloud/internal/config"
	"github.com/jocray/sil-cloud/internal/location"
	"github.com/jocray/sil-cloud/internal/manager"
)

type API struct {
	m      *manager.Manager
	cfg    config.Daemon
	static fs.FS
}

// New собирает корневой HTTP-обработчик: /api/, /loc/ и статика консоли.
func New(m *manager.Manager, cfg config.Daemon, static fs.FS) http.Handler {
	a := &API{m: m, cfg: cfg, static: static}
	mux := http.NewServeMux()

	apiRoute := func(method, pattern string, h http.HandlerFunc) {
		mux.HandleFunc(method+" "+pattern, a.auth(h, true))
	}
	apiRoute("GET", "/api/status", a.handleStatus)
	apiRoute("GET", "/api/events", a.handleEvents)
	apiRoute("GET", "/api/locations", a.handleList)
	apiRoute("POST", "/api/locations", a.handleCreate)
	apiRoute("GET", "/api/locations/{slug}", a.handleGet)
	apiRoute("PATCH", "/api/locations/{slug}", a.handleUpdate)
	apiRoute("DELETE", "/api/locations/{slug}", a.handleDelete)
	apiRoute("POST", "/api/locations/{slug}/start", a.handleStart)
	apiRoute("POST", "/api/locations/{slug}/stop", a.handleStop)
	apiRoute("POST", "/api/locations/{slug}/restart", a.handleRestart)
	apiRoute("GET", "/api/locations/{slug}/logs", a.handleLogs)
	apiRoute("GET", "/api/locations/{slug}/files", a.handleFiles)
	apiRoute("POST", "/api/locations/{slug}/files", a.handleUpload)
	apiRoute("GET", "/api/locations/{slug}/files/{name...}", a.handleDownload)
	apiRoute("PATCH", "/api/locations/{slug}/files/{name...}", a.handleFileExec)
	apiRoute("DELETE", "/api/locations/{slug}/files/{name...}", a.handleFileDelete)
	apiRoute("GET", "/api/locations/{slug}/export", a.handleExport)
	apiRoute("POST", "/api/import", a.handleImport)
	apiRoute("POST", "/api/demo", a.handleDemo)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, http.StatusNotFound, "неизвестный endpoint API")
	})

	// Прокси локаций регистрируем БЕЗ ограничения метода: внутрь локации должны
	// проходить POST-формы, PUT/PATCH/DELETE-запросы API, HEAD/OPTIONS
	// и WebSocket-апгрейды. Редирект /loc/<slug> -> /loc/<slug>/ отдаётся как 307,
	// поэтому метод и тело запроса сохраняются (см. proxyRedirect).
	mux.Handle("/loc/{slug}", a.auth(a.proxyRedirect, false))
	mux.Handle("/loc/{slug}/", a.auth(a.proxy, false))

	fileServer := http.FileServerFS(a.static)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		if r.URL.Path == "/" {
			w.Header().Set("Content-Security-Policy",
				"default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'")
		}
		fileServer.ServeHTTP(w, r)
	})
	return securityHeaders(mux)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

// auth: токен принимается из Authorization: Bearer, X-SIL-Token, ?token= или cookie.
// Cookie не HttpOnly сознательно: токен и так живёт в localStorage консоли,
// зато работает кнопка «Выйти» (очистка cookie из JS).
func (a *API) auth(next http.HandlerFunc, jsonMode bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if a.cfg.Token == "" {
			next(w, r)
			return
		}
		tok := r.Header.Get("X-SIL-Token")
		if tok == "" {
			if v, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
				tok = v
			}
		}
		if tok == "" {
			tok = r.URL.Query().Get("token")
		}
		if tok == "" {
			if c, err := r.Cookie("sil_token"); err == nil {
				tok = c.Value
			}
		}
		if subtle.ConstantTimeCompare([]byte(tok), []byte(a.cfg.Token)) != 1 {
			if jsonMode {
				writeErr(w, http.StatusUnauthorized, "требуется токен (Authorization: Bearer …)")
			} else {
				http.Error(w, "SIL Cloud: требуется токен. Откройте консоль и войдите.", http.StatusUnauthorized)
			}
			return
		}
		if c, err := r.Cookie("sil_token"); err != nil || c.Value != a.cfg.Token {
			http.SetCookie(w, &http.Cookie{
				Name:     "sil_token",
				Value:    a.cfg.Token,
				Path:     "/",
				SameSite: http.SameSiteLaxMode,
			})
		}
		next(w, r)
	}
}

// ---------- обработчики верхнего уровня ----------

func (a *API) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.m.Status())
}

func (a *API) handleEvents(w http.ResponseWriter, r *http.Request) {
	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	writeJSON(w, http.StatusOK, map[string]any{"events": a.m.Events(after)})
}

// ---------- вспомогательное ----------

func decodeJSON(w http.ResponseWriter, r *http.Request, out any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("некорректный JSON: %v", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func errStatus(err error) int {
	switch {
	case errors.Is(err, location.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, location.ErrExists), errors.Is(err, manager.ErrBusy):
		return http.StatusConflict
	case errors.Is(err, location.ErrInvalid), errors.Is(err, location.ErrBadPath):
		return http.StatusBadRequest
	case errors.Is(err, manager.ErrClosing):
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}

type countWriter struct {
	w io.Writer
	n int64
}

func (c *countWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}
