package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

// MaxNodes — потолок подключённых удалённых устройств.
const MaxNodes = 16

// DefaultNotifyEvents — события, которые уходят в Telegram по умолчанию.
var DefaultNotifyEvents = []string{"crash", "oom", "restart", "node_offline"}

// NotifyKinds — допустимые типы событий для алертов (whitelist).
var NotifyKinds = []string{
	"crash", "oom", "restart", "error",
	"node_offline", "node_online", "stop", "throttle",
}

var (
	nodeIDRe   = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,30}[a-z0-9])?$`)
	botTokenRe = regexp.MustCompile(`^[0-9]{5,}:[A-Za-z0-9_-]{20,}$`)
)

// Node — подключённое удалённое устройство с демоном SIL Cloud.
type Node struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	URL   string `json:"url"`
	Token string `json:"token,omitempty"`
}

// Telegram — настройки бота и алертов.
type Telegram struct {
	Enabled      bool     `json:"enabled"`
	BotToken     string   `json:"bot_token,omitempty"`
	ChatID       int64    `json:"chat_id"`
	NotifyEvents []string `json:"notify_events"`
}

// Webhook — исходящий JSON-хук на все события оркестратора.
type Webhook struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url"`
}

// Settings — содержимое <DataDir>/settings.json.
type Settings struct {
	Nodes    []Node   `json:"nodes"`
	Telegram Telegram `json:"telegram"`
	Webhook  Webhook  `json:"webhook"`
}

func DefaultSettings() Settings {
	return Settings{
		Nodes: []Node{},
		Telegram: Telegram{
			NotifyEvents: append([]string(nil), DefaultNotifyEvents...),
		},
	}
}

// NodeByID ищет узел в снимке настроек.
func (s Settings) NodeByID(id string) (Node, bool) {
	if id == "" {
		return Node{}, false
	}
	for _, n := range s.Nodes {
		if n.ID == id {
			return n, true
		}
	}
	return Node{}, false
}

// ---------- маскированные представления (GET /api/settings) ----------

type NodeView struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	HasToken bool   `json:"has_token"`
}

type TelegramView struct {
	Enabled      bool     `json:"enabled"`
	HasBotToken  bool     `json:"has_bot_token"`
	ChatID       int64    `json:"chat_id"`
	NotifyEvents []string `json:"notify_events"`
}

type WebhookView struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url"`
}

type SettingsView struct {
	Path     string       `json:"path"`
	Nodes    []NodeView   `json:"nodes"`
	Telegram TelegramView `json:"telegram"`
	Webhook  WebhookView  `json:"webhook"`
	Kinds    []string     `json:"kinds"`
	MaxNodes int          `json:"max_nodes"`
}

// ---------- входные патчи (PUT /api/settings) ----------

// NodeInput: пустой Token = сохранить прежний токен узла с тем же ID.
type NodeInput struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	URL   string `json:"url"`
	Token string `json:"token"`
}

type TelegramInput struct {
	Enabled       *bool     `json:"enabled"`
	BotToken      *string   `json:"bot_token"`
	ClearBotToken bool      `json:"clear_bot_token"`
	ChatID        *int64    `json:"chat_id"`
	NotifyEvents  *[]string `json:"notify_events"`
}

type WebhookInput struct {
	Enabled *bool   `json:"enabled"`
	URL     *string `json:"url"`
}

type SettingsInput struct {
	Nodes    *[]NodeInput   `json:"nodes"`
	Telegram *TelegramInput `json:"telegram"`
	Webhook  *WebhookInput  `json:"webhook"`
}

// ---------- хранилище ----------

// SettingsStore — потокобезопасный кэш настроек + атомарная запись на диск.
type SettingsStore struct {
	mu   sync.Mutex
	path string
	s    Settings
}

// OpenSettings читает settings.json; отсутствие файла — это дефолты, не ошибка.
func OpenSettings(dataDir string) (*SettingsStore, error) {
	st := &SettingsStore{path: filepath.Join(dataDir, "settings.json"), s: DefaultSettings()}
	b, err := os.ReadFile(st.path)
	if err != nil {
		if os.IsNotExist(err) {
			return st, nil
		}
		return nil, err
	}
	var s Settings
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("повреждён файл настроек %s: %w", st.path, err)
	}
	st.s = normalize(s)
	return st, nil
}

func normalize(s Settings) Settings {
	if s.Nodes == nil {
		s.Nodes = []Node{}
	}
	if len(s.Telegram.NotifyEvents) == 0 {
		s.Telegram.NotifyEvents = append([]string(nil), DefaultNotifyEvents...)
	}
	return s
}

func (s *SettingsStore) Path() string { return s.path }

// Get возвращает глубокую копию настроек (секреты внутри — только для бэкенда).
func (s *SettingsStore) Get() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneSettings(s.s)
}

// View — маскированный снимок для консоли: секретов нет, только флаги наличия.
func (s *SettingsStore) View() SettingsView {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := SettingsView{
		Path:     s.path,
		Nodes:    make([]NodeView, 0, len(s.s.Nodes)),
		Kinds:    append([]string(nil), NotifyKinds...),
		MaxNodes: MaxNodes,
		Telegram: TelegramView{
			Enabled:      s.s.Telegram.Enabled,
			HasBotToken:  s.s.Telegram.BotToken != "",
			ChatID:       s.s.Telegram.ChatID,
			NotifyEvents: append([]string(nil), s.s.Telegram.NotifyEvents...),
		},
		Webhook: WebhookView{Enabled: s.s.Webhook.Enabled, URL: s.s.Webhook.URL},
	}
	for _, n := range s.s.Nodes {
		v.Nodes = append(v.Nodes, NodeView{ID: n.ID, Name: n.Name, URL: n.URL, HasToken: n.Token != ""})
	}
	return v
}

// Apply валидирует патч, атомарно персистит и обновляет кэш.
func (s *SettingsStore) Apply(in SettingsInput) (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := cloneSettings(s.s)

	if in.Nodes != nil {
		if len(*in.Nodes) > MaxNodes {
			return Settings{}, fmt.Errorf("нельзя подключить больше %d узлов", MaxNodes)
		}
		old := make(map[string]Node, len(s.s.Nodes))
		for _, n := range s.s.Nodes {
			old[n.ID] = n
		}
		seen := make(map[string]bool, len(*in.Nodes))
		nodes := make([]Node, 0, len(*in.Nodes))
		for _, ni := range *in.Nodes {
			n := Node{
				ID:    strings.TrimSpace(ni.ID),
				Name:  strings.TrimSpace(ni.Name),
				URL:   strings.TrimSpace(ni.URL),
				Token: strings.TrimSpace(ni.Token),
			}
			if n.Name == "" || len([]rune(n.Name)) > 60 {
				return Settings{}, fmt.Errorf("название узла пустое или длиннее 60 символов")
			}
			u, err := normalizeNodeURL(n.URL)
			if err != nil {
				return Settings{}, err
			}
			n.URL = u
			if n.ID == "" {
				n.ID = genNodeID(n.Name, seen)
			}
			if n.ID == "local" {
				return Settings{}, fmt.Errorf("id узла «local» зарезервирован за локальным хостом")
			}
			if !nodeIDRe.MatchString(n.ID) {
				return Settings{}, fmt.Errorf("некорректный id узла %q (a-z, 0-9, дефис; 1..32)", n.ID)
			}
			if seen[n.ID] {
				return Settings{}, fmt.Errorf("повторяющийся id узла %q", n.ID)
			}
			if n.Token == "" {
				n.Token = old[n.ID].Token
			}
			seen[n.ID] = true
			nodes = append(nodes, n)
		}
		next.Nodes = nodes
	}

	if in.Telegram != nil {
		t := in.Telegram
		if t.Enabled != nil {
			next.Telegram.Enabled = *t.Enabled
		}
		if t.BotToken != nil {
			tok := strings.TrimSpace(*t.BotToken)
			if tok != "" {
				if !botTokenRe.MatchString(tok) {
					return Settings{}, fmt.Errorf("некорректный Bot Token (ожидается вид 123456789:AA…)")
				}
				next.Telegram.BotToken = tok
			}
		}
		if t.ClearBotToken {
			next.Telegram.BotToken = ""
		}
		if t.ChatID != nil {
			next.Telegram.ChatID = *t.ChatID
		}
		if t.NotifyEvents != nil {
			kinds := make([]string, 0, len(*t.NotifyEvents))
			seen := map[string]bool{}
			for _, k := range *t.NotifyEvents {
				k = strings.TrimSpace(k)
				if k == "" || seen[k] {
					continue
				}
				if !knownKind(k) {
					return Settings{}, fmt.Errorf("неизвестный тип события %q", k)
				}
				seen[k] = true
				kinds = append(kinds, k)
			}
			next.Telegram.NotifyEvents = kinds
		}
	}

	if in.Webhook != nil {
		if in.Webhook.Enabled != nil {
			next.Webhook.Enabled = *in.Webhook.Enabled
		}
		if in.Webhook.URL != nil {
			raw := strings.TrimSpace(*in.Webhook.URL)
			if raw == "" {
				next.Webhook.URL = ""
			} else {
				u, err := normalizeNodeURL(raw)
				if err != nil {
					return Settings{}, fmt.Errorf("webhook: %v", err)
				}
				next.Webhook.URL = u
			}
		}
	}

	if err := s.writeLocked(next); err != nil {
		return Settings{}, err
	}
	s.s = next
	return cloneSettings(next), nil
}

func (s *SettingsStore) writeLocked(v Settings) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func cloneSettings(s Settings) Settings {
	out := s
	out.Nodes = append([]Node{}, s.Nodes...)
	out.Telegram.NotifyEvents = append([]string{}, s.Telegram.NotifyEvents...)
	return out
}

func knownKind(k string) bool {
	for _, v := range NotifyKinds {
		if v == k {
			return true
		}
	}
	return false
}

func normalizeNodeURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("пустой URL")
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("некорректный URL %q: %v", raw, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("URL должен быть http:// или https://")
	}
	if u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("URL должен содержать только хост и базовый путь (без логина/параметров)")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	return u.String(), nil
}

func genNodeID(name string, taken map[string]bool) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
			continue
		}
		if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	base := strings.Trim(b.String(), "-")
	if len(base) > 24 {
		base = strings.Trim(base[:24], "-")
	}
	if base == "" || base == "local" {
		base = "node"
	}
	if !taken[base] {
		return base
	}
	for i := 2; i <= 99; i++ {
		cand := fmt.Sprintf("%s-%d", base, i)
		if !taken[cand] {
			return cand
		}
	}
	buf := make([]byte, 3)
	_, _ = rand.Read(buf)
	return base + "-" + hex.EncodeToString(buf)
}