// Package location — модель виртуальной локации и персистентное хранилище.
// Файловые операции внутри директории локации вынесены в files.go,
// zip-снапшоты — в snapshot.go.
package location

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	ConfigFileName = "location.json"
	FilesDirName   = "files"
	LogsDirName    = "logs"

	MaxFileSize      = 256 << 20 // потолок одного файла (загрузка/снапшот)
	MaxSnapshotBytes = 512 << 20 // потолок суммарного содержимого снапшота
	MaxSnapshotFiles = 10000
	MaxEnvEntries    = 100

	DefaultRAMMB = 256
	DefaultCPU   = 1.0
)

var (
	ErrNotFound = errors.New("локация не найдена")
	ErrExists   = errors.New("локация с таким slug уже существует")
	ErrInvalid  = errors.New("некорректные параметры локации")
	ErrBadPath  = errors.New("недопустимый путь файла")
)

var slugRe = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,30}[a-z0-9])?$`)

// Location — конфигурация локации (персистится в location.json).
type Location struct {
	Name          string            `json:"name"`
	Slug          string            `json:"slug"`
	Command       string            `json:"command"` // sh -c; "@demo" = встроенный микро-сервер
	Env           map[string]string `json:"env"`
	MaxRAMMB      int               `json:"max_ram_mb"` // 0 = без лимита (после явного обновления)
	MaxCPU        float64           `json:"max_cpu"`    // доли ядер: 0.5 = половина ядра; 0 = без лимита
	AutoStart     bool              `json:"auto_start"`
	AutoRestart   bool              `json:"auto_restart"`
	EnforceLimits bool              `json:"enforce_limits"`
	Port          int               `json:"port"` // 0 = автоподбор от port-base
	CreatedAt     time.Time         `json:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at"`
}

// Patch — частичное обновление (nil = поле не трогать).
type Patch struct {
	Name          *string            `json:"name"`
	Command       *string            `json:"command"`
	Env           *map[string]string `json:"env"`
	MaxRAMMB      *int               `json:"max_ram_mb"`
	MaxCPU        *float64           `json:"max_cpu"`
	AutoStart     *bool              `json:"auto_start"`
	AutoRestart   *bool              `json:"auto_restart"`
	EnforceLimits *bool              `json:"enforce_limits"`
	Port          *int               `json:"port"`
}

// Store — хранилище локаций на диске. Карта в памяти синхронизирована с диском;
// все записи конфигов атомарны (tmp + rename).
type Store struct {
	mu   sync.Mutex
	dir  string
	locs map[string]Location
}

func OpenStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{dir: dir, locs: make(map[string]Location)}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if !e.IsDir() || !ValidSlug(e.Name()) {
			continue
		}
		cfgPath := filepath.Join(dir, e.Name(), ConfigFileName)
		b, err := os.ReadFile(cfgPath)
		if err != nil {
			continue // посторонняя директория без конфига — молча пропускаем
		}
		var l Location
		if err := json.Unmarshal(b, &l); err != nil {
			fmt.Fprintf(os.Stderr, "[sil] предупреждение: повреждён %s: %v (локация пропущена)\n", cfgPath, err)
			continue
		}
		l.Slug = e.Name() // имя директории — источник истины для slug
		if l.Env == nil {
			l.Env = map[string]string{}
		}
		_ = os.MkdirAll(filepath.Join(dir, l.Slug, FilesDirName), 0o755)
		_ = os.MkdirAll(filepath.Join(dir, l.Slug, LogsDirName), 0o755)
		s.locs[l.Slug] = l
	}
	return s, nil
}

func (s *Store) Dir(slug string) string      { return filepath.Join(s.dir, slug) }
func (s *Store) FilesDir(slug string) string { return filepath.Join(s.dir, slug, FilesDirName) }
func (s *Store) LogsDir(slug string) string  { return filepath.Join(s.dir, slug, LogsDirName) }

func (s *Store) List() []Location {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Location, 0, len(s.locs))
	for _, l := range s.locs {
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slug < out[j].Slug })
	return out
}

func (s *Store) Get(slug string) (Location, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.locs[slug]
	if !ok {
		return Location{}, fmt.Errorf("%w: %s", ErrNotFound, slug)
	}
	return l, nil
}

// Create нормализует параметры (дефолты для нулевых лимитов), валидирует,
// создаёт директории и атомарно пишет конфиг.
func (s *Store) Create(l Location) (Location, error) {
	l.Name = strings.TrimSpace(l.Name)
	if l.Name == "" {
		return Location{}, fmt.Errorf("%w: пустое имя", ErrInvalid)
	}
	if len([]rune(l.Name)) > 100 {
		return Location{}, fmt.Errorf("%w: имя длиннее 100 символов", ErrInvalid)
	}
	if l.Slug == "" {
		l.Slug = Slugify(l.Name)
	}
	if !ValidSlug(l.Slug) {
		return Location{}, fmt.Errorf("%w: slug %q (разрешены a-z, 0-9, дефис; 1..32 символа)", ErrInvalid, l.Slug)
	}
	l.Command = strings.TrimSpace(l.Command)
	if l.MaxRAMMB < 0 {
		return Location{}, fmt.Errorf("%w: max_ram_mb < 0", ErrInvalid)
	}
	if l.MaxRAMMB == 0 {
		l.MaxRAMMB = DefaultRAMMB
	}
	if l.MaxCPU < 0 || l.MaxCPU > 1024 {
		return Location{}, fmt.Errorf("%w: max_cpu вне диапазона 0..1024", ErrInvalid)
	}
	if l.MaxCPU == 0 {
		l.MaxCPU = DefaultCPU
	}
	if l.Port != 0 && (l.Port < 1024 || l.Port > 65535) {
		return Location{}, fmt.Errorf("%w: port вне диапазона 1024..65535 (или 0 для авто)", ErrInvalid)
	}
	env, err := sanitizeEnv(l.Env)
	if err != nil {
		return Location{}, err
	}
	l.Env = env
	now := time.Now().UTC()
	l.CreatedAt = now
	l.UpdatedAt = now
	return s.createNormalized(l)
}

// createNormalized создаёт локацию без применения дефолтов (используется импортом).
func (s *Store) createNormalized(l Location) (Location, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.locs[l.Slug]; ok {
		return Location{}, fmt.Errorf("%w: %s", ErrExists, l.Slug)
	}
	if err := os.MkdirAll(s.FilesDir(l.Slug), 0o755); err != nil {
		return Location{}, err
	}
	if err := os.MkdirAll(s.LogsDir(l.Slug), 0o755); err != nil {
		return Location{}, err
	}
	if err := s.writeConfigLocked(l); err != nil {
		_ = os.RemoveAll(s.Dir(l.Slug))
		return Location{}, err
	}
	s.locs[l.Slug] = l
	return l, nil
}

// Update применяет патч. Явный 0 в лимитах = «без лимита» (дефолты не применяются).
func (s *Store) Update(slug string, p Patch) (Location, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.locs[slug]
	if !ok {
		return Location{}, fmt.Errorf("%w: %s", ErrNotFound, slug)
	}
	if p.Name != nil {
		name := strings.TrimSpace(*p.Name)
		if name == "" || len([]rune(name)) > 100 {
			return Location{}, fmt.Errorf("%w: имя пустое или длиннее 100 символов", ErrInvalid)
		}
		l.Name = name
	}
	if p.Command != nil {
		l.Command = strings.TrimSpace(*p.Command)
	}
	if p.Env != nil {
		env, err := sanitizeEnv(*p.Env)
		if err != nil {
			return Location{}, err
		}
		l.Env = env
	}
	if p.MaxRAMMB != nil {
		if *p.MaxRAMMB < 0 {
			return Location{}, fmt.Errorf("%w: max_ram_mb < 0", ErrInvalid)
		}
		l.MaxRAMMB = *p.MaxRAMMB
	}
	if p.MaxCPU != nil {
		if *p.MaxCPU < 0 || *p.MaxCPU > 1024 {
			return Location{}, fmt.Errorf("%w: max_cpu вне диапазона 0..1024", ErrInvalid)
		}
		l.MaxCPU = *p.MaxCPU
	}
	if p.AutoStart != nil {
		l.AutoStart = *p.AutoStart
	}
	if p.AutoRestart != nil {
		l.AutoRestart = *p.AutoRestart
	}
	if p.EnforceLimits != nil {
		l.EnforceLimits = *p.EnforceLimits
	}
	if p.Port != nil {
		if *p.Port != 0 && (*p.Port < 1024 || *p.Port > 65535) {
			return Location{}, fmt.Errorf("%w: port вне диапазона 1024..65535 (или 0)", ErrInvalid)
		}
		l.Port = *p.Port
	}
	l.UpdatedAt = time.Now().UTC()
	if err := s.writeConfigLocked(l); err != nil {
		return Location{}, err
	}
	s.locs[slug] = l
	return l, nil
}

// Save персистит конфигурацию существующей локации (например, после
// автоподбора порта менеджером). Slug должен существовать.
func (s *Store) Save(l Location) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.locs[l.Slug]; !ok {
		return fmt.Errorf("%w: %s", ErrNotFound, l.Slug)
	}
	if err := s.writeConfigLocked(l); err != nil {
		return err
	}
	s.locs[l.Slug] = l
	return nil
}

// Delete удаляет директорию локации целиком. Остановкой занимается менеджер.
func (s *Store) Delete(slug string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.locs[slug]; !ok {
		return fmt.Errorf("%w: %s", ErrNotFound, slug)
	}
	if err := os.RemoveAll(s.Dir(slug)); err != nil {
		return err
	}
	delete(s.locs, slug)
	return nil
}

func (s *Store) writeConfigLocked(l Location) error {
	b, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(s.Dir(l.Slug), ConfigFileName)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ---------- вспомогательное ----------

func sanitizeEnv(in map[string]string) (map[string]string, error) {
	out := make(map[string]string, len(in))
	if len(in) > MaxEnvEntries {
		return nil, fmt.Errorf("%w: больше %d ENV-переменных", ErrInvalid, MaxEnvEntries)
	}
	for k, v := range in {
		if k == "" || len(k) > 256 || strings.ContainsAny(k, "=\x00") {
			return nil, fmt.Errorf("%w: некорректный ключ ENV %q", ErrInvalid, k)
		}
		if len(v) > 8192 || strings.ContainsRune(v, 0) {
			return nil, fmt.Errorf("%w: некорректное значение ENV для %q", ErrInvalid, k)
		}
		out[k] = v
	}
	return out, nil
}

func ValidSlug(slug string) bool { return slugRe.MatchString(slug) }

var translit = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ё': "e",
	'ж': "zh", 'з': "z", 'и': "i", 'й': "y", 'к': "k", 'л': "l", 'м': "m",
	'н': "n", 'о': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u",
	'ф': "f", 'х': "h", 'ц': "ts", 'ч': "ch", 'ш': "sh", 'щ': "sch",
	'ъ': "", 'ы': "y", 'ь': "", 'э': "e", 'ю': "yu", 'я': "ya",
}

// Slugify делает человекочитаемый slug, включая транслитерацию кириллицы.
func Slugify(name string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		var chunk string
		if t, ok := translit[r]; ok {
			chunk = t
		} else if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			chunk = string(r)
		} else {
			chunk = "-"
		}
		if chunk == "-" {
			if !prevDash && b.Len() > 0 {
				b.WriteByte('-')
			}
			prevDash = true
			continue
		}
		b.WriteString(chunk)
		prevDash = false
	}
	s := strings.Trim(b.String(), "-")
	if len(s) > 32 {
		s = strings.Trim(s[:32], "-")
	}
	if s == "" {
		s = "loc"
	}
	return s
}
