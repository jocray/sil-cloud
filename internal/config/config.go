package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	Version = "0.1.2"
	AppName = "SIL Cloud"
)

type Daemon struct {
	DataDir  string
	Listen   string
	Token    string
	PortBase int
	GraceSec int
}

func (d Daemon) LocationsDir() string { return filepath.Join(d.DataDir, "locations") }
func (d Daemon) RuntimePath() string  { return filepath.Join(d.DataDir, "daemon.json") }
func (d Daemon) SettingsPath() string { return filepath.Join(d.DataDir, "settings.json") }

type Runtime struct {
	Addr      string    `json:"addr"`
	PID       int       `json:"pid"`
	Token     string    `json:"token,omitempty"`
	Version   string    `json:"version"`
	StartedAt time.Time `json:"started_at"`
}

func WriteRuntime(d Daemon, r Runtime) error {
	if err := os.MkdirAll(d.DataDir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	tmp := d.RuntimePath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, d.RuntimePath())
}

func ReadRuntime(dataDir string) (Runtime, error) {
	var r Runtime
	path := filepath.Join(dataDir, "daemon.json")
	b, err := os.ReadFile(path)
	if err != nil {
		return r, fmt.Errorf("демон не запущен или недоступен (нет %s): запустите `sil-cloud serve`", path)
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return r, fmt.Errorf("повреждён runtime-файл %s: %w", path, err)
	}
	return r, nil
}

func RemoveRuntime(d Daemon) {
	_ = os.Remove(d.RuntimePath())
}
