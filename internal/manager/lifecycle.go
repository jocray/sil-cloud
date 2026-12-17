package manager

// Жизненный цикл локаций: запуск/остановка/перезапуск, CRUD,
// импорт и экспорт zip-снапшотов. Запуск процесса и watchdog — supervisor.go.

import (
	"fmt"
	"io"
	"time"

	"github.com/jocray/sil-cloud/internal/location"
)

// Start запускает остановленную локацию (идемпотентен для работающей).
func (m *Manager) Start(slug string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closing {
		return ErrClosing
	}
	e, ok := m.entries[slug]
	if !ok {
		return fmt.Errorf("%w: %s", location.ErrNotFound, slug)
	}
	if e.state == StateRunning {
		e.desired = true
		return nil
	}
	if e.state == StateStopping {
		return ErrBusy
	}
	e.desired = true
	e.stopReason = ""
	return m.startLocked(e)
}

// Stop — graceful-остановка пользователем; авто-перезапуск не срабатывает.
func (m *Manager) Stop(slug string) error {
	m.mu.Lock()
	e, ok := m.entries[slug]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("%w: %s", location.ErrNotFound, slug)
	}
	e.desired = false
	if e.state != StateRunning && e.state != StateStopping {
		if e.state == StateCrashed {
			e.state = StateStopped
		}
		m.mu.Unlock()
		return nil
	}
	if e.state == StateRunning {
		e.state = StateStopping
		e.stopReason = "user"
	}
	p := e.proc
	done := e.runDone
	m.mu.Unlock()

	if p != nil {
		p.Stop(m.grace())
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(m.grace() + 6*time.Second):
		}
	}
	return nil
}

// Restart — Stop + Start.
func (m *Manager) Restart(slug string) error {
	if err := m.Stop(slug); err != nil {
		return err
	}
	return m.Start(slug)
}

// Create валидирует и создаёт новую локацию (slug подбирается свободный).
func (m *Manager) Create(l location.Location) (LocationView, error) {
	m.mu.Lock()
	base := l.Slug
	if base == "" {
		base = location.Slugify(l.Name)
	}
	if !location.ValidSlug(base) {
		m.mu.Unlock()
		return LocationView{}, fmt.Errorf("%w: slug %q", location.ErrInvalid, base)
	}
	l.Slug = m.uniqueSlugLocked(base)
	created, err := m.store.Create(l)
	if err != nil {
		m.mu.Unlock()
		return LocationView{}, err
	}
	e := newEntry(created)
	m.entries[created.Slug] = e
	m.addEventLocked(created.Slug, "create", "локация «"+created.Name+"» создана")
	view := m.viewLocked(e)
	m.mu.Unlock()
	return view, nil
}

// CreateDemo создаёт и запускает демо-локацию со встроенным сервером (@demo).
func (m *Manager) CreateDemo() (LocationView, error) {
	view, err := m.Create(location.Location{
		Name:          "Демо-локация",
		Slug:          "demo",
		Command:       "@demo",
		MaxRAMMB:      128,
		MaxCPU:        0.5,
		AutoRestart:   true,
		EnforceLimits: true,
	})
	if err != nil {
		return LocationView{}, err
	}
	if err := m.Start(view.Slug); err != nil {
		v, _ := m.View(view.Slug)
		return v, err
	}
	return m.View(view.Slug)
}

// Update применяет патч конфигурации. Лимиты действуют сразу,
// команда/ENV/порт — после перезапуска работающей локации.
func (m *Manager) Update(slug string, p location.Patch) (LocationView, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[slug]
	if !ok {
		return LocationView{}, fmt.Errorf("%w: %s", location.ErrNotFound, slug)
	}
	old := e.loc
	updated, err := m.store.Update(slug, p)
	if err != nil {
		return LocationView{}, err
	}
	e.loc = updated
	m.addEventLocked(slug, "update", "конфигурация обновлена")
	if e.state == StateRunning {
		needRestart := old.Command != updated.Command ||
			old.Port != updated.Port || !mapsEqual(old.Env, updated.Env)
		if needRestart {
			m.addEventLocked(slug, "update", "команда/ENV/порт применятся после перезапуска; лимиты действуют сразу")
		}
	}
	return m.viewLocked(e), nil
}

// Delete останавливает локацию и удаляет её директорию вместе с файлами и логами.
func (m *Manager) Delete(slug string) error {
	if err := m.Stop(slug); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[slug]
	if !ok {
		return fmt.Errorf("%w: %s", location.ErrNotFound, slug)
	}
	e.stopReason = "delete"
	if err := m.store.Delete(slug); err != nil {
		return err
	}
	delete(m.entries, slug)
	m.addEventLocked(slug, "delete", "локация удалена вместе с файлами")
	return nil
}

// Import разворачивает zip-снапшот в новую локацию (автозапуск выключен).
func (m *Manager) Import(r io.ReaderAt, size int64) (LocationView, error) {
	l, err := location.Import(m.store, r, size, func(base string) string {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.uniqueSlugLocked(base)
	})
	if err != nil {
		return LocationView{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	e := newEntry(l)
	m.entries[l.Slug] = e
	m.addEventLocked(l.Slug, "import", "локация импортирована из снапшота (автозапуск выключен, порт будет подобран)")
	return m.viewLocked(e), nil
}

// Export пишет zip-снапшот локации (конфигурация + файлы) в w.
func (m *Manager) Export(slug string, w io.Writer) error {
	m.mu.Lock()
	e, ok := m.entries[slug]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("%w: %s", location.ErrNotFound, slug)
	}
	l := e.loc
	m.mu.Unlock()

	files, err := m.store.Files(slug)
	if err != nil {
		return err
	}
	total := int64(0)
	for _, f := range files {
		total += f.Size
	}
	if total > location.MaxSnapshotBytes {
		return fmt.Errorf("%w: содержимое локации больше %d МБ", location.ErrInvalid, location.MaxSnapshotBytes>>20)
	}
	return location.Export(w, l, m.store.FilesDir(slug))
}
