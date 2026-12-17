package api

import (
	"io/fs"
	"net/http"
	"strings"

	"github.com/jocray/sil-cloud/internal/cluster"
	"github.com/jocray/sil-cloud/internal/config"
	"github.com/jocray/sil-cloud/internal/manager"
	"github.com/jocray/sil-cloud/internal/notify"
)

// Extensions — подсистемы, подключаемые поверх базового локального API.
type Extensions struct {
	Settings *config.SettingsStore
	Cluster  *cluster.Manager
	Notify   *notify.Service
}

// gateway — шлюз консоли: локальные endpoints настроек/кластера + маршрутизация
// запросов на удалённый узел по X-SIL-Node / ?node=. Базовый api.New не изменяется.
type gateway struct {
	a    *API
	ex   Extensions
	base http.Handler
}

// NewWithExtensions собирает корневой обработчик демона с кластером и интеграциями.
func NewWithExtensions(m *manager.Manager, cfg config.Daemon, static fs.FS, ex Extensions) http.Handler {
	a := &API{m: m, cfg: cfg, static: static}
	g := &gateway{a: a, ex: ex, base: New(m, cfg, static)}
	mux := http.NewServeMux()
	// Эти endpoints всегда локальные: настройки и сводка кластера не проксируются.
	mux.HandleFunc("GET /api/settings", a.auth(g.settingsGet, true))
	mux.HandleFunc("PUT /api/settings", a.auth(g.settingsPut, true))
	mux.HandleFunc("POST /api/settings/test-notify", a.auth(g.testNotify, true))
	mux.HandleFunc("POST /api/nodes/test", a.auth(g.nodeTest, true))
	mux.HandleFunc("GET /api/cluster", a.auth(g.clusterSummary, true))
	mux.HandleFunc("/", g.route)
	return securityHeaders(mux)
}

func (g *gateway) route(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	isLoc := strings.HasPrefix(path, "/loc/")
	isAPI := strings.HasPrefix(path, "/api/")
	if isLoc {
		if q := r.URL.Query().Get("node"); q != "" {
			g.pinNode(w, path, q)
		}
	}
	id := nodeID(r)
	if id != "" && id != cluster.LocalID && g.ex.Cluster != nil && (isAPI || isLoc) {
		// Сначала локальная авторизация консоли, затем проксирование с токеном узла.
		g.a.auth(func(w http.ResponseWriter, r *http.Request) {
			g.ex.Cluster.Proxy(w, r, id)
		}, isAPI)(w, r)
		return
	}
	g.base.ServeHTTP(w, r)
}

// nodeID: заголовок -> query -> cookie, привязанная к /loc/<slug>/.
// Cookie нужна, чтобы относительные ссылки внутри удалённого приложения
// продолжали идти на тот же узел после редиректов и навигации.
func nodeID(r *http.Request) string {
	if v := strings.TrimSpace(r.Header.Get("X-SIL-Node")); v != "" {
		return v
	}
	if v := strings.TrimSpace(r.URL.Query().Get("node")); v != "" {
		return v
	}
	if strings.HasPrefix(r.URL.Path, "/loc/") {
		if slug := slugFromLoc(r.URL.Path); slug != "" {
			if c, err := r.Cookie("sil_node_" + slug); err == nil && c.Value != "" {
				return c.Value
			}
		}
	}
	return ""
}

func slugFromLoc(path string) string {
	rest := strings.TrimPrefix(path, "/loc/")
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		rest = rest[:i]
	}
	return rest
}

func (g *gateway) pinNode(w http.ResponseWriter, path, id string) {
	slug := slugFromLoc(path)
	if slug == "" {
		return
	}
	c := &http.Cookie{
		Name:     "sil_node_" + slug,
		Value:    id,
		Path:     "/loc/" + slug + "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}
	if id == "" || id == cluster.LocalID {
		c.Value = ""
		c.MaxAge = -1
	}
	http.SetCookie(w, c)
}

// ---------- настройки ----------

func (g *gateway) settingsGet(w http.ResponseWriter, r *http.Request) {
	if g.ex.Settings == nil {
		writeErr(w, http.StatusServiceUnavailable, "хранилище настроек не инициализировано")
		return
	}
	writeJSON(w, http.StatusOK, g.ex.Settings.View())
}

func (g *gateway) settingsPut(w http.ResponseWriter, r *http.Request) {
	if g.ex.Settings == nil {
		writeErr(w, http.StatusServiceUnavailable, "хранилище настроек не инициализировано")
		return
	}
	var in config.SettingsInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := g.ex.Settings.Apply(in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if g.ex.Cluster != nil {
		go g.ex.Cluster.Refresh() // опрос новых узлов сразу, не задерживая ответ
	}
	g.a.m.Emit("", "update", "настройки кластера и интеграций обновлены")
	writeJSON(w, http.StatusOK, g.ex.Settings.View())
}

func (g *gateway) nodeTest(w http.ResponseWriter, r *http.Request) {
	if g.ex.Cluster == nil {
		writeErr(w, http.StatusServiceUnavailable, "менеджер кластера не инициализирован")
		return
	}
	var body struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		URL   string `json:"url"`
		Token string `json:"token"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if g.ex.Settings != nil && body.ID != "" {
		if saved, ok := g.ex.Settings.Get().NodeByID(body.ID); ok {
			if body.URL == "" {
				body.URL = saved.URL
			}
			if body.Token == "" {
				body.Token = saved.Token
			}
		}
	}
	sv, err := g.ex.Cluster.Test(body.URL, body.Token)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	g.ex.Cluster.Refresh()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": sv})
}

func (g *gateway) testNotify(w http.ResponseWriter, r *http.Request) {
	if g.ex.Notify == nil {
		writeErr(w, http.StatusServiceUnavailable, "подсистема уведомлений не инициализирована")
		return
	}
	writeJSON(w, http.StatusOK, g.ex.Notify.Test())
}

func (g *gateway) clusterSummary(w http.ResponseWriter, r *http.Request) {
	if g.ex.Cluster == nil {
		writeErr(w, http.StatusServiceUnavailable, "менеджер кластера не инициализирован")
		return
	}
	writeJSON(w, http.StatusOK, g.ex.Cluster.Summary())
}
