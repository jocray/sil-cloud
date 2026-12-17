// Package demoserver — встроенный тестовый микро-сервер SIL Cloud.
// Запускается тем же бинарником (`sil-cloud demo-server`) внутри демо-локации,
// поэтому демо работает без каких-либо внешних файлов. Все ссылки относительные,
// чтобы страница одинаково работала и на прямом порту, и через /loc/<slug>/.
package demoserver

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func Run(args []string) int {
	fs := flag.NewFlagSet("demo-server", flag.ContinueOnError)
	portFlag := fs.Int("port", 0, "порт (по умолчанию берётся из SIL_PORT)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	port := *portFlag
	if port == 0 {
		port, _ = strconv.Atoi(os.Getenv("SIL_PORT"))
	}
	if port == 0 {
		port = 9001
	}

	name := envOr("SIL_LOCATION_NAME", "Демо-локация")
	slug := envOr("SIL_LOCATION_SLUG", "demo")
	host, _ := os.Hostname()
	start := time.Now()
	var reqs atomic.Uint64

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintln(w, "ok")
	})
	mux.HandleFunc("/api/info", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"name":       name,
			"slug":       slug,
			"port":       port,
			"pid":        os.Getpid(),
			"hostname":   host,
			"arch":       runtime.GOARCH,
			"go":         runtime.Version(),
			"uptime_sec": int64(time.Since(start).Seconds()),
			"ram_mb":     selfRAMMB(),
			"requests":   reqs.Load(),
			"time":       time.Now().UTC().Format(time.RFC3339),
		})
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		page := strings.NewReplacer(
			"%%NAME%%", name,
			"%%SLUG%%", slug,
			"%%PORT%%", strconv.Itoa(port),
			"%%PID%%", strconv.Itoa(os.Getpid()),
			"%%HOST%%", host,
			"%%ARCH%%", runtime.GOARCH,
		).Replace(pageHTML)
		_, _ = w.Write([]byte(page))
	})

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqs.Add(1)
		mux.ServeHTTP(w, r)
	})

	addr := fmt.Sprintf("127.0.0.1:%d", port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "demo: не удалось занять %s: %v\n", addr, err)
		return 1
	}
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}

	fmt.Printf("demo-сервер SIL запущен: http://%s/ (локация %q, slug=%s)\n", addr, name, slug)
	fmt.Printf("проверка через прокси: /loc/%s/ — ссылки на странице относительные\n", slug)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() { _ = srv.Serve(ln) }()
	<-ctx.Done()

	shCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = srv.Shutdown(shCtx)
	fmt.Println("demo-сервер остановлен корректно (graceful)")
	return 0
}

// selfRAMMB — собственный RSS из /proc/self/status (best-effort).
func selfRAMMB() float64 {
	if runtime.GOOS != "linux" {
		return 0
	}
	b, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(b), "\n") {
		if !strings.HasPrefix(line, "VmRSS:") {
			continue
		}
		f := strings.Fields(line)
		if len(f) >= 2 {
			if kb, err := strconv.ParseUint(f[1], 10, 64); err == nil {
				return float64(kb) / 1024
			}
		}
	}
	return 0
}

const pageHTML = `<!DOCTYPE html>
<html lang="ru">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="dark">
<meta name="theme-color" content="#050505">
<title>SIL demo — %%NAME%%</title>
<style>
:root{color-scheme:dark}
*{box-sizing:border-box;margin:0;padding:0}
body{font-family:system-ui,-apple-system,"Segoe UI",Roboto,sans-serif;
background:#050505;color:#ffffff;min-height:100vh;display:flex;
align-items:center;justify-content:center;padding:20px}
.card{max-width:560px;width:100%;background:#0d0d0f;border:1px solid rgba(255,255,255,0.1);
border-radius:18px;padding:28px;box-shadow:0 24px 80px rgba(0,0,0,0.6)}
.badge{display:inline-block;background:#ffffff;color:#050505;font-size:12px;
font-weight:700;padding:3px 10px;border-radius:999px;letter-spacing:.4px}
h1{font-size:22px;margin:12px 0 4px}
.sub{color:#8e8e93;font-size:13px;margin-bottom:20px}
.grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(150px,1fr));gap:10px}
.cell{background:#08080a;border:1px solid rgba(255,255,255,0.08);border-radius:12px;padding:12px}
.cell b{display:block;font-size:16px;color:#ffffff;margin-top:2px;word-break:break-all}
.cell span{font-size:11px;color:#8e8e93;text-transform:uppercase;letter-spacing:.5px}
.foot{margin-top:20px;font-size:12px;color:#8e8e93;line-height:1.6}
.dot{display:inline-block;width:8px;height:8px;border-radius:50%;background:#32d74b;
box-shadow:0 0 8px rgba(50,215,75,0.55);margin-right:6px;animation:p 2s infinite}
@keyframes p{50%{opacity:.35}}
a{color:#ffffff;border-bottom:1px solid rgba(255,255,255,0.28);text-decoration:none}
a:hover{border-bottom-color:#ffffff}
</style>
</head>
<body>
<div class="card">
<span class="badge">SIL CLOUD • ДЕМО</span>
<h1>%%NAME%%</h1>
<div class="sub"><span class="dot"></span><span id="st">работает</span> · slug: <b>%%SLUG%%</b></div>
<div class="grid">
<div class="cell"><span>Порт</span><b>%%PORT%%</b></div>
<div class="cell"><span>PID</span><b>%%PID%%</b></div>
<div class="cell"><span>Хост</span><b>%%HOST%%</b></div>
<div class="cell"><span>Архитектура</span><b>%%ARCH%%</b></div>
<div class="cell"><span>Аптайм</span><b id="up">—</b></div>
<div class="cell"><span>RAM процесса</span><b id="ram">—</b></div>
<div class="cell"><span>Запросов</span><b id="rq">—</b></div>
<div class="cell"><span>Время (UTC)</span><b id="tm">—</b></div>
</div>
<div class="foot">
Эта страница запущена внутри локации SIL Cloud встроенным микро-сервером —
без внешних файлов. Откройте её через прокси <a href="/loc/%%SLUG%%/">/loc/%%SLUG%%/</a>
или напрямую по порту. Проверка живости: <a href="healthz">healthz</a>.
</div>
</div>
<script>
function fmtUp(s){var d=Math.floor(s/86400),h=Math.floor(s%86400/3600),
m=Math.floor(s%3600/60),x=s%60,r='';if(d)r+=d+'д ';if(h||d)r+=h+'ч ';
r+=m+'м '+x+'с';return r;}
async function tick(){try{
var r=await fetch('api/info');var j=await r.json();
document.getElementById('up').textContent=fmtUp(j.uptime_sec);
document.getElementById('ram').textContent=j.ram_mb?j.ram_mb.toFixed(1)+' МБ':'н/д';
document.getElementById('rq').textContent=j.requests;
document.getElementById('tm').textContent=j.time.replace('T',' ').replace('Z','');
document.getElementById('st').textContent='работает';
}catch(e){document.getElementById('st').textContent='нет связи';}}
setInterval(tick,2000);tick();
</script>
</body>
</html>`
