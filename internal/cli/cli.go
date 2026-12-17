// Package cli — тонкий CLI-клиент к локальному демону.
// Адрес и токен берутся из sil-data/daemon.json (права 0600),
// либо переопределяются флагами --api / --token.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/jocray/sil-cloud/internal/config"
	"github.com/jocray/sil-cloud/internal/manager"
)

type client struct {
	base  string
	token string
	hc    *http.Client
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func Run(args []string) int {
	cmd := args[0]
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	dataDir := fs.String("data", envOr("SIL_DATA", "./sil-data"), "директория данных демона")
	apiAddr := fs.String("api", "", "адрес демона host:port (вместо daemon.json)")
	token := fs.String("token", os.Getenv("SIL_TOKEN"), "токен API")
	var tail int
	fs.IntVar(&tail, "n", 200, "число строк лога")
	fs.IntVar(&tail, "tail", 200, "то же, что -n")
	var follow bool
	fs.BoolVar(&follow, "f", false, "следить за логом (live)")
	fs.BoolVar(&follow, "follow", false, "то же, что -f")

	flagArgs, positional := splitArgs(args[1:])
	if err := fs.Parse(flagArgs); err != nil {
		return 2
	}

	c, err := newClient(*dataDir, *apiAddr, *token)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Ошибка:", err)
		return 1
	}

	switch cmd {
	case "list":
		return c.cmdList()
	case "status":
		return c.cmdStatus()
	case "start", "stop", "restart":
		if len(positional) != 1 {
			fmt.Fprintf(os.Stderr, "Использование: sil-cloud %s <slug>\n", cmd)
			return 2
		}
		return c.cmdAction(cmd, positional[0])
	case "logs":
		if len(positional) != 1 {
			fmt.Fprintln(os.Stderr, "Использование: sil-cloud logs <slug> [-n 200] [-f]")
			return 2
		}
		return c.cmdLogs(positional[0], tail, follow)
	}
	fmt.Fprintln(os.Stderr, "Неизвестная команда:", cmd)
	return 2
}

// splitArgs позволяет флагам стоять и до, и после позиционных аргументов
// (stdlib flag останавливается на первом не-флаге).
func splitArgs(args []string) (flags, positional []string) {
	valueFlags := map[string]bool{
		"-n": true, "--n": true, "-tail": true, "--tail": true,
		"-data": true, "--data": true, "-api": true, "--api": true,
		"-token": true, "--token": true,
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "-") {
			flags = append(flags, a)
			if valueFlags[a] && !strings.Contains(a, "=") && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		positional = append(positional, a)
	}
	return flags, positional
}

func newClient(dataDir, apiAddr, token string) (*client, error) {
	abs, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, err
	}
	rt, rtErr := config.ReadRuntime(abs)
	addr := apiAddr
	tok := token
	if addr == "" {
		if rtErr != nil {
			return nil, rtErr
		}
		addr = rt.Addr
	}
	if tok == "" {
		tok = rt.Token
	}
	return &client{
		base:  "http://" + addr,
		token: tok,
		hc:    &http.Client{Timeout: 15 * time.Second},
	}, nil
}

func (c *client) do(method, p string, body io.Reader, out any) error {
	req, err := http.NewRequest(method, c.base+p, body)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return fmt.Errorf("нет связи с демоном (%s): %v — запущен ли `sil-cloud serve`?", c.base, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent {
		return nil
	}
	if resp.StatusCode >= 400 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&e)
		if e.Error == "" {
			e.Error = resp.Status
		}
		return errors.New(e.Error)
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

var stateRu = map[string]string{
	manager.StateRunning:  "работает",
	manager.StateStopped:  "остановлена",
	manager.StateStopping: "остановка…",
	manager.StateCrashed:  "авария",
}

func (c *client) cmdList() int {
	var locs []manager.LocationView
	if err := c.do("GET", "/api/locations", nil, &locs); err != nil {
		fmt.Fprintln(os.Stderr, "Ошибка:", err)
		return 1
	}
	if len(locs) == 0 {
		fmt.Println("Локаций нет. Создайте их в веб-консоли или через API.")
		return 0
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "SLUG\tИМЯ\tСОСТОЯНИЕ\tПОРТ\tRAM МБ (исп/лимит)\tCPU (исп/квота)\tАПТАЙМ\tРЕСТАРТЫ")
	for _, l := range locs {
		port := "—"
		if l.State == manager.StateRunning && l.RuntimePort > 0 {
			port = strconv.Itoa(l.RuntimePort)
		} else if l.Port > 0 {
			port = strconv.Itoa(l.Port)
		}
		ramLimit := "∞"
		if l.MaxRAMMB > 0 {
			ramLimit = strconv.Itoa(l.MaxRAMMB)
		}
		cpuLimit := "∞"
		if l.MaxCPU > 0 {
			cpuLimit = strconv.FormatFloat(l.MaxCPU, 'f', 2, 64)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%.1f/%s\t%.2f/%s\t%s\t%d\n",
			l.Slug, l.Name, stateRu[l.State], port,
			float64(l.RAMBytes)/(1<<20), ramLimit,
			l.CPU, cpuLimit, fmtDur(l.UptimeSec), l.Restarts)
	}
	_ = tw.Flush()
	return 0
}

func (c *client) cmdStatus() int {
	var st manager.StatusView
	if err := c.do("GET", "/api/status", nil, &st); err != nil {
		fmt.Fprintln(os.Stderr, "Ошибка:", err)
		return 1
	}
	fmt.Printf("SIL Cloud %s — демон работает (аптайм %s)\n", st.Version, fmtDur(st.DaemonUptimeSec))
	fmt.Printf("Хост:    %s · %s/%s · ядро %s\n", st.Host.Hostname, st.Host.OS, st.Host.Arch, st.Host.Kernel)
	fmt.Printf("CPU:     %d ядер · %s · load %.2f %.2f %.2f\n",
		st.Host.CPUs, st.Host.CPUModel, st.Host.Load1, st.Host.Load5, st.Host.Load15)
	if st.Host.RAMTotalMB > 0 {
		fmt.Printf("RAM:     всего %d МБ · доступно %d МБ\n", st.Host.RAMTotalMB, st.Host.RAMAvailableMB)
	} else {
		fmt.Println("RAM:     метрики недоступны")
	}
	fmt.Printf("Нарезка: RAM %d МБ зарезервировано (реально %d МБ) · CPU %.2f из %d (реально %.2f)\n",
		st.Alloc.RAMAllocatedMB, st.Alloc.RAMUsedMB, st.Alloc.CPUAllocated, st.Alloc.CPUTotal, st.Alloc.CPUUsed)
	if st.Alloc.OvercommitRAM {
		fmt.Println("ВНИМАНИЕ: переподписка RAM — сумма лимитов больше памяти хоста")
	}
	if st.Alloc.OvercommitCPU {
		fmt.Println("ВНИМАНИЕ: переподписка CPU — сумма квот больше числа ядер")
	}
	fmt.Printf("Локации: %d работает / %d всего\n", st.Running, st.Locations)
	if st.Host.Termux {
		fmt.Println("Среда:   Android/Termux")
	}
	return 0
}

func (c *client) cmdAction(action, slug string) int {
	var v manager.LocationView
	if err := c.do("POST", "/api/locations/"+slug+"/"+action, nil, &v); err != nil {
		fmt.Fprintln(os.Stderr, "Ошибка:", err)
		return 1
	}
	msg := fmt.Sprintf("%s: %s", v.Slug, stateRu[v.State])
	if v.State == manager.StateRunning && v.RuntimePort > 0 {
		msg += fmt.Sprintf(" (порт %d, /loc/%s/)", v.RuntimePort, v.Slug)
	}
	if v.LastError != "" {
		msg += " — " + v.LastError
	}
	fmt.Println(msg)
	return 0
}

func (c *client) cmdLogs(slug string, tail int, follow bool) int {
	var resp struct {
		Lines []struct {
			Seq  int64     `json:"seq"`
			Time time.Time `json:"time"`
			Text string    `json:"text"`
		} `json:"lines"`
		LastSeq int64 `json:"last_seq"`
	}
	p := fmt.Sprintf("/api/locations/%s/logs?tail=%d", slug, tail)
	if err := c.do("GET", p, nil, &resp); err != nil {
		fmt.Fprintln(os.Stderr, "Ошибка:", err)
		return 1
	}
	printLines(resp.Lines)
	if !follow {
		return 0
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	after := resp.LastSeq
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return 0
		case <-ticker.C:
			var next struct {
				Lines []struct {
					Seq  int64     `json:"seq"`
					Time time.Time `json:"time"`
					Text string    `json:"text"`
				} `json:"lines"`
				LastSeq int64 `json:"last_seq"`
			}
			p := fmt.Sprintf("/api/locations/%s/logs?after=%d&tail=1000", slug, after)
			if err := c.do("GET", p, nil, &next); err != nil {
				fmt.Fprintln(os.Stderr, "Ошибка:", err)
				return 1
			}
			printLines(next.Lines)
			if next.LastSeq > after {
				after = next.LastSeq
			}
		}
	}
}

func printLines(lines []struct {
	Seq  int64     `json:"seq"`
	Time time.Time `json:"time"`
	Text string    `json:"text"`
}) {
	for _, l := range lines {
		fmt.Printf("%s  %s\n", l.Time.Local().Format("15:04:05"), l.Text)
	}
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
