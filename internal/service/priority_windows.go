package service

import (
	"log"
	"syscall"
)

const belowNormalPriorityClass = 0x00004000

func lowerPriority() {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	process, _, _ := kernel32.NewProc("GetCurrentProcess").Call()
	if r, _, err := kernel32.NewProc("SetPriorityClass").Call(process, belowNormalPriorityClass); r == 0 {
		log.Printf("imon: lowering the priority: %v", err)
	}
}
