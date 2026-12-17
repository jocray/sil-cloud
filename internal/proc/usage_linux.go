//go:build linux

package proc

import (
	"os"
	"strconv"
	"strings"
)

// Usage — снимок потребления группы.
func (p *Process) Usage() Usage { return GroupUsage(p.pgid) }

// GroupUsage сканирует /proc и агрегирует всех членов группы pgid.
// Поиск по pgid (а не по дереву ppid от лидера) переживает смерть лидера-шелла
// и видит детей, переподчинённых init. Зомби (state Z) пропускаются:
// они не потребляют RAM/CPU и пожинаются своим родителем/init.
func GroupUsage(pgid int) Usage {
	var u Usage
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return u
	}
	pageSize := uint64(os.Getpagesize())

	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid <= 0 {
			continue
		}
		base := "/proc/" + e.Name()

		statB, err := os.ReadFile(base + "/stat")
		if err != nil {
			continue // процесс исчез или закрыт правами (Android) — пропускаем
		}
		s := string(statB)
		// comm может содержать пробелы и скобки — режем по последней ')'.
		idx := strings.LastIndexByte(s, ')')
		if idx < 0 || idx+1 >= len(s) {
			continue
		}
		f := strings.Fields(s[idx+1:])
		// f[0]=state(3) f[1]=ppid(4) f[2]=pgrp(5) ... f[11]=utime(14) f[12]=stime(15)
		if len(f) < 13 {
			continue
		}
		grp, err := strconv.Atoi(f[2])
		if err != nil || grp != pgid {
			continue
		}
		if f[0] == "Z" {
			continue
		}
		u.Procs++

		if ut, err := strconv.ParseUint(f[11], 10, 64); err == nil {
			u.CPUTicks += ut
		}
		if st, err := strconv.ParseUint(f[12], 10, 64); err == nil {
			u.CPUTicks += st
		}
		u.RAMBytes += rssBytes(base, pageSize)
	}
	u.OK = u.Procs > 0
	return u
}

// rssBytes: /proc/<pid>/statm (resident pages) -> фолбэк VmRSS из status.
// На Android statm иногда отдаёт нули — status читается чаще.
func rssBytes(base string, pageSize uint64) uint64 {
	if b, err := os.ReadFile(base + "/statm"); err == nil {
		f := strings.Fields(string(b))
		if len(f) >= 2 {
			if pages, err := strconv.ParseUint(f[1], 10, 64); err == nil && pages > 0 {
				return pages * pageSize
			}
		}
	}
	if b, err := os.ReadFile(base + "/status"); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if !strings.HasPrefix(line, "VmRSS:") {
				continue
			}
			f := strings.Fields(line)
			if len(f) >= 2 {
				if kb, err := strconv.ParseUint(f[1], 10, 64); err == nil {
					return kb * 1024
				}
			}
		}
	}
	return 0
}
