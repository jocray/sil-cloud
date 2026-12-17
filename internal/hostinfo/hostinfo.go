// Package hostinfo — реальные метрики хост-устройства с безопасными фолбэками.
package hostinfo

import (
	"os"
	"runtime"
	"strings"
)

// Info — снимок состояния хоста. Нулевые RAM означают «недоступно»
// (например, сборка не под Linux); UI в этом случае скрывает шкалы.
type Info struct {
	Hostname       string  `json:"hostname"`
	OS             string  `json:"os"`
	Arch           string  `json:"arch"`
	Kernel         string  `json:"kernel"`
	CPUModel       string  `json:"cpu_model"`
	CPUs           int     `json:"cpus"`
	RAMTotalMB     uint64  `json:"ram_total_mb"`
	RAMAvailableMB uint64  `json:"ram_available_mb"`
	UptimeSec      uint64  `json:"uptime_sec"`
	Load1          float64 `json:"load1"`
	Load5          float64 `json:"load5"`
	Load15         float64 `json:"load15"`
	Termux         bool    `json:"termux"`
	GoVersion      string  `json:"go_version"`
}

func Collect() Info {
	hn, _ := os.Hostname()
	if hn == "" {
		hn = "unknown"
	}
	i := Info{
		Hostname:  hn,
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
		Kernel:    "unknown",
		CPUModel:  "unknown",
		CPUs:      runtime.NumCPU(),
		GoVersion: runtime.Version(),
		Termux:    isTermux(),
	}
	enrich(&i)
	return i
}

func isTermux() bool {
	if os.Getenv("TERMUX_VERSION") != "" {
		return true
	}
	if strings.Contains(os.Getenv("PREFIX"), "com.termux") {
		return true
	}
	if st, err := os.Stat("/data/data/com.termux"); err == nil && st.IsDir() {
		return true
	}
	return false
}
