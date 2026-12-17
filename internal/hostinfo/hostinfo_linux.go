//go:build linux

package hostinfo

import (
	"os"
	"strconv"
	"strings"
	"syscall"
)

// enrich заполняет метрики Linux/Android. Порядок фолбэков важен для Termux:
// /proc может быть частично закрыт, но syscall.Sysinfo работает всегда.
func enrich(i *Info) {
	i.Kernel = kernelRelease()

	var si syscall.Sysinfo_t
	if err := syscall.Sysinfo(&si); err == nil {
		unit := uint64(si.Unit)
		if unit == 0 {
			unit = 1
		}
		i.RAMTotalMB = si.Totalram * unit / (1024 * 1024)
		i.RAMAvailableMB = (si.Freeram + si.Bufferram) * unit / (1024 * 1024)
		if si.Uptime > 0 {
			i.UptimeSec = uint64(si.Uptime)
		}
		const loadScale = 65536.0 // SI_LOAD_SHIFT = 16
		i.Load1 = float64(si.Loads[0]) / loadScale
		i.Load5 = float64(si.Loads[1]) / loadScale
		i.Load15 = float64(si.Loads[2]) / loadScale
	}

	// /proc/meminfo точнее (MemAvailable учитывает reclaimable-кэш).
	if b, err := os.ReadFile("/proc/meminfo"); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			f := strings.Fields(line)
			if len(f) < 2 {
				continue
			}
			v, err := strconv.ParseUint(f[1], 10, 64)
			if err != nil {
				continue
			}
			switch f[0] {
			case "MemTotal:":
				i.RAMTotalMB = v / 1024
			case "MemAvailable:":
				i.RAMAvailableMB = v / 1024
			}
		}
	}

	if b, err := os.ReadFile("/proc/uptime"); err == nil {
		f := strings.Fields(string(b))
		if len(f) > 0 {
			if sec, err := strconv.ParseFloat(f[0], 64); err == nil && sec > 0 {
				i.UptimeSec = uint64(sec)
			}
		}
	}

	if model := cpuModel(); model != "" {
		i.CPUModel = model
	}
}

func kernelRelease() string {
	var u syscall.Utsname
	if err := syscall.Uname(&u); err != nil {
		return "unknown"
	}
	s := utsToString(u.Release[:])
	if s == "" {
		return "unknown"
	}
	return s
}

// utsToString: на amd64 поля Utsname — [65]int8, на arm64 — [65]uint8.
func utsToString[T int8 | uint8](a []T) string {
	b := make([]byte, 0, len(a))
	for _, c := range a {
		if c == 0 {
			break
		}
		b = append(b, byte(c))
	}
	return string(b)
}

func cpuModel() string {
	b, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "model name", "Hardware", "cpu model", "Model":
			if v := strings.TrimSpace(val); v != "" {
				return v
			}
		}
	}
	return ""
}
