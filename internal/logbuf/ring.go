// Package logbuf — кольцевой буфер логов (io.Writer) и файловый лог с ротацией.
package logbuf

import (
	"bytes"
	"strings"
	"sync"
	"time"
)

const (
	maxLineBytes    = 4096
	maxPartialBytes = 64 * 1024
)

// Line — одна строка лога с монотонным seq для инкрементальной выборки.
type Line struct {
	Seq  int64     `json:"seq"`
	Time time.Time `json:"time"`
	Text string    `json:"text"`
}

// Ring — потокобезопасный кольцевой буфер последних N строк.
// Реализует io.Writer: режет поток по \n, склеивает частичные строки.
type Ring struct {
	mu      sync.Mutex
	buf     []Line
	head    int   // индекс следующей записи
	count   int   // заполнено ячеек
	nextSeq int64 // следующий seq (монотонный, не сбрасывается)
	partial []byte
}

func NewRing(capacity int) *Ring {
	if capacity <= 0 {
		capacity = 1000
	}
	return &Ring{buf: make([]Line, capacity), nextSeq: 1}
}

func (r *Ring) addLocked(text string) {
	if len(text) > maxLineBytes {
		text = text[:maxLineBytes] + " …[строка обрезана]"
	}
	r.buf[r.head] = Line{Seq: r.nextSeq, Time: time.Now().UTC(), Text: text}
	r.nextSeq++
	r.head = (r.head + 1) % len(r.buf)
	if r.count < len(r.buf) {
		r.count++
	}
}

// Append добавляет готовую строку (используется для событий оркестратора).
func (r *Ring) Append(text string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.addLocked(text)
}

func (r *Ring) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	total := len(p)
	for len(p) > 0 {
		i := bytes.IndexByte(p, '\n')
		if i < 0 {
			r.partial = append(r.partial, p...)
			if len(r.partial) > maxPartialBytes {
				r.emitPartialLocked()
			}
			break
		}
		r.partial = append(r.partial, p[:i]...)
		r.emitPartialLocked()
		p = p[i+1:]
	}
	return total, nil
}

func (r *Ring) emitPartialLocked() {
	line := strings.TrimRight(string(r.partial), "\r")
	r.partial = r.partial[:0]
	r.addLocked(line)
}

// Flush выталкивает незавершённую строку (вызывается после выхода процесса).
func (r *Ring) Flush() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.partial) > 0 {
		r.emitPartialLocked()
	}
}

// Tail возвращает строки с seq > after (after=0 — весь буфер), не более max
// последних, и текущий максимальный seq. Клиент опрашивает с after=lastSeq.
func (r *Ring) Tail(after int64, max int) ([]Line, int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	last := r.nextSeq - 1
	start := r.head - r.count
	if start < 0 {
		start += len(r.buf)
	}
	out := make([]Line, 0, r.count)
	for k := 0; k < r.count; k++ {
		ln := r.buf[(start+k)%len(r.buf)]
		if ln.Seq > after {
			out = append(out, ln)
		}
	}
	if max > 0 && len(out) > max {
		out = out[len(out)-max:]
	}
	return out, last
}

func (r *Ring) LastSeq() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.nextSeq - 1
}
