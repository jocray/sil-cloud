package manager

// Супервизор одного запуска локации: старт процесса, Real Resource Watchdog
// (RAM-kill + CPU duty-cycle), финализация выхода и авто-перезапуск с backoff.

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/jocray/sil-cloud/internal/location"
	"github.com/jocray/sil-cloud/internal/logbuf"
	"github.com/jocray/sil-cloud/internal/proc"
)

// startLocked запускает процесс; вызывать под удержанием m.mu.
func (m *Manager) startLocked(e *Entry) error {
	cmd := e.loc.Command
	if cmd == "" {
		return fmt.Errorf("%w: команда не задана — укажите её в настройках локации", location.ErrInvalid)
	}
	if cmd == "@demo" {
		exe, err := os.Executable()
		if err != nil {
			return fmt.Errorf("не удалось определить путь к бинарнику SIL: %w", err)
		}
		cmd = shQuote(exe) + " demo-server"
	}

	port := e.loc.Port
	if port == 0 || !portFree(port) || m.portReservedLocked(port, e.loc.Slug) {
		np, err := m.pickFreePortLocked()
		if err != nil {
			return err
		}
		if port != 0 && np != port {
			m.addEventLocked(e.loc.Slug, "port", fmt.Sprintf("порт %d занят, назначен %d", port, np))
		}
		port = np
		e.loc.Port = port
		if err := m.store.Save(e.loc); err != nil {
			return err
		}
	}

	filesDir := m.store.FilesDir(e.loc.Slug)
	if err := os.MkdirAll(filesDir, 0o755); err != nil {
		return err
	}

	var output io.Writer = e.logs
	lf, err := logbuf.NewFileWriter(m.store.LogsDir(e.loc.Slug)+string(os.PathSeparator)+"run.log", logFileMax)
	if err != nil {
		m.addEventLocked(e.loc.Slug, "warn", "файловый лог недоступен: "+err.Error())
	} else {
		e.logFile = lf
		output = io.MultiWriter(e.logs, lf)
	}

	p, err := proc.Start(proc.Spec{
		Command: cmd,
		Dir:     filesDir,
		Env:     buildEnv(e.loc, filesDir, port),
		Output:  output,
	})
	if err != nil {
		if e.logFile != nil {
			_ = e.logFile.Close()
			e.logFile = nil
		}
		e.state = StateCrashed
		e.lastError = err.Error()
		m.addEventLocked(e.loc.Slug, "error", "запуск не удался: "+err.Error())
		return err
	}

	e.proc = p
	e.runDone = make(chan struct{})
	e.gen++
	e.state = StateRunning
	e.port = port
	e.startedAt = time.Now()
	e.lastError = ""
	e.ramBytes = 0
	e.cpu = 0
	e.procs = 1
	gen := e.gen
	m.addEventLocked(e.loc.Slug, "start", fmt.Sprintf("запущена (порт %d, лимиты: %d МБ / %.2f CPU)", port, e.loc.MaxRAMMB, e.loc.MaxCPU))
	m.wg.Add(1)
	go m.supervise(e, p, gen)
	return nil
}

// supervise — по одному на каждый запуск: тикает watchdog, ждёт завершения,
// финализирует и при необходимости планирует авто-перезапуск.
func (m *Manager) supervise(e *Entry, p *proc.Process, gen uint64) {
	defer m.wg.Done()
	ticker := time.NewTicker(watchdogInterval)
	defer ticker.Stop()

	var lastTicks uint64
	var lastT time.Time
	haveSample := false
	throttled := false
	metricsWarned := false
	slug := e.loc.Slug

	for {
		select {
		case <-p.Done():
			m.finalizeRun(e, p, gen)
			m.maybeRestart(e, gen)
			return
		case <-ticker.C:
			u := p.Usage()
			now := time.Now()
			frac := 0.0
			if u.OK {
				if haveSample {
					dt := now.Sub(lastT).Seconds()
					if dt > 0 && u.CPUTicks >= lastTicks {
						frac = float64(u.CPUTicks-lastTicks) / cpuTicksPerSec / dt
					}
				}
				lastTicks = u.CPUTicks
				lastT = now
				haveSample = true
			}

			m.mu.Lock()
			if e.gen != gen {
				m.mu.Unlock()
				return
			}
			if u.OK {
				e.ramBytes = u.RAMBytes
				e.procs = u.Procs
				e.cpu = 0.5*frac + 0.5*e.cpu
			}
			loc := e.loc
			m.mu.Unlock()

			if !u.OK {
				if !metricsWarned {
					metricsWarned = true
					m.event(slug, "warn", "метрики /proc недоступны для группы — контроль квот временно невозможен")
				}
				continue
			}

			// RAM: жёсткая реакция на превышение лимита.
			if loc.EnforceLimits && loc.MaxRAMMB > 0 && u.RAMBytes > uint64(loc.MaxRAMMB)<<20 {
				m.mu.Lock()
				if e.gen != gen {
					m.mu.Unlock()
					return
				}
				e.stopReason = "oom"
				m.addEventLocked(slug, "oom", fmt.Sprintf("RAM %.1f МБ превысила лимит %d МБ — останавливаю группу", float64(u.RAMBytes)/(1<<20), loc.MaxRAMMB))
				m.mu.Unlock()
				p.Stop(m.grace())
				continue
			}

			// CPU: duty-cycle троттлинг SIGSTOP/SIGCONT без cgroups и root.
			if loc.EnforceLimits && loc.MaxCPU > 0 && frac > loc.MaxCPU*1.05 {
				pause := time.Duration(float64(watchdogInterval) * (1 - loc.MaxCPU/frac))
				if pause < 50*time.Millisecond {
					pause = 50 * time.Millisecond
				}
				if pause > 1600*time.Millisecond {
					pause = 1600 * time.Millisecond
				}
				if !throttled {
					throttled = true
					m.event(slug, "throttle", fmt.Sprintf("CPU %.2f выше квоты %.2f — троттлинг паузами", frac, loc.MaxCPU))
				}
				if err := p.Pause(); err == nil {
					time.Sleep(pause)
					_ = p.Resume()
				}
			} else if throttled {
				throttled = false
				_ = p.Resume()
				m.event(slug, "throttle", "CPU вернулся в квоту, троттлинг снят")
			}
		}
	}
}

// finalizeRun переводит запись в stopped/crashed после выхода процесса.
func (m *Manager) finalizeRun(e *Entry, p *proc.Process, gen uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e.gen != gen {
		return
	}
	code := p.ExitCode()
	e.logs.Flush()
	if e.logFile != nil {
		_ = e.logFile.Close()
		e.logFile = nil
	}
	e.proc = nil
	e.ramBytes = 0
	e.cpu = 0
	e.procs = 0
	e.lastRun = time.Since(e.startedAt)
	reason := e.stopReason
	e.stopReason = ""

	switch {
	case reason == "user" || reason == "shutdown" || reason == "delete":
		e.state = StateStopped
		m.addEventLocked(e.loc.Slug, "stop", "остановлена ("+reason+")")
	case reason == "oom":
		e.state = StateCrashed
		e.lastError = fmt.Sprintf("остановлена watchdog: превышен лимит RAM %d МБ", e.loc.MaxRAMMB)
		m.addEventLocked(e.loc.Slug, "stop", e.lastError)
	case code == 0:
		e.state = StateStopped
		e.lastError = ""
		m.addEventLocked(e.loc.Slug, "stop", "процесс завершился сам (код 0)")
	default:
		e.state = StateCrashed
		e.lastError = fmt.Sprintf("процесс завершился с кодом %d", code)
		m.addEventLocked(e.loc.Slug, "crash", e.lastError)
	}
	close(e.runDone)
}

// maybeRestart: авто-перезапуск только после аварий (crash/oom), с экспоненциальным
// backoff 1с→30с; после стабильной работы ≥60с backoff сбрасывается.
func (m *Manager) maybeRestart(e *Entry, gen uint64) {
	m.mu.Lock()
	if m.closing || !e.desired || !e.loc.AutoRestart || e.gen != gen || e.state != StateCrashed {
		m.mu.Unlock()
		return
	}
	if e.lastRun >= stableAfter || e.backoff == 0 {
		e.backoff = restartMin
	} else {
		e.backoff *= 2
		if e.backoff > restartMax {
			e.backoff = restartMax
		}
	}
	delay := e.backoff
	e.restarts++
	slug := e.loc.Slug
	m.addEventLocked(slug, "restart", fmt.Sprintf("авто-перезапуск через %s (попытка %d)", delay, e.restarts))
	m.mu.Unlock()

	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		select {
		case <-time.After(delay):
		case <-m.closeCh:
			return
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.closing || !e.desired || e.gen != gen || e.state == StateRunning {
			return
		}
		if err := m.startLocked(e); err != nil {
			m.addEventLocked(slug, "error", "авто-перезапуск не удался: "+err.Error())
		}
	}()
}
