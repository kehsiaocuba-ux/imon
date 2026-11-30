package icon

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"testing"
)

func TestRenderAndEncodings(t *testing.T) {
	img := Render(64, Windows)
	if img.NRGBAAt(0, 0).A != 0 || img.NRGBAAt(32, 2).A != 255 {
		t.Fatal("corner should be transparent and the body opaque")
	}
	if _, err := png.Decode(bytes.NewReader(PNG(32, MacOS))); err != nil {
		t.Fatal(err)
	}
	ico := ICO(WindowsImages([]int{16, 256}))
	if !bytes.HasPrefix(ico, []byte{0, 0, 1, 0, 2, 0}) {
		t.Fatal("ico header")
	}
	// entry 1: 16x16 DIB (40-byte header + 16*16*4 pixels + 16 rows * 4 bytes mask)
	size := binary.LittleEndian.Uint32(ico[6+8:])
	if ico[6] != 16 || size != 40+16*16*4+16*4 {
		t.Fatal("16px entry", ico[6], size)
	}
	// entry 2: 256 px stored as PNG, width byte 0
	off := binary.LittleEndian.Uint32(ico[6+16+12:])
	if ico[6+16] != 0 || !bytes.HasPrefix(ico[off:], []byte("\x89PNG")) {
		t.Fatal("256px entry")
	}
	icns := ICNS()
	if string(icns[:4]) != "icns" || int(binary.BigEndian.Uint32(icns[4:])) != len(icns) {
		t.Fatal("icns header")
	}
	if !bytes.Contains(icns, []byte("ic10")) {
		t.Fatal("icns entries / favicon")
	}
}
