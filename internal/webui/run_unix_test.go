//go:build linux || darwin

package webui

import (
	"net"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestListenPrefersThePortAndFallsBack(t *testing.T) {
	lns, port, err := listen(0)
	if err != nil {
		t.Fatal(err)
	}
	if port != defaultPorts[0] && !slices.Contains(defaultPorts, port) && port == 0 {
		t.Fatal(port)
	}
	// the same port again: busy, another one is used
	lns2, port2, err := listen(port)
	if err != nil || port2 == port {
		t.Fatal(port, port2, err)
	}
	for _, l := range append(lns, lns2...) {
		l.Close()
	}
	// a free preferred port is used
	lns3, port3, _ := listen(port)
	if port3 != port {
		t.Fatal("preferred port not used", port, port3)
	}
	for _, l := range lns3 {
		l.Close()
	}
}

func TestAddresses(t *testing.T) {
	cg := &net.IPNet{IP: net.ParseIP("100.115.92.196").To4(), Mask: net.CIDRMask(28, 32)}
	if !isCGNAT(cg) || isCGNAT(&net.IPNet{IP: net.ParseIP("8.8.8.8").To4()}) {
		t.Fatal("CGNAT detection")
	}
	for _, a := range containerAddresses() {
		if ip := net.ParseIP(a); ip == nil || ip.IsLoopback() || ip.To4() == nil {
			t.Fatal(a)
		}
	}
}

func TestAccessKeyIsKept(t *testing.T) {
	dir := t.TempDir()
	k1 := accessKey(dir)
	if k2 := accessKey(dir); k1 != k2 || len(k1) < 32 {
		t.Fatal(k1, k2)
	}
	if fi, _ := os.Stat(filepath.Join(dir, "web-key")); fi.Mode().Perm() != 0o600 {
		t.Fatal(fi.Mode())
	}
}
