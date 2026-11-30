package speedtest

import "testing"

// A transfer so fast that the clock did not move still has a speed.
func TestElapsedFloor(t *testing.T) {
	if atLeast(0) != minSeconds || atLeast(-1) != minSeconds || atLeast(2.5) != 2.5 {
		t.Fatal("elapsed floor")
	}
	if m := mbps(1000000, atLeast(0)); m == nil || *m <= 0 {
		t.Fatal("a transfer of zero measured seconds must still give a speed")
	}
}
