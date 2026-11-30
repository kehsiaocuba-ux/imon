//go:build !windows && !linux

package service

import "syscall"

func lowerPriority() {
	syscall.Setpriority(syscall.PRIO_PROCESS, 0, 10) //nolint:errcheck // best effort
}
