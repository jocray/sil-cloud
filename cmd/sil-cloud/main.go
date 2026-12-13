// SIL Cloud — персональный микро-оркестратор (JOCRAY Lab).
// Точка входа: демон (serve / без подкоманды) и CLI-клиент к локальному демону.
package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/jocray/sil-cloud/app"
	"github.com/jocray/sil-cloud/internal/api"
	"github.com/jocray/sil-cloud/internal/cli"
	"github.com/jocray/sil-cloud/internal/cluster"
	"github.com/jocray/sil-cloud/internal/config"
	"github.com/jocray/sil-cloud/internal/demoserver"
	"github.com/jocray/sil-cloud/internal/manager"
	"github.com/jocray/sil-cloud/internal/notify"
)

func main() {
	os.Exit(run())
}

func run() int {
	args := os.Args[1:]
	if len(args) > 0 {
		switch args[0] {
		case "list", "start", "stop", "restart", "logs", "status":
			return cli.Run(args)
		case "demo-server":
			return demoserver.Run(args[1:])
		case "serve":
			return serve(args[1:])
		case "version", "--version", "-v":
			fmt.Printf("SIL Cloud %s (%s/%s, %s)\n",
				config.Version, runtime.GOOS, runtime.GOARCH, runtime.Version())
			return 0
		case "help", "--help", "-h":
			usage()
			return 0
		}
	}
	return serve(args)
}

func usage() {
	fmt.Print(`SIL Cloud — персональный микро-оркестратор (JOCRAY Lab)

Запуск демона (веб-консоль + API + reverse proxy):
  sil-cloud [serve] [--data ./sil-data] [--listen 127.0.0.1:8080]
            [--token СЕКРЕТ] [--port-base 9001] [--grace 10]

CLI (обращается к запущенному демону):
  sil-cloud list                     список локаций и их состояние
  sil-cloud status                   метрики хоста и сводка
  sil-cloud start <slug>             запустить локацию
  sil-cloud stop <slug>              остановить локацию
  sil-cloud restart <slug>           перезапустить локацию
  sil-cloud logs <slug> [-n 200] [-f]  логи (с живым просмотром)

Кластер и интеграции:
  Удалённые устройства, Telegram-бот и Webhook настраиваются в консоли
  («⚙ Настройки») и хранятся в <data>/settings.json (права 0600).
  API: GET/PUT /api/settings, GET /api/cluster, POST /api/nodes/test,
  POST /api/settings/test-notify.
  Запросы к удалённому узлу: заголовок X-SIL-Node: <id> или ?node=<id>.

Прочее:
  sil-cloud version                  версия
  sil-cloud help                     эта справка

Переменные окружения: SIL_DATA, SIL_LISTEN, SIL_TOKEN.
Целевые платформы: linux/amd64, linux/arm64 (включая Android/Termux).
`)
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func serve(args []string) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	dataDir := fs.String("data", envOr("SIL_DATA", "./sil-data"), "директория данных SIL")
	listen := fs.String("listen", envOr("SIL_LISTEN", "127.0.0.1:8080"), "адрес веб-консоли и API")
	token := fs.String("token", os.Getenv("SIL_TOKEN"), "токен защиты консоли/API (пусто = без защиты)")
	portBase := fs.Int("port-base", 9001, "первый порт диапазона локаций")
	grace := fs.Int("grace", 10, "таймаут graceful-остановки локации, секунд")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	abs, err := filepath.Abs(*dataDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Ошибка пути данных: %v\n", err)
		return 1
	}
	if *portBase < 1024 || *portBase > 65000 {
		fmt.Fprintln(os.Stderr, "Ошибка: --port-base должен быть в диапазоне 1024..65000")
		return 1
	}
	if *grace < 1 {
		*grace = 1
	}

	cfg := config.Daemon{
		DataDir:  abs,
		Listen:   *listen,
		Token:    *token,
		PortBase: *portBase,
		GraceSec: *grace,
	}

	settings, err := config.OpenSettings(cfg.DataDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Ошибка настроек: %v\n", err)
		return 1
	}
	mgr, err := manager.New(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Ошибка инициализации менеджера: %v\n", err)
		return 1
	}
	cl := cluster.New(settings, mgr)
	nt := notify.New(settings, mgr, cl)

	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Не удалось занять адрес %s: %v\n", cfg.Listen, err)
		return 1
	}

	rt := config.Runtime{
		Addr:      clientAddr(ln.Addr().String()),
		PID:       os.Getpid(),
		Token:     cfg.Token,
		Version:   config.Version,
		StartedAt: time.Now().UTC(),
	}
	if err := config.WriteRuntime(cfg, rt); err != nil {
		fmt.Fprintf(os.Stderr, "Предупреждение: не записан runtime-файл (CLI может не найти демон): %v\n", err)
	} else {
		defer config.RemoveRuntime(cfg)
	}

	srv := &http.Server{
		Handler: api.NewWithExtensions(mgr, cfg, app.Static(), api.Extensions{
			Settings: settings,
			Cluster:  cl,
			Notify:   nt,
		}),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			fmt.Fprintf(os.Stderr, "HTTP-сервер: %v\n", err)
		}
	}()

	cl.Run()
	nt.Run()
	mgr.Boot()

	st := settings.Get()
	fmt.Printf("SIL Cloud %s — JOCRAY Lab\n", config.Version)
	fmt.Printf("  Данные:   %s\n", cfg.DataDir)
	fmt.Printf("  Консоль:  http://%s/\n", rt.Addr)
	fmt.Printf("  Кластер:  %d удалённых узлов (опрос каждые 5с)\n", len(st.Nodes))
	if st.Telegram.Enabled && st.Telegram.BotToken != "" {
		fmt.Printf("  Telegram: бот включён (chat_id %d)\n", st.Telegram.ChatID)
	}
	if st.Webhook.Enabled && st.Webhook.URL != "" {
		fmt.Println("  Webhook:  включён")
	}
	if cfg.Token != "" {
		fmt.Println("  Защита:   токен включён (консоль, API и /loc/ закрыты)")
	} else if !isLoopbackAddr(ln.Addr().String()) {
		fmt.Println("  ВНИМАНИЕ: консоль открыта в сеть без токена. Задайте --token или SIL_TOKEN.")
	}
	fmt.Println("  Остановка: Ctrl+C (повторный — принудительно)")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	<-ctx.Done()
	stop() // восстанавливаем обработчики: второй Ctrl+C завершит процесс сразу

	fmt.Println("\nОстанавливаю SIL Cloud…")
	shCtx, cancel := context.WithTimeout(context.Background(),
		time.Duration(cfg.GraceSec)*time.Second+5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shCtx)
	nt.Close()
	cl.Close()
	mgr.Shutdown(time.Duration(cfg.GraceSec) * time.Second)
	fmt.Println("Все локации остановлены. До встречи.")
	return 0
}

// clientAddr приводит адрес слушателя к адресу, по которому его достанет CLI.
func clientAddr(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	switch host {
	case "", "0.0.0.0", "::", "[::]":
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}

func isLoopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return true
	}
	switch host {
	case "127.0.0.1", "::1", "localhost":
		return true
	}
	return false
}