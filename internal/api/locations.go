package api

// Обработчики локаций: CRUD, start/stop/restart, логи, файловый менеджер,
// экспорт/импорт zip-снапшотов и демо-локация. Роутинг и auth — в api.go.

import (
	"fmt"
	"log"
	"mime"
	"net/http"
	"path"
	"strconv"
	"time"

	"github.com/jocray/sil-cloud/internal/location"
)

func (a *API) handleList(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.m.Views())
}

func (a *API) handleGet(w http.ResponseWriter, r *http.Request) {
	v, err := a.m.View(r.PathValue("slug"))
	if err != nil {
		writeErr(w, errStatus(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (a *API) handleCreate(w http.ResponseWriter, r *http.Request) {
	var l location.Location
	if err := decodeJSON(w, r, &l); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	v, err := a.m.Create(l)
	if err != nil {
		writeErr(w, errStatus(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, v)
}

func (a *API) handleUpdate(w http.ResponseWriter, r *http.Request) {
	var p location.Patch
	if err := decodeJSON(w, r, &p); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	v, err := a.m.Update(r.PathValue("slug"), p)
	if err != nil {
		writeErr(w, errStatus(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (a *API) handleDelete(w http.ResponseWriter, r *http.Request) {
	if err := a.m.Delete(r.PathValue("slug")); err != nil {
		writeErr(w, errStatus(err), err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) handleStart(w http.ResponseWriter, r *http.Request)   { a.action(w, r, a.m.Start) }
func (a *API) handleStop(w http.ResponseWriter, r *http.Request)    { a.action(w, r, a.m.Stop) }
func (a *API) handleRestart(w http.ResponseWriter, r *http.Request) { a.action(w, r, a.m.Restart) }

func (a *API) action(w http.ResponseWriter, r *http.Request, fn func(string) error) {
	slug := r.PathValue("slug")
	if err := fn(slug); err != nil {
		writeErr(w, errStatus(err), err.Error())
		return
	}
	v, err := a.m.View(slug)
	if err != nil {
		writeErr(w, errStatus(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (a *API) handleLogs(w http.ResponseWriter, r *http.Request) {
	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	tail, _ := strconv.Atoi(r.URL.Query().Get("tail"))
	lines, last, err := a.m.Logs(r.PathValue("slug"), after, tail)
	if err != nil {
		writeErr(w, errStatus(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"lines": lines, "last_seq": last})
}

// ---------- файлы ----------

func (a *API) handleFiles(w http.ResponseWriter, r *http.Request) {
	files, err := a.m.Store().Files(r.PathValue("slug"))
	if err != nil {
		writeErr(w, errStatus(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": files})
}

func (a *API) handleUpload(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	r.Body = http.MaxBytesReader(w, r.Body, location.MaxFileSize+(1<<20))
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "некорректная загрузка: "+err.Error())
		return
	}
	defer func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}()
	f, fh, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "ожидается multipart-поле file")
		return
	}
	defer f.Close()
	rel := r.FormValue("path")
	if rel == "" {
		rel = fh.Filename
	}
	exec := r.FormValue("exec") == "1" || r.FormValue("exec") == "true"
	info, err := a.m.Store().SaveFile(slug, rel, f, exec)
	if err != nil {
		writeErr(w, errStatus(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, info)
}

func (a *API) handleDownload(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	name := r.PathValue("name")
	abs, err := a.m.Store().ResolveFile(slug, name)
	if err != nil {
		writeErr(w, errStatus(err), err.Error())
		return
	}
	f, err := openFile(abs)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition",
		mime.FormatMediaType("attachment", map[string]string{"filename": path.Base(name)}))
	http.ServeContent(w, r, path.Base(name), st.ModTime(), f)
}

func (a *API) handleFileExec(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Exec bool `json:"exec"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := a.m.Store().SetExec(r.PathValue("slug"), r.PathValue("name"), body.Exec); err != nil {
		writeErr(w, errStatus(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *API) handleFileDelete(w http.ResponseWriter, r *http.Request) {
	if err := a.m.Store().DeleteFile(r.PathValue("slug"), r.PathValue("name")); err != nil {
		writeErr(w, errStatus(err), err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------- снапшоты и демо ----------

func (a *API) handleExport(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	filename := fmt.Sprintf("sil-%s-%s.zip", slug, time.Now().Format("20060102-150405"))
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition",
		mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	cw := &countWriter{w: w}
	if err := a.m.Export(slug, cw); err != nil {
		if cw.n == 0 {
			writeErr(w, errStatus(err), err.Error())
			return
		}
		log.Printf("[sil] export %s: обрыв на середине архива: %v", slug, err)
		panic(http.ErrAbortHandler) // рвём соединение, чтобы клиент не получил битый zip
	}
}

func (a *API) handleImport(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, location.MaxSnapshotBytes+(1<<20))
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "некорректная загрузка: "+err.Error())
		return
	}
	defer func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}()
	f, fh, err := r.FormFile("snapshot")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "ожидается multipart-поле snapshot (.zip)")
		return
	}
	defer f.Close()
	v, err := a.m.Import(f, fh.Size)
	if err != nil {
		writeErr(w, errStatus(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, v)
}

func (a *API) handleDemo(w http.ResponseWriter, r *http.Request) {
	v, err := a.m.CreateDemo()
	if err != nil && v.Slug == "" {
		writeErr(w, errStatus(err), err.Error())
		return
	}
	// Если запуск не удался, локация всё равно создана: её состояние
	// (crashed + last_error) видно в ответе и на дашборде.
	writeJSON(w, http.StatusCreated, v)
}
