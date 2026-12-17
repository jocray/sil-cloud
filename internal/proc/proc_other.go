//go:build !linux

package proc

import (
	"errors"
	"time"
)

// Стаб для не-Linux сборок: демон и UI компилируются и работают,
// но запуск локаций недоступен (целевые платформы — Linux/Termux).
type Process struct {
	done chan struct{}
}

func Start(s Spec) (*Process, error) {
	return nil, errors.New("SIL Cloud: запуск процессов поддерживается только на Linux (включая Android/Termux)")
}

func (p *Process) Pid() int                 { return 0 }
func (p *Process) PGID() int                { return 0 }
func (p *Process) StartedAt() time.Time     { return time.Time{} }
func (p *Process) Done() <-chan struct{}    { return p.done }
func (p *Process) Err() error               { return nil }
func (p *Process) ExitCode() int            { return -1 }
func (p *Process) Stop(grace time.Duration) {}
func (p *Process) Pause() error             { return nil }
func (p *Process) Resume() error            { return nil }
func (p *Process) Usage() Usage             { return Usage{} }
