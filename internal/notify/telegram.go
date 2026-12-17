package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jocray/sil-cloud/internal/config"
)

// bot — интерактивный Telegram-бот на getUpdates (long polling 25с).
// Работает за NAT и на смартфоне: исходящие соединения, белый IP не нужен.
type bot struct {
	s      *Service
	token  string
	chatID int64
	ctx    context.Context
	cancel context.CancelFunc
	client *http.Client
}

type tgUpdate struct {
	UpdateID int        `json:"update_id"`
	Message  *tgMessage `json:"message"`
}

type tgMessage struct {
	MessageID int    `json:"message_id"`
	Date      int64  `json:"date"`
	Text      string `json:"text"`
	Chat      struct {
		ID int64 `json:"id"`
	} `json:"chat"`
}

// syncBot перезапускает воркер при смене токена/chat_id или включении/выключении.
// Вызывается из pump раз в секунду; старый long poll обрывается мгновенно по ctx.
func (s *Service) syncBot(st config.Settings) {
	key := st.Telegram.BotToken + "|" + strconv.FormatInt(st.Telegram.ChatID, 10) + "|" +
		strconv.FormatBool(st.Telegram.Enabled)
	want := st.Telegram.Enabled && st.Telegram.BotToken != ""
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.botKey == key && ((s.bot != nil) == want) {
		return
	}
	if s.bot != nil {
		s.bot.stop()
		s.bot = nil
	}
	s.botKey = key
	if !want {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	b := &bot{
		s:      s,
		token:  st.Telegram.BotToken,
		chatID: st.Telegram.ChatID,
		ctx:    ctx,
		cancel: cancel,
		client: &http.Client{Timeout: 40 * time.Second},
	}
	s.bot = b
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		b.run()
	}()
}

func (b *bot) stop() { b.cancel() }

func (b *bot) run() {
	offset := 0
	backoff := time.Second
	for {
		if b.ctx.Err() != nil {
			return
		}
		updates, err := b.getUpdates(offset)
		if err != nil {
			if b.ctx.Err() != nil {
				return
			}
			select {
			case <-b.ctx.Done():
				return
			case <-time.After(backoff):
			}
			if backoff < 30*time.Second {
				backoff *= 2
			}
			continue
		}
		backoff = time.Second
		for _, u := range updates {
			if u.UpdateID >= offset {
				offset = u.UpdateID + 1
			}
			if u.Message != nil {
				b.handle(u.Message)
			}
		}
	}
}

func (b *bot) getUpdates(offset int) ([]tgUpdate, error) {
	form := url.Values{}
	form.Set("timeout", "25")
	form.Set("offset", strconv.Itoa(offset))
	form.Set("allowed_updates", `["message"]`)
	req, err := http.NewRequestWithContext(b.ctx, "POST", tgAPI+b.token+"/getUpdates",
		strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := b.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out struct {
		OK          bool       `json:"ok"`
		Description string     `json:"description"`
		Result      []tgUpdate `json:"result"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&out); err != nil {
		return nil, err
	}
	if !out.OK {
		if out.Description == "" {
			out.Description = resp.Status
		}
		return nil, fmt.Errorf("getUpdates: %s", out.Description)
	}
	return out.Result, nil
}

// handle — единственная точка авторизации входящих сообщений.
func (b *bot) handle(msg *tgMessage) {
	// Безопасность: только владелец, только явно заданный chat_id.
	if b.chatID == 0 || msg.Chat.ID != b.chatID {
		return
	}
	// Не выполняем «протухшие» команды, накопившиеся за время простоя демона.
	if msg.Date > 0 && time.Now().Unix()-msg.Date > 120 {
		return
	}
	text := strings.TrimSpace(msg.Text)
	if text == "" || !strings.HasPrefix(text, "/") {
		return
	}
	fields := strings.Fields(text)
	cmd := strings.TrimPrefix(fields[0], "/")
	if i := strings.IndexByte(cmd, '@'); i >= 0 {
		cmd = cmd[:i]
	}
	args := fields[1:]
	var reply string
	switch cmd {
	case "help":
		reply = helpText()
	case "start":
		if len(args) == 0 {
			reply = helpText()
		} else {
			reply = b.action("start", args[0])
		}
	case "stop", "restart":
		if len(args) == 0 {
			reply = "Использование: /" + cmd + " &lt;slug&gt;"
		} else {
			reply = b.action(cmd, args[0])
		}
	case "status":
		reply = b.statusText()
	case "list":
		reply = b.listText()
	case "logs":
		if len(args) == 0 {
			reply = "Использование: /logs &lt;slug&gt;"
		} else {
			reply = b.logsText(args[0])
		}
	default:
		reply = "Неизвестная команда. Отправьте /help."
	}
	if reply != "" {
		_ = b.s.sendMessage(b.token, b.chatID, reply)
	}
}

func helpText() string {
	return "🟢 <b>SIL Cloud " + html.EscapeString(config.Version) + "</b> — бот управления\n\n" +
		"<b>Команды:</b>\n" +
		"/status — хост и весь кластер\n" +
		"/list — все локации\n" +
		"/start &lt;slug&gt; — запустить\n" +
		"/stop &lt;slug&gt; — остановить\n" +
		"/restart &lt;slug&gt; — перезапустить\n" +
		"/logs &lt;slug&gt; — последние 20 строк лога\n" +
		"/help — эта справка\n\n" +
		"<i>Бот управляет локальным устройством; удалённые узлы доступны в веб-консоли. " +
		"Алерты о падениях и OOM приходят автоматически.</i>"
}

func (b *bot) action(action, slug string) string {
	var err error
	switch action {
	case "start":
		err = b.s.m.Start(slug)
	case "stop":
		err = b.s.m.Stop(slug)
	case "restart":
		err = b.s.m.Restart(slug)
	}
	if err != nil {
		return fmt.Sprintf("⚠️ <b>%s</b>: %s", html.EscapeString(slug), html.EscapeString(err.Error()))
	}
	v, err := b.s.m.View(slug)
	if err != nil {
		return fmt.Sprintf("⚠️ %s", html.EscapeString(err.Error()))
	}
	icon := "⏹"
	switch v.State {
	case "running":
		icon = "🟢"
	case "crashed":
		icon = "🔴"
	case "stopping":
		icon = "🟡"
	}
	msg := fmt.Sprintf("%s <b>%s</b> — %s", icon, html.EscapeString(v.Slug), html.EscapeString(v.State))
	if v.State == "running" && v.RuntimePort > 0 {
		msg += fmt.Sprintf("\nПорт %d · /loc/%s/", v.RuntimePort, html.EscapeString(v.Slug))
	}
	if v.LastError != "" {
		msg += "\n" + html.EscapeString(v.LastError)
	}
	return msg
}

func (b *bot) statusText() string {
	sum := b.s.cl.Summary()
	st := sum.Local
	var sb strings.Builder
	fmt.Fprintf(&sb, "🖥 <b>%s</b> · %s/%s · %d CPU\n",
		html.EscapeString(st.Host.Hostname), st.Host.OS, st.Host.Arch, st.Host.CPUs)
	if st.Host.RAMTotalMB > 0 {
		fmt.Fprintf(&sb, "RAM: %d / %d МБ занято локациями (свободно %d МБ)\n",
			st.Alloc.RAMUsedMB, st.Host.RAMTotalMB, st.Host.RAMAvailableMB)
	} else {
		sb.WriteString("RAM: метрики недоступны\n")
	}
	fmt.Fprintf(&sb, "CPU: %.2f / %d ядер (квоты %.2f)\n",
		st.Alloc.CPUUsed, st.Host.CPUs, st.Alloc.CPUAllocated)
	fmt.Fprintf(&sb, "Локации: %d работает / %d всего\n", st.Running, st.Locations)
	fmt.Fprintf(&sb, "Аптайм демона: %s\n", fmtDur(st.DaemonUptimeSec))
	if st.Alloc.OvercommitRAM || st.Alloc.OvercommitCPU {
		sb.WriteString("⚠️ переподписка ресурсов на локальном хосте\n")
	}
	if len(sum.Nodes) > 0 {
		sb.WriteString("\n<b>Кластер:</b>\n")
		for _, n := range sum.Nodes {
			if n.Online && n.Status != nil {
				fmt.Fprintf(&sb, "🟢 %s · %s · RAM %d/%d МБ · %d/%d локаций\n",
					html.EscapeString(n.Name), n.Status.Host.Arch,
					n.Status.Alloc.RAMUsedMB, n.Status.Host.RAMTotalMB,
					n.Status.Running, n.Status.Locations)
			} else {
				fmt.Fprintf(&sb, "🔴 %s — офлайн (%s)\n",
					html.EscapeString(n.Name), html.EscapeString(n.Error))
			}
		}
		t := sum.Totals
		fmt.Fprintf(&sb, "\n<b>Итого:</b> %d/%d устройств онлайн · RAM %d/%d МБ · CPU %.2f/%d · локации %d/%d",
			t.Online, t.Nodes, t.RAMUsedMB, t.RAMTotalMB, t.CPUUsed, t.CPUTotal, t.Running, t.Locations)
	}
	return sb.String()
}

func (b *bot) listText() string {
	locs := b.s.m.Views()
	if len(locs) == 0 {
		return "Локаций нет. Создайте их в веб-консоли."
	}
	var sb strings.Builder
	sb.WriteString("<b>Локации:</b>\n")
	for i, l := range locs {
		if i >= 40 {
			fmt.Fprintf(&sb, "…и ещё %d\n", len(locs)-i)
			break
		}
		icon := "⏹"
		switch l.State {
		case "running":
			icon = "🟢"
		case "crashed":
			icon = "🔴"
		case "stopping":
			icon = "🟡"
		}
		port := "—"
		if l.State == "running" && l.RuntimePort > 0 {
			port = strconv.Itoa(l.RuntimePort)
		} else if l.Port > 0 {
			port = strconv.Itoa(l.Port)
		}
		fmt.Fprintf(&sb, "%s <b>%s</b> · %s · порт %s · RAM %.1f МБ · CPU %.2f\n",
			icon, html.EscapeString(l.Slug), html.EscapeString(l.State), port,
			float64(l.RAMBytes)/(1<<20), l.CPU)
	}
	return sb.String()
}

func (b *bot) logsText(slug string) string {
	lines, _, err := b.s.m.Logs(slug, 0, 20)
	if err != nil {
		return "⚠️ " + html.EscapeString(err.Error())
	}
	if len(lines) == 0 {
		return "Лог пуст: " + html.EscapeString(slug)
	}
	parts := make([]string, 0, len(lines))
	for _, l := range lines {
		parts = append(parts, l.Time.Local().Format("15:04:05")+"  "+l.Text)
	}
	return "<b>Логи " + html.EscapeString(slug) + "</b>\n" + preBlock(strings.Join(parts, "\n"), 3000)
}

func fmtDur(sec int64) string {
	if sec <= 0 {
		return "—"
	}
	d := sec / 86400
	h := sec % 86400 / 3600
	m := sec % 3600 / 60
	s := sec % 60
	if d > 0 {
		return fmt.Sprintf("%dд %dч %dм", d, h, m)
	}
	if h > 0 {
		return fmt.Sprintf("%dч %dм", h, m)
	}
	if m > 0 {
		return fmt.Sprintf("%dм %dс", m, s)
	}
	return fmt.Sprintf("%dс", s)
}
