package manager

// Лента событий оркестратора: единая монотонная нумерация seq,
// кольцо на eventCap записей и дублирование в лог локации с префиксом [sil].

import "time"

// Event — событие оркестратора для живой ленты дашборда.
type Event struct {
	Seq     int64     `json:"seq"`
	Time    time.Time `json:"time"`
	Slug    string    `json:"slug"`
	Kind    string    `json:"kind"`
	Message string    `json:"message"`
}

// Events — снимок ленты: все события с seq > after (after=0 — вся лента).
func (m *Manager) Events(after int64) []Event {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Event, 0, len(m.events))
	for _, ev := range m.events {
		if ev.Seq > after {
			out = append(out, ev)
		}
	}
	return out
}

// addEventLocked публикует событие; вызывать под удержанием m.mu.
func (m *Manager) addEventLocked(slug, kind, msg string) {
	m.eventSeq++
	ev := Event{Seq: m.eventSeq, Time: time.Now().UTC(), Slug: slug, Kind: kind, Message: msg}
	m.events = append(m.events, ev)
	if len(m.events) > eventCap {
		m.events = append([]Event(nil), m.events[len(m.events)-eventCap:]...)
	}
	if e, ok := m.entries[slug]; ok {
		e.logs.Append("[sil] " + msg)
	}
}

// event — публикация с захватом блокировки.
func (m *Manager) event(slug, kind, msg string) {
	m.mu.Lock()
	m.addEventLocked(slug, kind, msg)
	m.mu.Unlock()
}

// Emit — публикация события оркестратора внешней подсистемой (кластер, интеграции).
// Событие попадает в общую ленту с единой монотонной нумерацией seq; если slug
// существует, строка дублируется в лог локации с префиксом [sil].
// Менеджер не знает о кластере/боте — зависимость направлена только внутрь.
func (m *Manager) Emit(slug, kind, msg string) {
	m.event(slug, kind, msg)
}

// LastEventSeq — текущий максимальный seq ленты событий.
// Подписчики берут его как стартовый курсор, чтобы не рассылать историю при старте.
func (m *Manager) LastEventSeq() int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.eventSeq
}
