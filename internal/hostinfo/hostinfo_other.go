//go:build !linux

package hostinfo

// enrich — стаб для не-Linux сборок (разработка на macOS/Windows).
// Метрики RAM/аптайма остаются нулевыми, UI корректно это переживает.
func enrich(i *Info) {}
