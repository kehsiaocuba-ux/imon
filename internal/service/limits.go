package service

import "runtime"

// ApplyCPULimit lets imon use at most cores processor cores at the same time
// (0 or less: all of them). One core (the default) keeps slow computers
// responsive: loading a long history or computing reports then never takes
// the whole processor, only makes imon itself a little slower.
func ApplyCPULimit(cores int) int {
	n := cores
	if n <= 0 || n > runtime.NumCPU() {
		n = runtime.NumCPU()
	}
	runtime.GOMAXPROCS(n)
	return n
}

// LowerPriority runs imon below the normal priority, so the mouse, the
// keyboard and the programs the user works with always come first; imon only
// uses processor time nobody else needs. The checks themselves mostly wait
// for the network, so they are not slowed down.
func LowerPriority() { lowerPriority() }
