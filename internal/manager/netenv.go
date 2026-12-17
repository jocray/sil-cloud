package manager

// Сеть и окружение: подбор свободных портов, адрес прокси,
// формирование ENV процессов и вспомогательные функции.

import (
	"errors"
	"fmt"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jocray/sil-cloud/internal/location"
)

// ProxyTarget — адрес работающей локации для reverse proxy.
func (m *Manager) ProxyTarget(slug string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[slug]
	if !ok || e.state != StateRunning || e.port == 0 {
		return "", false
	}
	return "127.0.0.1:" + strconv.Itoa(e.port), true
}

// portReservedLocked: порт занят другой локацией (по конфигурации или runtime).
func (m *Manager) portReservedLocked(port int, self string) bool {
	for slug, e := range m.entries {
		if slug == self {
			continue
		}
		if e.loc.Port == port || (e.state == StateRunning && e.port == port) {
			return true
		}
	}
	return false
}

// pickFreePortLocked ищет свободный порт от port-base до 65535.
func (m *Manager) pickFreePortLocked() (int, error) {
	for p := m.cfg.PortBase; p <= 65535; p++ {
		if m.portReservedLocked(p, "") {
			continue
		}
		if portFree(p) {
			return p, nil
		}
	}
	return 0, errors.New("нет свободных портов в диапазоне port-base..65535")
}

func portFree(port int) bool {
	ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
}

// buildEnv: базовое окружение демона (важно для Termux: PATH/LD_LIBRARY_PATH)
// → HOME/PWD изолированы в files/ → пользовательский env → системные SIL_*
// (системные всегда побеждают пользовательские).
func buildEnv(l location.Location, filesDir string, port int) []string {
	env := map[string]string{}
	for _, kv := range os.Environ() {
		k, v, _ := strings.Cut(kv, "=")
		env[k] = v
	}
	env["HOME"] = filesDir
	env["PWD"] = filesDir
	const termuxBin = "/data/data/com.termux/files/usr/bin"
	if st, err := os.Stat(termuxBin); err == nil && st.IsDir() {
		if !strings.Contains(env["PATH"], termuxBin) {
			env["PATH"] = termuxBin + ":" + env["PATH"]
		}
	}
	for k, v := range l.Env {
		env[k] = v
	}
	env["SIL_LOCATION_NAME"] = l.Name
	env["SIL_LOCATION_SLUG"] = l.Slug
	env["SIL_PORT"] = strconv.Itoa(port)
	env["SIL_MAX_RAM_MB"] = strconv.Itoa(l.MaxRAMMB)
	env["SIL_MAX_CPU"] = strconv.FormatFloat(l.MaxCPU, 'f', -1, 64)

	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, k+"="+env[k])
	}
	return out
}

// uniqueSlugLocked подбирает свободный slug: base, base-2, base-3, …
func (m *Manager) uniqueSlugLocked(base string) string {
	if len(base) > 28 {
		base = strings.Trim(base[:28], "-")
	}
	if _, ok := m.entries[base]; !ok {
		return base
	}
	for i := 2; i <= 99; i++ {
		cand := fmt.Sprintf("%s-%d", base, i)
		if _, ok := m.entries[cand]; !ok {
			return cand
		}
	}
	return fmt.Sprintf("%s-%d", base, time.Now().Unix()%100000)
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if bv, ok := b[k]; !ok || bv != v {
			return false
		}
	}
	return true
}

func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
