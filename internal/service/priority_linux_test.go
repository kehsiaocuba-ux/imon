package service

import (
	"os"
	"strconv"
	"syscall"
	"testing"
)

func TestLowerPriorityLinux(t *testing.T) {
	LowerPriority()
	entries, err := os.ReadDir("/proc/self/task")
	if err != nil {
		t.Skip(err)
	}
	for _, e := range entries {
		tid, _ := strconv.Atoi(e.Name())
		p, err := syscall.Getpriority(syscall.PRIO_PROCESS, tid)
		if err != nil {
			continue // the thread ended
		}
		if nice := 20 - p; nice < niceness {
			t.Fatalf("thread %d has nice %d", tid, nice)
		}
	}
}
