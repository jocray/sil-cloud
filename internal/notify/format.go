package notify

// Форматирование уведомлений: эмодзи по типу события, безопасный HTML
// и обрезка сырого текста до экранирования (разметка остаётся валидной).

import (
	"fmt"
	"html"
	"strings"

	"github.com/jocray/sil-cloud/internal/manager"
)

func kindEmoji(kind string) string {
	switch kind {
	case "crash":
		return "🔴"
	case "oom":
		return "🧨"
	case "restart":
		return "🔁"
	case "error":
		return "⚠️"
	case "node_offline":
		return "📴"
	case "node_online":
		return "📶"
	case "stop":
		return "⏹"
	case "start":
		return "▶️"
	case "throttle":
		return "🐢"
	default:
		return "🔔"
	}
}

// formatEvent собирает HTML-сообщение о событии (+ хвост лога для crash/oom).
func formatEvent(ev manager.Event, logs []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s <b>SIL Cloud · %s</b>\n", kindEmoji(ev.Kind), html.EscapeString(ev.Kind))
	if ev.Slug != "" {
		fmt.Fprintf(&b, "Локация: <b>%s</b>\n", html.EscapeString(ev.Slug))
	}
	fmt.Fprintf(&b, "%s\n", html.EscapeString(ev.Message))
	fmt.Fprintf(&b, "<i>%s</i>", ev.Time.Local().Format("02.01.2006 15:04:05"))
	if len(logs) > 0 {
		b.WriteString("\n\n<b>Последние строки лога:</b>\n")
		b.WriteString(preBlock(strings.Join(logs, "\n"), 2500))
	}
	return b.String()
}

// preBlock обрезает сырой текст по рунам и только потом экранирует —
// так HTML-разметка сообщения гарантированно остаётся валидной.
func preBlock(text string, limit int) string {
	if r := []rune(text); len(r) > limit {
		text = string(r[:limit]) + " …"
	}
	return "<pre>" + html.EscapeString(text) + "</pre>"
}
