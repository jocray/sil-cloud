// Package proc — управление деревьями процессов через process group.
// Общие типы; реализация — proc_linux.go (Linux/Termux) и proc_other.go.
package proc

import "io"

// Spec — параметры запуска локации.
type Spec struct {
	Command string    // команда для sh -c (простые команды оборачиваются в exec)
	Dir     string    // рабочая директория (files-директория локации)
	Env     []string  // полное окружение (системное + SIL_* + пользовательское)
	Output  io.Writer // объединённый stdout+stderr (кольцо + файл)
}

// Usage — агрегированное потребление всей группы процессов.
type Usage struct {
	RAMBytes uint64 `json:"ram_bytes"`
	CPUTicks uint64 `json:"cpu_ticks"` // utime+stime, USER_HZ (обычно 100/сек)
	Procs    int    `json:"procs"`
	OK       bool   `json:"ok"` // false = группа пуста или /proc недоступен
}
