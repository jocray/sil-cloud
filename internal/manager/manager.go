// Package manager — оркестрация локаций: супервизоры процессов,
// Real Resource Watchdog (RAM-kill + CPU duty-cycle троттлинг),
// подбор портов, backoff-рестарты, события и снимки состояния для API.
//
// Честные границы изоляции: без namespaces/cgroups это квоты-наблюдение
// с реакцией, а не жёсткая изоляция. RAM контролируется точно (постфактум,
// шаг 2с); CPU — вероятностный duty-cycle через SIGSTOP/SIGCONT.
//
// Карта пакета:
//
//	manager.go    — структуры Manager/Entry, конструктор, Boot, Shutdown
//	lifecycle.go  — Start/Stop/Restart, Create/Update/Delete, Import/Export
//	supervisor.go — запуск процесса, watchdog, финализация, авто-перезапуск
//	status.go     — снимки состояния для API (LocationView/StatusView), логи
//	netenv.go     — подбор портов, окружение процессов, вспомогательные функции
//	events.go     — лента событий оркестратора
package manager

import (
	"errors"
	"sort"
	"sync"
	"time"

	"github.com/jocray/sil-cloud/internal/config"
	"github.com/jocray/sil-cloud/internal/hostinfo"
	"github.com/jocray/sil-cloud/internal/location"
	"github.com/jocray/sil-cloud/internal/logbuf"
	"github.com/jocray/sil-cloud/internal/proc"
)

const (
	StateStopped  = "stopped"
	StateRunning  = "running"
	StateStopping = "stopping"
	StateCrashed  = "crashed"

	watchdogInterval = 2 * time.Second
	logRingCap       = 3000
	eventCap         = 300
	logFileMax       = 1 << 20
	restartMin       = 1 * time.Second
	restartMax       = 30 * time.Second
	stableAfter      = 60 * time.Second
	cpuTicksPerSec   = 100.0 // USER_HZ на Linux/Android
	hostCacheTTL     = 2 * time.Second
)

var (
	ErrBusy    = errors.New("локация сейчас останавливается, повторите через секунду")
	ErrClosing = errors.New("демон завершает работу")
)

// Entry — runtime-состояние локации. Все поля защищены mu менеджера
// (кроме logs/proc со своими внутренними блокировками).
type Entry struct {
	loc        location.Location
	state      string
	proc       *proc.Process
	runDone    chan struct{}
	gen        uint64
	desired    bool
	stopReason string // user | oom | shutdown | delete
	port       int
	ramBytes   uint64
	cpu        float64
	procs      int
	restarts   int
	startedAt  time.Time
	lastRun    time.Duration
	lastError  string
	backoff    time.Duration
	logs       *logbuf.Ring
	logFile    *logbuf.FileWriter
}

// Manager — оркестратор всех локаций локального хоста.
type Manager struct {
	mu       sync.Mutex
	cfg      config.Daemon
	store    *location.Store
	entries  map[string]*Entry
	events   []Event
	eventSeq int64

	host   hostinfo.Info
	hostAt time.Time

	startedAt time.Time
	closing   bool
	closeCh   chan struct{}
	wg        sync.WaitGroup
}

// New читает хранилище локаций и подготавливает (не запуская) все записи.
func New(cfg config.Daemon) (*Manager, error) {
	store, err := location.OpenStore(cfg.LocationsDir())
	if err != nil {
		return nil, err
	}
	m := &Manager{
		cfg:       cfg,
		store:     store,
		entries:   make(map[string]*Entry),
		closeCh:   make(chan struct{}),
		startedAt: time.Now(),
	}
	for _, l := range store.List() {
		m.entries[l.Slug] = newEntry(l)
	}
	return m, nil
}

func newEntry(l location.Location) *Entry {
	return &Entry{loc: l, state: StateStopped, logs: logbuf.NewRing(logRingCap)}
}

// Store — хранилище локаций на диске (конфиги и файлы).
func (m *Manager) Store() *location.Store { return m.store }

func (m *Manager) grace() time.Duration { return time.Duration(m.cfg.GraceSec) * time.Second }

// Boot запускает локации с auto_start (вызывается после подъёма HTTP).
func (m *Manager) Boot() {
	m.mu.Lock()
	var slugs []string
	for slug, e := range m.entries {
		if e.loc.AutoStart {
			slugs = append(slugs, slug)
		}
	}
	m.mu.Unlock()
	sort.Strings(slugs)
	for _, slug := range slugs {
		if err := m.Start(slug); err != nil {
			m.event(slug, "error", "автозапуск не удался: "+err.Error())
		}
	}
}

// Shutdown корректно останавливает всё дерево демона.
func (m *Manager) Shutdown(grace time.Duration) {
	m.mu.Lock()
	if m.closing {
		m.mu.Unlock()
		return
	}
	m.closing = true
	close(m.closeCh)
	m.addEventLocked("", "shutdown", "демон останавливает все локации")
	var procs []*proc.Process
	for _, e := range m.entries {
		e.desired = false
		if e.state == StateRunning && e.proc != nil {
			e.state = StateStopping
			e.stopReason = "shutdown"
			procs = append(procs, e.proc)
		}
	}
	m.mu.Unlock()

	var wg sync.WaitGroup
	for _, p := range procs {
		wg.Add(1)
		go func(p *proc.Process) {
			defer wg.Done()
			p.Stop(grace)
		}(p)
	}
	wg.Wait()
	m.wg.Wait() // супервизоры финализируют состояния и закроют лог-файлы
}
