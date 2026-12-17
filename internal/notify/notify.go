// Package notify — push-уведомления о событиях оркестратора (Telegram + Webhook)
// и интерактивный Telegram-бот на long polling. Только стандартная библиотека.
//
// Карта пакета:
//
//	notify.go    — диспетчер событий и очередь доставки (Service)
//	transport.go — HTTP-отправка в Telegram и Webhook + синхронный тест каналов
//	format.go    — форматирование сообщений (HTML, эмодзи, обрезка)
//	telegram.go  — интерактивный бот на getUpdates (long polling)
package notify

import (
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/jocray/sil-cloud/internal/cluster"
	"github.com/jocray/sil-cloud/internal/config"
	"github.com/jocray/sil-cloud/internal/manager"
)

const (
	pollEvery   = time.Second
	sendTimeout = 15 * time.Second
	queueCap    = 64
)

// job — одна доставка (telegram и/или webhook) со снимком настроек на момент события.
type job struct {
	token   string
	chatID  int64
	text    string
	webhook string
	payload any
}

// Service подписан на ленту событий менеджера курсором (без правок manager.go).
type Service struct {
	settings *config.SettingsStore
	m        *manager.Manager
	cl       *cluster.Manager

	hc *http.Client

	mu     sync.Mutex
	cursor int64
	bot    *bot
	botKey string

	queue   chan job
	closeCh chan struct{}
	wg      sync.WaitGroup
}

func New(st *config.SettingsStore, m *manager.Manager, cl *cluster.Manager) *Service {
	return &Service{
		settings: st,
		m:        m,
		cl:       cl,
		hc:       &http.Client{Timeout: sendTimeout},
		queue:    make(chan job, queueCap),
		closeCh:  make(chan struct{}),
		cursor:   m.LastEventSeq(),
	}
}

// Run поднимает насос событий и воркер доставки.
func (s *Service) Run() {
	s.wg.Add(2)
	go s.pump()
	go s.sender()
}

// Close останавливает насос, доставку и бот (long poll обрывается по context).
func (s *Service) Close() {
	select {
	case <-s.closeCh:
		return
	default:
	}
	close(s.closeCh)
	s.mu.Lock()
	if s.bot != nil {
		s.bot.stop()
		s.bot = nil
	}
	s.mu.Unlock()
	s.wg.Wait()
}

// pump раз в секунду синхронизирует бота и разбирает новые события ленты.
func (s *Service) pump() {
	defer s.wg.Done()
	t := time.NewTicker(pollEvery)
	defer t.Stop()
	for {
		select {
		case <-s.closeCh:
			return
		case <-t.C:
		}
		st := s.settings.Get()
		s.syncBot(st)
		for _, ev := range s.m.Events(s.cursor) {
			s.cursor = ev.Seq
			s.dispatch(st, ev)
		}
	}
}

// dispatch решает, куда доставить событие, и кладёт job в очередь.
func (s *Service) dispatch(st config.Settings, ev manager.Event) {
	tgOn := st.Telegram.Enabled && st.Telegram.BotToken != "" && st.Telegram.ChatID != 0 &&
		hasKind(st.Telegram.NotifyEvents, ev.Kind)
	whOn := st.Webhook.Enabled && st.Webhook.URL != ""
	if !tgOn && !whOn {
		return
	}
	var logs []string
	if ev.Slug != "" && (ev.Kind == "crash" || ev.Kind == "oom") {
		if lines, _, err := s.m.Logs(ev.Slug, 0, 5); err == nil {
			for _, l := range lines {
				logs = append(logs, l.Text)
			}
		}
	}
	j := job{}
	if tgOn {
		j.token = st.Telegram.BotToken
		j.chatID = st.Telegram.ChatID
		j.text = formatEvent(ev, logs)
	}
	if whOn {
		j.webhook = st.Webhook.URL
		j.payload = map[string]any{
			"source":  "sil-cloud",
			"version": config.Version,
			"node":    cluster.LocalID,
			"sent_at": time.Now().UTC(),
			"event":   ev,
			"logs":    logs,
		}
	}
	select {
	case s.queue <- j:
	default:
		log.Printf("[sil] notify: очередь переполнена, событие %s/%s пропущено", ev.Kind, ev.Slug)
	}
}

// sender последовательно доставляет job'ы из очереди.
func (s *Service) sender() {
	defer s.wg.Done()
	for {
		select {
		case <-s.closeCh:
			return
		case j := <-s.queue:
			// Ошибки доставки НЕ пишем в ленту событий: сбойный webhook
			// иначе генерировал бы новые события и сам себя размножал.
			if j.token != "" && j.chatID != 0 {
				if err := s.sendMessage(j.token, j.chatID, j.text); err != nil {
					log.Printf("[sil] notify: %v", err)
				}
			}
			if j.webhook != "" && j.payload != nil {
				if err := s.postWebhook(j.webhook, j.payload); err != nil {
					log.Printf("[sil] notify: %v", err)
				}
			}
		}
	}
}

func hasKind(list []string, k string) bool {
	for _, v := range list {
		if v == k {
			return true
		}
	}
	return false
}
