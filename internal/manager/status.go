package manager

// Снимки состояния для API и консоли: LocationView, Allocation, StatusView,
// а также инкрементальная выборка логов локации.

import (
	"fmt"
	"sort"
	"time"

	"github.com/jocray/sil-cloud/internal/config"
	"github.com/jocray/sil-cloud/internal/hostinfo"
	"github.com/jocray/sil-cloud/internal/location"
	"github.com/jocray/sil-cloud/internal/logbuf"
)

// LocationView — конфигурация локации + runtime-метрики для консоли/CLI.
type LocationView struct {
	location.Location
	State       string  `json:"state"`
	RuntimePort int     `json:"runtime_port"`
	RAMBytes    uint64  `json:"ram_bytes"`
	CPU         float64 `json:"cpu"`
	Procs       int     `json:"procs"`
	Restarts    int     `json:"restarts"`
	UptimeSec   int64   `json:"uptime_sec"`
	LastError   string  `json:"last_error"`
	URL         string  `json:"url"`
	LogSeq      int64   `json:"log_seq"`
}

// Allocation — суммарная нарезка ресурсов хоста по всем локациям.
type Allocation struct {
	RAMTotalMB     uint64  `json:"ram_total_mb"`
	RAMAllocatedMB int     `json:"ram_allocated_mb"`
	RAMUsedMB      uint64  `json:"ram_used_mb"`
	CPUTotal       int     `json:"cpu_total"`
	CPUAllocated   float64 `json:"cpu_allocated"`
	CPUUsed        float64 `json:"cpu_used"`
	OvercommitRAM  bool    `json:"overcommit_ram"`
	OvercommitCPU  bool    `json:"overcommit_cpu"`
}

// StatusView — ответ GET /api/status.
type StatusView struct {
	Version         string        `json:"version"`
	TokenRequired   bool          `json:"token_required"`
	Host            hostinfo.Info `json:"host"`
	Alloc           Allocation    `json:"alloc"`
	Locations       int           `json:"locations"`
	Running         int           `json:"running"`
	DaemonUptimeSec int64         `json:"daemon_uptime_sec"`
	StartedAt       time.Time     `json:"started_at"`
}

// Views — все локации, отсортированные по slug.
func (m *Manager) Views() []LocationView {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]LocationView, 0, len(m.entries))
	for _, e := range m.entries {
		out = append(out, m.viewLocked(e))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slug < out[j].Slug })
	return out
}

// View — снимок одной локации.
func (m *Manager) View(slug string) (LocationView, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[slug]
	if !ok {
		return LocationView{}, fmt.Errorf("%w: %s", location.ErrNotFound, slug)
	}
	return m.viewLocked(e), nil
}

func (m *Manager) viewLocked(e *Entry) LocationView {
	v := LocationView{
		Location:    e.loc,
		State:       e.state,
		RuntimePort: e.port,
		RAMBytes:    e.ramBytes,
		CPU:         e.cpu,
		Procs:       e.procs,
		Restarts:    e.restarts,
		LastError:   e.lastError,
		URL:         "/loc/" + e.loc.Slug + "/",
		LogSeq:      e.logs.LastSeq(),
	}
	if e.state == StateRunning {
		v.UptimeSec = int64(time.Since(e.startedAt).Seconds())
	}
	return v
}

// Status — метрики хоста (кэш 2с) и суммарная аллокация ресурсов.
func (m *Manager) Status() StatusView {
	m.mu.Lock()
	defer m.mu.Unlock()
	if time.Since(m.hostAt) > hostCacheTTL {
		m.host = hostinfo.Collect()
		m.hostAt = time.Now()
	}
	sv := StatusView{
		Version:         config.Version,
		TokenRequired:   m.cfg.Token != "",
		Host:            m.host,
		Locations:       len(m.entries),
		DaemonUptimeSec: int64(time.Since(m.startedAt).Seconds()),
		StartedAt:       m.startedAt.UTC(),
	}
	sv.Alloc.CPUTotal = m.host.CPUs
	sv.Alloc.RAMTotalMB = m.host.RAMTotalMB
	for _, e := range m.entries {
		sv.Alloc.RAMAllocatedMB += e.loc.MaxRAMMB
		sv.Alloc.CPUAllocated += e.loc.MaxCPU
		if e.state == StateRunning {
			sv.Running++
			sv.Alloc.RAMUsedMB += e.ramBytes >> 20
			sv.Alloc.CPUUsed += e.cpu
		}
	}
	sv.Alloc.OvercommitRAM = m.host.RAMTotalMB > 0 && uint64(sv.Alloc.RAMAllocatedMB) > m.host.RAMTotalMB
	sv.Alloc.OvercommitCPU = m.host.CPUs > 0 && sv.Alloc.CPUAllocated > float64(m.host.CPUs)
	return sv
}

// Logs — строки лога локации с seq > after, не более tail последних.
func (m *Manager) Logs(slug string, after int64, tail int) ([]logbuf.Line, int64, error) {
	m.mu.Lock()
	e, ok := m.entries[slug]
	m.mu.Unlock()
	if !ok {
		return nil, 0, fmt.Errorf("%w: %s", location.ErrNotFound, slug)
	}
	if tail <= 0 {
		tail = 300
	}
	if tail > logRingCap {
		tail = logRingCap
	}
	lines, last := e.logs.Tail(after, tail)
	return lines, last, nil
}
