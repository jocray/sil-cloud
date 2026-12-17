package notify

// HTTP-транспорт уведомлений: отправка сообщений в Telegram,
// JSON POST на webhook и синхронная проверка обоих каналов.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jocray/sil-cloud/internal/cluster"
	"github.com/jocray/sil-cloud/internal/config"
	"github.com/jocray/sil-cloud/internal/manager"
)

const (
	tgAPI       = "https://api.telegram.org/bot"
	maxMsgRunes = 3800
)

// sendMessage отправляет HTML-сообщение в Telegram; при обрезке уходит plain text.
func (s *Service) sendMessage(token string, chatID int64, text string) error {
	parseMode := "HTML"
	if r := []rune(text); len(r) > maxMsgRunes {
		// Обрезка может разорвать разметку — отдаём plain text.
		text = string(r[:maxMsgRunes]) + " …[обрезано]"
		parseMode = ""
	}
	form := url.Values{}
	form.Set("chat_id", strconv.FormatInt(chatID, 10))
	form.Set("text", text)
	form.Set("disable_web_page_preview", "true")
	if parseMode != "" {
		form.Set("parse_mode", parseMode)
	}
	req, err := http.NewRequest("POST", tgAPI+token+"/sendMessage", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := s.hc.Do(req)
	if err != nil {
		return fmt.Errorf("telegram: %v", err)
	}
	defer resp.Body.Close()
	var out struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out)
	if !out.OK {
		if out.Description == "" {
			out.Description = resp.Status
		}
		return fmt.Errorf("telegram: %s", out.Description)
	}
	return nil
}

// postWebhook — JSON POST события на внешний URL; HTTP >= 300 считается ошибкой.
func (s *Service) postWebhook(u string, payload any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequest("POST", u, bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf("webhook: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "SIL-Cloud/"+config.Version)
	resp, err := s.hc.Do(req)
	if err != nil {
		return fmt.Errorf("webhook: %v", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("webhook: HTTP %s", resp.Status)
	}
	return nil
}

// Test — синхронная проверка обоих каналов (POST /api/settings/test-notify).
func (s *Service) Test() map[string]string {
	st := s.settings.Get()
	res := map[string]string{"telegram": "выключен", "webhook": "выключен"}
	if st.Telegram.Enabled {
		switch {
		case st.Telegram.BotToken == "":
			res["telegram"] = "не задан Bot Token"
		case st.Telegram.ChatID == 0:
			res["telegram"] = "не задан Chat ID"
		default:
			text := fmt.Sprintf("🔔 <b>SIL Cloud %s</b>\nТестовое уведомление: канал связи работает.",
				html.EscapeString(config.Version))
			if err := s.sendMessage(st.Telegram.BotToken, st.Telegram.ChatID, text); err != nil {
				res["telegram"] = "ошибка: " + err.Error()
			} else {
				res["telegram"] = "ok"
			}
		}
	}
	if st.Webhook.Enabled {
		if st.Webhook.URL == "" {
			res["webhook"] = "не задан URL"
		} else {
			payload := map[string]any{
				"source":  "sil-cloud",
				"version": config.Version,
				"node":    cluster.LocalID,
				"sent_at": time.Now().UTC(),
				"event": manager.Event{
					Seq:     s.m.LastEventSeq(),
					Time:    time.Now().UTC(),
					Kind:    "test",
					Message: "тестовое уведомление из консоли SIL Cloud",
				},
			}
			if err := s.postWebhook(st.Webhook.URL, payload); err != nil {
				res["webhook"] = "ошибка: " + err.Error()
			} else {
				res["webhook"] = "ok"
			}
		}
	}
	return res
}
