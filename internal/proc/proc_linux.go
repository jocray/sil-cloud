//go:build linux

package proc

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Process — запущенная группа процессов локации.
//
// Инварианты:
//   - лидер всегда пожинается cmd.Wait() (никаких зомби от прямого ребёнка);
//   - stdout/stderr идут через собственный os.Pipe, поэтому Wait не зависит
//     от внуков, удерживающих pipe; локация «жива», пока жива группа;
//   - Done() закрывается после выхода лидера И закрытия выхода всей группой;
//   - Stop идемпотентен и потокобезопасен (sync.Once блокирует параллельных
//     вызывающих до завершения остановки).
type Process struct {
	cmd       *exec.Cmd
	pgid      int
	startedAt time.Time

	pipeR    *os.File
	copyDone chan struct{}
	done     chan struct{}
	waitErr  error

	stopOnce  sync.Once
	closeOnce sync.Once
}

var envAssignRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

// shellPath ищет POSIX-шелл. На Android /bin/sh нет: Termux даёт sh в PATH,
// запасной вариант — системный /system/bin/sh.
func shellPath() (string, error) {
	if p, err := exec.LookPath("sh"); err == nil {
		return p, nil
	}
	for _, cand := range []string{
		"/data/data/com.termux/files/usr/bin/sh",
		"/system/bin/sh",
		"/bin/sh",
	} {
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			return cand, nil
		}
	}
	return "", errors.New("не найден POSIX-шелл (sh) в PATH")
}

// wrapCommand: для простой команды добавляем exec, чтобы шелл заменил себя
// процессом приложения и сигналы/метрики шли напрямую в него.
// Сложные команды (пайпы, редиректы, подстановки, VAR=...) не трогаем.
func wrapCommand(c string) string {
	t := strings.TrimSpace(c)
	if t == "" {
		return t
	}
	if strings.ContainsAny(t, ";&|<>$`\n()*?[]{}~!#") {
		return t
	}
	first := t
	if i := strings.IndexAny(t, " \t"); i >= 0 {
		first = t[:i]
	}
	if envAssignRe.MatchString(first) {
		return t
	}
	return "exec " + t
}

func Start(s Spec) (*Process, error) {
	if strings.TrimSpace(s.Command) == "" {
		return nil, errors.New("пустая команда локации")
	}
	sh, err := shellPath()
	if err != nil {
		return nil, err
	}

	cmd := exec.Command(sh, "-c", wrapCommand(s.Command))
	cmd.Dir = s.Dir
	cmd.Env = s.Env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	pr, pw, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd.Stdout = pw
	cmd.Stderr = pw

	if err := cmd.Start(); err != nil {
		pr.Close()
		pw.Close()
		return nil, err
	}
	pw.Close() // родительский конец записи не держим

	out := s.Output
	if out == nil {
		out = io.Discard
	}
	p := &Process{
		cmd:       cmd,
		pgid:      cmd.Process.Pid, // Setpgid => pgid == pid лидера
		startedAt: time.Now(),
		pipeR:     pr,
		copyDone:  make(chan struct{}),
		done:      make(chan struct{}),
	}

	go func() {
		_, _ = io.Copy(out, pr)
		pr.Close()
		close(p.copyDone)
	}()
	go func() {
		p.waitErr = cmd.Wait() // пожинаем лидера сразу после его выхода
		<-p.copyDone           // ждём, пока вся группа отпустит stdout/stderr
		close(p.done)
	}()
	return p, nil
}

func (p *Process) Pid() int              { return p.pgid }
func (p *Process) PGID() int             { return p.pgid }
func (p *Process) StartedAt() time.Time  { return p.startedAt }
func (p *Process) Done() <-chan struct{} { return p.done }

// Err валиден после закрытия Done().
func (p *Process) Err() error { return p.waitErr }

func (p *Process) ExitCode() int {
	if p.waitErr == nil {
		return 0
	}
	var ee *exec.ExitError
	if errors.As(p.waitErr, &ee) {
		return ee.ExitCode()
	}
	return -1
}

// Stop — graceful-остановка всей группы:
// SIGCONT (если была на паузе троттлером) -> SIGTERM -> grace -> SIGKILL.
// Крайний случай (процесс ушёл в свою сессию и держит pipe) — форс-закрытие pipe.
func (p *Process) Stop(grace time.Duration) {
	p.stopOnce.Do(func() {
		_ = syscall.Kill(-p.pgid, syscall.SIGCONT)
		_ = syscall.Kill(-p.pgid, syscall.SIGTERM)
		select {
		case <-p.done:
			return
		case <-time.After(grace):
		}
		_ = syscall.Kill(-p.pgid, syscall.SIGKILL)
		select {
		case <-p.done:
		case <-time.After(3 * time.Second):
			p.closeOnce.Do(func() { p.pipeR.Close() })
			<-p.done
		}
	})
}

// Pause/Resume — duty-cycle троттлинг CPU всей группы (без cgroups/root).
func (p *Process) Pause() error  { return syscall.Kill(-p.pgid, syscall.SIGSTOP) }
func (p *Process) Resume() error { return syscall.Kill(-p.pgid, syscall.SIGCONT) }
