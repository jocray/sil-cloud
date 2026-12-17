package location

// Файловый менеджер локации: список, загрузка, скачивание, удаление, chmod +x.
// Все операции ограничены директорией files/ конкретной локации:
// абсолютные пути, "..", симлинки и спецфайлы запрещены.

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// FileInfo — файл в директории files/ локации.
type FileInfo struct {
	Path    string    `json:"path"` // относительный, через '/'
	Size    int64     `json:"size"`
	ModTime time.Time `json:"mod_time"`
	Exec    bool      `json:"exec"`
}

// Files — рекурсивный список regular-файлов в files/ (симлинки и спецфайлы скрыты).
func (s *Store) Files(slug string) ([]FileInfo, error) {
	if _, err := s.Get(slug); err != nil {
		return nil, err
	}
	root := s.FilesDir(slug)
	out := make([]FileInfo, 0, 32)
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if p == root || d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil
		}
		out = append(out, FileInfo{
			Path:    filepath.ToSlash(rel),
			Size:    info.Size(),
			ModTime: info.ModTime().UTC(),
			Exec:    info.Mode()&0o111 != 0,
		})
		if len(out) >= MaxSnapshotFiles {
			return filepath.SkipAll
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

// SaveFile сохраняет загруженный файл. Исполняемость определяется автоматически
// по сигнатуре ELF или shebang (#!), либо принудительно флагом execHint.
func (s *Store) SaveFile(slug, rel string, r io.Reader, execHint bool) (FileInfo, error) {
	if _, err := s.Get(slug); err != nil {
		return FileInfo{}, err
	}
	clean, err := safeRelPath(rel)
	if err != nil {
		return FileInfo{}, err
	}
	root := s.FilesDir(slug)
	abs := filepath.Join(root, clean)

	br := bufio.NewReader(r)
	exec := execHint
	if head, err := br.Peek(4); err == nil || len(head) > 0 {
		if len(head) >= 4 && head[0] == 0x7f && head[1] == 'E' && head[2] == 'L' && head[3] == 'F' {
			exec = true
		}
		if len(head) >= 2 && head[0] == '#' && head[1] == '!' {
			exec = true
		}
	}

	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return FileInfo{}, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(abs), ".sil-upload-*")
	if err != nil {
		return FileInfo{}, err
	}
	tmpName := tmp.Name()
	n, err := io.Copy(tmp, io.LimitReader(br, MaxFileSize+1))
	closeErr := tmp.Close()
	if err != nil {
		_ = os.Remove(tmpName)
		return FileInfo{}, err
	}
	if closeErr != nil {
		_ = os.Remove(tmpName)
		return FileInfo{}, closeErr
	}
	if n > MaxFileSize {
		_ = os.Remove(tmpName)
		return FileInfo{}, fmt.Errorf("%w: файл больше %d МБ", ErrInvalid, MaxFileSize>>20)
	}
	mode := os.FileMode(0o644)
	if exec {
		mode = 0o755
	}
	if err := os.Chmod(tmpName, mode); err != nil {
		_ = os.Remove(tmpName)
		return FileInfo{}, err
	}
	if err := os.Rename(tmpName, abs); err != nil {
		_ = os.Remove(tmpName)
		return FileInfo{}, err
	}
	return FileInfo{Path: filepath.ToSlash(clean), Size: n, ModTime: time.Now().UTC(), Exec: exec}, nil
}

// ResolveFile возвращает безопасный абсолютный путь для скачивания.
// EvalSymlinks защищает от побега симлинков, созданных самим приложением локации.
func (s *Store) ResolveFile(slug, rel string) (string, error) {
	if _, err := s.Get(slug); err != nil {
		return "", err
	}
	clean, err := safeRelPath(rel)
	if err != nil {
		return "", err
	}
	root := s.FilesDir(slug)
	rootEval, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	absEval, err := filepath.EvalSymlinks(filepath.Join(root, clean))
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("%w: %s", ErrNotFound, rel)
		}
		return "", err
	}
	if absEval != rootEval && !strings.HasPrefix(absEval, rootEval+string(os.PathSeparator)) {
		return "", fmt.Errorf("%w: побег за пределы директории локации", ErrBadPath)
	}
	st, err := os.Lstat(absEval)
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() {
		return "", fmt.Errorf("%w: не обычный файл", ErrBadPath)
	}
	return absEval, nil
}

func (s *Store) DeleteFile(slug, rel string) error {
	abs, err := s.ResolveFile(slug, rel)
	if err != nil {
		return err
	}
	return os.Remove(abs)
}

// SetExec переключает бит исполнения (кнопка «chmod +x» в файловом менеджере).
func (s *Store) SetExec(slug, rel string, exec bool) error {
	abs, err := s.ResolveFile(slug, rel)
	if err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if exec {
		mode = 0o755
	}
	return os.Chmod(abs, mode)
}

// safeRelPath нормализует относительный путь и запрещает выход за корень.
func safeRelPath(rel string) (string, error) {
	if rel == "" || strings.ContainsRune(rel, 0) {
		return "", fmt.Errorf("%w: пустой путь", ErrBadPath)
	}
	if filepath.IsAbs(rel) || strings.HasPrefix(rel, "/") {
		return "", fmt.Errorf("%w: абсолютный путь запрещён", ErrBadPath)
	}
	clean := filepath.Clean(filepath.FromSlash(rel))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("%w: выход за пределы директории", ErrBadPath)
	}
	return clean, nil
}
