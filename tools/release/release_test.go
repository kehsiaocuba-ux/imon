package main

import (
	"bytes"
	"debug/macho"
	"debug/pe"
	"encoding/binary"
	"encoding/xml"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestSysoIsAValidCOFFResourceObject(t *testing.T) {
	res := windowsResources("2.3.4", "imon", "imon.exe")
	for _, arch := range []string{"amd64", "arm64"} {
		obj, err := syso(res, arch)
		if err != nil {
			t.Fatal(err)
		}
		f, err := pe.NewFile(bytes.NewReader(obj))
		if err != nil {
			t.Fatal(arch, err)
		}
		want := map[string]uint16{"amd64": pe.IMAGE_FILE_MACHINE_AMD64, "arm64": pe.IMAGE_FILE_MACHINE_ARM64}[arch]
		if f.Machine != want || len(f.Sections) != 1 || f.Sections[0].Name != ".rsrc" || len(f.Symbols) != 1 {
			t.Fatalf("%s: %+v", arch, f.FileHeader)
		}
		sec := f.Sections[0]
		if int(sec.NumberOfRelocations) != len(res) || len(sec.Relocs) != len(res) {
			t.Fatalf("%s: %d relocations for %d resources", arch, sec.NumberOfRelocations, len(res))
		}
		data, _ := sec.Data()
		le := binary.LittleEndian
		// root directory: one entry per resource type, sorted
		if n := le.Uint16(data[14:]); int(n) != 4 {
			t.Fatalf("%s: %d types", arch, n)
		}
		var types []uint32
		for i := 0; i < 4; i++ {
			types = append(types, le.Uint32(data[16+8*i:]))
		}
		if types[0] != rtIcon || types[1] != rtGroupIcon || types[2] != rtVersion || types[3] != rtManifest {
			t.Fatal(types)
		}
		// every relocation points at a data entry whose offset holds the resource data
		for _, r := range sec.Relocs {
			off := le.Uint32(data[r.VirtualAddress:])
			size := le.Uint32(data[r.VirtualAddress+4:])
			if int(off+size) > len(data) || size == 0 {
				t.Fatalf("bad data entry at %d", r.VirtualAddress)
			}
		}
	}
	if _, err := syso(res, "mips"); err == nil {
		t.Fatal("unsupported architecture accepted")
	}
}

func TestVersionInfo(t *testing.T) {
	if n := versionNumbers("2.10.3-rc1"); n != [4]uint16{2, 10, 3, 1} {
		t.Fatal(n)
	}
	v := versionInfo("2.10.3", "imon", "imon.exe")
	if int(binary.LittleEndian.Uint16(v)) != len(v) || binary.LittleEndian.Uint16(v[2:]) != 52 {
		t.Fatal("VS_VERSIONINFO header")
	}
	if !bytes.Contains(v, utf16le("ProductVersion")) || !bytes.Contains(v, utf16le("2.10.3")) {
		t.Fatal("strings missing")
	}
	// VS_FIXEDFILEINFO follows the key "VS_VERSION_INFO" (6 + 32 bytes, padded to 40)
	if sig := binary.LittleEndian.Uint32(v[40:]); sig != 0xFEEF04BD {
		t.Fatalf("signature %#x", sig)
	}
	if ms := binary.LittleEndian.Uint32(v[48:]); ms != 2<<16|10 {
		t.Fatalf("file version %#x", ms)
	}
}

func utf16le(s string) []byte {
	var b bytes.Buffer
	for _, u := range utf16.Encode([]rune(s)) {
		binary.Write(&b, binary.LittleEndian, u)
	}
	return b.Bytes()
}

// thinMachO is a minimal 64-bit Mach-O executable header (no load commands).
func thinMachO(cpu macho.Cpu, sub uint32, payload byte) []byte {
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, [8]uint32{macho.Magic64, uint32(cpu), sub, uint32(macho.TypeExec), 0, 0, 0, 0})
	b.Write(bytes.Repeat([]byte{payload}, 1000))
	return b.Bytes()
}

func TestUniversal(t *testing.T) {
	x86 := thinMachO(macho.CpuAmd64, 3|0x80000000, 0xAA)
	arm := thinMachO(macho.CpuArm64, 0, 0xBB)
	fat, err := universal(x86, arm)
	if err != nil {
		t.Fatal(err)
	}
	ff, err := macho.NewFatFile(bytes.NewReader(fat))
	if err != nil {
		t.Fatal(err)
	}
	if len(ff.Arches) != 2 || ff.Arches[0].Cpu != macho.CpuAmd64 || ff.Arches[1].Cpu != macho.CpuArm64 {
		t.Fatal(ff.Arches)
	}
	for i, a := range ff.Arches {
		if a.Offset%(1<<14) != 0 || a.Align != 14 || a.SubCpu&0xff000000 != 0 {
			t.Fatalf("arch %d: %+v", i, a.FatArchHeader)
		}
		want := [][]byte{x86, arm}[i]
		if !bytes.Equal(fat[a.Offset:a.Offset+a.Size], want) {
			t.Fatal("slice not copied unchanged")
		}
	}
	if _, err := universal([]byte("not macho")); err == nil {
		t.Fatal("garbage accepted")
	}
}

func TestMacAppBundle(t *testing.T) {
	old := root
	root = filepath.Join("..", "..") // the repository root (the test runs in tools/release)
	defer func() { root = old }()
	entries := appBundle("2.1.0", []byte("exe"))
	names := map[string]bool{}
	for _, e := range entries {
		names[e.name] = true
	}
	for _, want := range []string{"imon.app/Contents/Info.plist", "imon.app/Contents/MacOS/imon", "imon.app/Contents/Resources/imon.icns"} {
		if !names[want] {
			t.Fatal("missing", want)
		}
	}
	plist := infoPlist("2.1.0")
	var doc struct {
		Keys    []string `xml:"dict>key"`
		Strings []string `xml:"dict>string"`
	}
	if err := xml.Unmarshal([]byte(plist[strings.Index(plist, "<plist"):]), &doc); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(doc.Keys, ",")
	for _, k := range []string{"CFBundleExecutable", "CFBundleIdentifier", "LSUIElement", "LSMinimumSystemVersion", "CFBundleIconFile"} {
		if !strings.Contains(joined, k) {
			t.Fatal("missing key", k)
		}
	}
	if !strings.Contains(strings.Join(doc.Strings, ","), "2.1.0") {
		t.Fatal("version")
	}
}
