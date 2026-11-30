package service

import (
	"os"
	"strconv"
	"syscall"
)

// niceness of imon (0 normal, 19 lowest): below the user's programs.
const niceness = 10

// lowerPriority renices every thread of the process (on Linux the priority
// belongs to each thread; threads started later inherit it).
func lowerPriority() {
	entries, err := os.ReadDir("/proc/self/task")
	if err != nil {
		syscall.Setpriority(syscall.PRIO_PROCESS, 0, niceness) //nolint:errcheck // best effort
		return
	}
	for _, e := range entries {
		if tid, err := strconv.Atoi(e.Name()); err == nil {
			if cur, err := syscall.Getpriority(syscall.PRIO_PROCESS, tid); err == nil && 20-cur >= niceness {
				continue // already as low (Getpriority returns 20 - nice)
			}
			syscall.Setpriority(syscall.PRIO_PROCESS, tid, niceness) //nolint:errcheck // best effort
		}
	}
}
