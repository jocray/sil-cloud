// Package cluster — менеджер удалённых узлов SIL Cloud: фоновый опрос /api/status,
// кэш состояния устройств, генерация событий node_offline/node_online,
// агрегированная сводка по кластеру и прозрачное проксирование запросов консоли.
package cluster

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/jocray/sil-cloud/internal/config"
	"github.com/jocray/sil-cloud/internal/manager"
)

const (
	// LocalID — зарезервированный идентификатор локального устройства.
	LocalID      = "local"
	pollInterval = 5 * time.Second
	pollTimeout  = 6 * time.Second
)

// NodeState — кэшированное состояние удалённого устройства.
type NodeState struct {
	ID        string              `json:"id"`
	Name      string              `json:"name"`
	URL       string              `json:"url"`
	HasToken  bool                `json:"has_token"`
	Online    bool                `json:"online"`
	Error     string              `json:"error,omitempty"`
	LatencyMS int64               `json:"latency_ms"`
	CheckedAt time.Time           `json:"checked_at"`
	Status    *manager.StatusView `json:"status,omitempty"`
}

// Totals — суммарные ресурсы онлайн-устройств кластера (включая локальный хост).
type Totals struct {
	Nodes          int     `json:"nodes"`
	Online         int     `json:"online"`
	RAMTotalMB     uint64  `json:"ram_total_mb"`
	RAMAvailableMB uint64  `json:"ram_available_mb"`
	RAMAllocatedMB uint64  `json:"ram_allocated_mb"`
	RAMUsedMB      uint64  `json:"ram_used_mb"`
	CPUTotal       int     `json:"cpu_total"`
	CPUAllocated   float64 `json:"cpu_allocated"`
	CPUUsed        float64 `json:"cpu_used"`
	Locations      int     `json:"locations"`
	Running        int     `json:"running"`
}

// Summary — ответ GET /api/cluster.
type Summary struct {
	LocalID string             `json:"local_id"`
	Local   manager.StatusView `json:"local"`
	Nodes   []NodeState        `json:"nodes"`
	Totals  Totals             `json:"totals"`
}

// Manager живёт рядом с manager.Manager и не берёт его блокировки надолго:
// сетевой опрос выполняется вне mu, под mu только замена кэша.
type Manager struct {
	mu        sync.Mutex
	settings  *config.SettingsStore
	local     *manager.Manager
	states    map[string]NodeState
	client    *http.Client
	transport *http.Transport
	closeCh   chan struct{}
	refreshCh chan struct{}
	wg        sync.WaitGroup
}

func New(st *config.SettingsStore, m *manager.Manager) *Manager {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DialContext = (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	t.MaxIdleConns = 32
	t.IdleConnTimeout = 60 * time.Second
	return &Manager{
		settings:  st,
		local:     m,
		states:    make(map[string]NodeState),
		transport: t,
		client:    &http.Client{Transport: t, Timeout: pollTimeout},
		closeCh:   make(chan struct{}),
		refreshCh: make(chan struct{}, 1),
	}
}

// Run поднимает фоновый опрос (каждые 5 секунд).
func (m *Manager) Run() {
	m.wg.Add(1)
	go m.loop()
}

// Close останавливает опрос и ждёт завершения текущей волны запросов.
func (m *Manager) Close() {
	select {
	case <-m.closeCh:
		return
	default:
	}
	close(m.closeCh)
	m.wg.Wait()
}

// Refresh — внеочередной опрос (после сохранения настроек/проверки связи).
func (m *Manager) Refresh() {
	select {
	case m.refreshCh <- struct{}{}:
	default:
	}
}

func (m *Manager) loop() {
	defer m.wg.Done()
	m.pollAll()
	t := time.NewTicker(pollInterval)
	defer t.Stop()
	for {
		select {
		case <-m.closeCh:
			return
		case <-t.C:
			m.pollAll()
		case <-m.refreshCh:
			m.pollAll()
		}
	}
}

func (m *Manager) pollAll() {
	nodes := m.settings.Get().Nodes
	if len(nodes) == 0 {
		m.mu.Lock()
		m.states = make(map[string]NodeState)
		m.mu.Unlock()
		return
	}
	results := make([]NodeState, len(nodes))
	var wg sync.WaitGroup
	for i, n := range nodes {
		wg.Add(1)
		go func(i int, n config.Node) {
			defer wg.Done()
			st := NodeState{
				ID:        n.ID,
				Name:      n.Name,
				URL:       n.URL,
				HasToken:  n.Token != "",
				CheckedAt: time.Now().UTC(),
			}
			start := time.Now()
			sv, err := FetchStatus(m.client, n.URL, n.Token)
			st.LatencyMS = time.Since(start).Milliseconds()
			if err != nil {
				st.Error = err.Error()
			} else {
				st.Online = true
				st.Status = &sv
			}
			results[i] = st
		}(i, n)
	}
	wg.Wait()

	type note struct{ kind, msg string }
	var notes []note
	m.mu.Lock()
	next := make(map[string]NodeState, len(results))
	for _, st := range results {
		prev, known := m.states[st.ID]
		switch {
		case known && prev.Online && !st.Online:
			notes = append(notes, note{"node_offline", "узел «" + st.Name + "» недоступен: " + st.Error})
		case known && !prev.Online && st.Online:
			notes = append(notes, note{"node_online", "узел «" + st.Name + "» снова на связи"})
		}
		next[st.ID] = st
	}
	m.states = next
	m.mu.Unlock()

	// Публикуем вне своей блокировки: порядок захвата mu всегда cluster -> manager.
	for _, n := range notes {
		m.local.Emit("", n.kind, n.msg)
	}
}

// FetchStatus — один запрос /api/status к удалённому демону.
func FetchStatus(c *http.Client, base, token string) (manager.StatusView, error) {
	var sv manager.StatusView
	req, err := http.NewRequest("GET", strings.TrimRight(base, "/")+"/api/status", nil)
	if err != nil {
		return sv, err
	}
	req.Header.Set("Accept", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.Do(req)
	if err != nil {
		return sv, fmt.Errorf("нет связи: %s", shortErr(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return sv, fmt.Errorf("HTTP %s (проверьте токен узла)", resp.Status)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&sv); err != nil {
		return sv, fmt.Errorf("некорректный ответ /api/status: %v", err)
	}
	return sv, nil
}

func shortErr(err error) string {
	s := err.Error()
	if u, ok := err.(*url.Error); ok && u.Err != nil {
		s = u.Err.Error()
	}
	if len(s) > 160 {
		s = s[:160] + "…"
	}
	return s
}

// Test — разовая проверка связи из модалки настроек.
func (m *Manager) Test(rawURL, token string) (manager.StatusView, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return manager.StatusView{}, fmt.Errorf("не задан URL узла")
	}
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		rawURL = "http://" + rawURL
	}
	return FetchStatus(m.client, rawURL, token)
}

// Node возвращает актуальную конфигурацию узла (URL+токен) из настроек.
func (m *Manager) Node(id string) (config.Node, bool) {
	return m.settings.Get().NodeByID(id)
}

// States — снимок кэша в порядке настроек.
func (m *Manager) States() []NodeState {
	nodes := m.settings.Get().Nodes
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]NodeState, 0, len(nodes))
	for _, n := range nodes {
		if st, ok := m.states[n.ID]; ok {
			out = append(out, st)
			continue
		}
		out = append(out, NodeState{ID: n.ID, Name: n.Name, URL: n.URL, HasToken: n.Token != ""})
	}
	return out
}

// Summary — локальный узел + все удалённые + суммарные ресурсы онлайн-устройств.
func (m *Manager) Summary() Summary {
	local := m.local.Status()
	states := m.States()
	s := Summary{LocalID: LocalID, Local: local, Nodes: states}
	t := Totals{
		Nodes:          len(states) + 1,
		Online:         1,
		RAMTotalMB:     local.Host.RAMTotalMB,
		RAMAvailableMB: local.Host.RAMAvailableMB,
		RAMAllocatedMB: uint64(local.Alloc.RAMAllocatedMB),
		RAMUsedMB:      local.Alloc.RAMUsedMB,
		CPUTotal:       local.Host.CPUs,
		CPUAllocated:   local.Alloc.CPUAllocated,
		CPUUsed:        local.Alloc.CPUUsed,
		Locations:      local.Locations,
		Running:        local.Running,
	}
	for _, st := range states {
		if !st.Online || st.Status == nil {
			continue
		}
		t.Online++
		t.RAMTotalMB += st.Status.Host.RAMTotalMB
		t.RAMAvailableMB += st.Status.Host.RAMAvailableMB
		t.RAMAllocatedMB += uint64(st.Status.Alloc.RAMAllocatedMB)
		t.RAMUsedMB += st.Status.Alloc.RAMUsedMB
		t.CPUTotal += st.Status.Host.CPUs
		t.CPUAllocated += st.Status.Alloc.CPUAllocated
		t.CPUUsed += st.Status.Alloc.CPUUsed
		t.Locations += st.Status.Locations
		t.Running += st.Status.Running
	}
	s.Totals = t
	return s
}

// Proxy — прозрачная передача запроса удалённому узлу.
// Стриминг (логи, .zip, multipart, WebSocket) обеспечивается ReverseProxy+Rewrite.
// Из исходящего запроса убираются node-маршрутизация и локальные креды.
func (m *Manager) Proxy(w http.ResponseWriter, r *http.Request, id string) {
	n, ok := m.Node(id)
	if !ok {
		ProxyError(w, r, http.StatusNotFound, "узел не найден: "+id)
		return
	}
	target, err := url.Parse(n.URL)
	if err != nil || target.Host == "" {
		ProxyError(w, r, http.StatusInternalServerError, "некорректный URL узла «"+n.Name+"»")
		return
	}
	rp := &httputil.ReverseProxy{
		Transport:     m.transport,
		FlushInterval: 100 * time.Millisecond,
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.Out.Host = target.Host
			q := pr.Out.URL.Query()
			q.Del("node")
			pr.Out.URL.RawQuery = q.Encode()
			pr.Out.Header.Del("X-SIL-Node")
			pr.Out.Header.Del("Authorization")
			pr.Out.Header.Del("X-SIL-Token")
			if n.Token != "" {
				pr.Out.Header.Set("Authorization", "Bearer "+n.Token)
				pr.Out.Header.Set("X-SIL-Token", n.Token)
			}
			pr.SetXForwarded()
			pr.Out.Header.Set("X-SIL-Cluster", "1")
		},
		ErrorHandler: func(w http.ResponseWriter, req *http.Request, err error) {
			ProxyError(w, req, http.StatusBadGateway,
				"узел «"+n.Name+"» не отвечает: "+shortErr(err))
		},
	}
	rp.ServeHTTP(w, r)
}

// ProxyError — JSON для /api/* и человекочитаемая страница для /loc/*.
func ProxyError(w http.ResponseWriter, r *http.Request, status int, msg string) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	fmt.Fprintf(w, `<!DOCTYPE html><html lang="ru"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="color-scheme" content="dark"><title>SIL Cloud — узел</title>
<style>body{font-family:system-ui,sans-serif;display:flex;align-items:center;justify-content:center;
min-height:100vh;margin:0;background:#050505;color:#ffffff}
.c{max-width:440px;background:#0d0d0f;border:1px solid rgba(255,255,255,0.1);border-radius:18px;
padding:28px;text-align:center;box-shadow:0 24px 80px rgba(0,0,0,0.6)}
.b{display:inline-block;background:#ffffff;color:#050505;font-size:11px;font-weight:700;
padding:3px 10px;border-radius:999px;letter-spacing:.4px}
h1{font-size:19px;margin:12px 0 8px}p{color:#8e8e93;font-size:14px;line-height:1.6;margin:0 0 16px}
a{color:#ffffff;font-weight:600;text-decoration:none;border-bottom:1px solid rgba(255,255,255,0.28)}
a:hover{border-bottom-color:#ffffff}</style></head>
<body><div class="c"><span class="b">SIL CLOUD · КЛАСТЕР</span><h1>Узел недоступен</h1>
<p>%s</p><a href="/">← Открыть консоль</a></div></body></html>`, htmlEscape(msg))
}

func htmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(s)
}
