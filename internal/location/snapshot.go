package location

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	snapshotFormat  = "sil-cloud-snapshot"
	snapshotVersion = 1
	snapshotMeta    = "snapshot.json"
	snapshotFiles   = "files/"
)

// Snapshot — метаданные zip-снапшота локации.
type Snapshot struct {
	Format     string    `json:"format"`
	Version    int       `json:"version"`
	ExportedAt time.Time `json:"exported_at"`
	Location   Location  `json:"location"`
}

// Export пишет zip: snapshot.json + files/** (только regular-файлы,
// симлинки и спецфайлы исключаются; бит исполнения сохраняется).
func Export(w io.Writer, l Location, filesDir string) error {
	zw := zip.NewWriter(w)

	meta := Snapshot{
		Format:     snapshotFormat,
		Version:    snapshotVersion,
		ExportedAt: time.Now().UTC(),
		Location:   l,
	}
	mh := &zip.FileHeader{Name: snapshotMeta, Method: zip.Deflate}
	mh.SetMode(0o644)
	mh.Modified = time.Now()
	mw, err := zw.CreateHeader(mh)
	if err != nil {
		return err
	}
	if err := json.NewEncoder(mw).Encode(meta); err != nil {
		return err
	}

	total := int64(0)
	err = filepath.WalkDir(filesDir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil // файл исчез во время экспорта (локация работает) — пропускаем
			}
			return err
		}
		if p == filesDir || d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		total += info.Size()
		if total > MaxSnapshotBytes {
			return fmt.Errorf("%w: содержимое локации больше %d МБ", ErrInvalid, MaxSnapshotBytes>>20)
		}
		rel, err := filepath.Rel(filesDir, p)
		if err != nil {
			return err
		}
		fh := &zip.FileHeader{
			Name:     snapshotFiles + filepath.ToSlash(rel),
			Method:   zip.Deflate,
			Modified: info.ModTime(),
		}
		if info.Mode()&0o111 != 0 {
			fh.SetMode(0o755)
		} else {
			fh.SetMode(0o644)
		}
		fw, err := zw.CreateHeader(fh)
		if err != nil {
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		_, copyErr := io.Copy(fw, f)
		_ = f.Close()
		return copyErr
	})
	if err != nil {
		_ = zw.Close()
		return err
	}
	return zw.Close()
}

// Import разворачивает снапшот в новую локацию.
// resolve подбирает свободный slug (вызывается БЕЗ удержания блокировки Store,
// чтобы колбэк менеджера не создавал циклов блокировок).
// Безопасность: анти-zip-slip, запрет симлинков, лимиты размеров и числа файлов;
// при любой ошибке частично созданная директория удаляется.
// Порт сбрасывается на автоподбор, auto_start гасится: импортированный код
// не должен запускаться сам по себе.
func Import(s *Store, r io.ReaderAt, size int64, resolve func(base string) string) (l Location, err error) {
	if size <= 0 || size > MaxSnapshotBytes {
		return Location{}, fmt.Errorf("%w: размер снапшота вне диапазона 1..%d МБ", ErrInvalid, MaxSnapshotBytes>>20)
	}
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return Location{}, fmt.Errorf("%w: не удалось открыть zip: %v", ErrInvalid, err)
	}

	var metaFile *zip.File
	for _, f := range zr.File {
		if f.Name == snapshotMeta && !f.FileInfo().IsDir() {
			metaFile = f
			break
		}
	}
	if metaFile == nil {
		return Location{}, fmt.Errorf("%w: в архиве нет %s", ErrInvalid, snapshotMeta)
	}
	rc, err := metaFile.Open()
	if err != nil {
		return Location{}, err
	}
	var meta Snapshot
	decErr := json.NewDecoder(io.LimitReader(rc, 1<<20)).Decode(&meta)
	_ = rc.Close()
	if decErr != nil {
		return Location{}, fmt.Errorf("%w: повреждён %s: %v", ErrInvalid, snapshotMeta, decErr)
	}
	if meta.Format != snapshotFormat || meta.Version != snapshotVersion {
		return Location{}, errors.New("неизвестный формат снапшота (ожидается sil-cloud-snapshot v1)")
	}

	l = meta.Location
	l.Name = strings.TrimSpace(l.Name)
	if l.Name == "" {
		l.Name = "Импортированная локация"
	}
	if len([]rune(l.Name)) > 100 {
		l.Name = string([]rune(l.Name)[:100])
	}
	base := l.Slug
	if !ValidSlug(base) {
		base = Slugify(l.Name)
	}
	l.Slug = resolve(base)
	l.Port = 0
	l.AutoStart = false
	if l.MaxRAMMB < 0 {
		l.MaxRAMMB = 0
	}
	if l.MaxCPU < 0 || l.MaxCPU > 1024 {
		l.MaxCPU = 0
	}
	env, err := sanitizeEnv(l.Env)
	if err != nil {
		return Location{}, err
	}
	l.Env = env
	now := time.Now().UTC()
	l.CreatedAt = now
	l.UpdatedAt = now

	if _, err := s.createNormalized(l); err != nil {
		return Location{}, err
	}
	defer func() {
		if err != nil {
			s.mu.Lock()
			delete(s.locs, l.Slug)
			s.mu.Unlock()
			_ = os.RemoveAll(s.Dir(l.Slug))
		}
	}()

	root := s.FilesDir(l.Slug)
	total := int64(0)
	count := 0
	for _, f := range zr.File {
		if f.Name == snapshotMeta {
			continue
		}
		name := filepath.ToSlash(filepath.Clean(f.Name))
		if f.FileInfo().IsDir() {
			continue
		}
		count++
		if count > MaxSnapshotFiles {
			err = fmt.Errorf("%w: больше %d файлов в снапшоте", ErrInvalid, MaxSnapshotFiles)
			return Location{}, err
		}
		if f.Mode()&os.ModeSymlink != 0 || !f.Mode().IsRegular() {
			err = fmt.Errorf("%w: недопустимый тип записи %q (симлинки запрещены)", ErrBadPath, f.Name)
			return Location{}, err
		}
		if !strings.HasPrefix(name, snapshotFiles) {
			err = fmt.Errorf("%w: запись вне files/: %q", ErrBadPath, f.Name)
			return Location{}, err
		}
		rel, pathErr := safeRelPath(strings.TrimPrefix(name, snapshotFiles))
		if pathErr != nil {
			err = pathErr
			return Location{}, err
		}
		if f.UncompressedSize64 > MaxFileSize {
			err = fmt.Errorf("%w: файл %q больше %d МБ", ErrInvalid, rel, MaxFileSize>>20)
			return Location{}, err
		}
		total += int64(f.UncompressedSize64)
		if total > MaxSnapshotBytes {
			err = fmt.Errorf("%w: распакованный объём больше %d МБ", ErrInvalid, MaxSnapshotBytes>>20)
			return Location{}, err
		}

		abs := filepath.Join(root, rel)
		if mkErr := os.MkdirAll(filepath.Dir(abs), 0o755); mkErr != nil {
			err = mkErr
			return Location{}, err
		}
		mode := os.FileMode(0o644)
		if f.Mode()&0o111 != 0 {
			mode = 0o755
		}
		if wErr := extractFile(abs, f, mode); wErr != nil {
			err = wErr
			return Location{}, err
		}
	}
	return l, nil
}

func extractFile(abs string, f *zip.File, mode os.FileMode) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.OpenFile(abs, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(rc, MaxFileSize+1))
	closeErr := out.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if n > MaxFileSize {
		return fmt.Errorf("%w: файл %q превышает лимит при распаковке", ErrInvalid, f.Name)
	}
	return os.Chmod(abs, mode)
}
