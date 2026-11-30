package main

// Windows resources (.syso): icon, version information and manifest.
//
// A .syso is a COFF object file; the Go linker adds its .rsrc section to the
// executable. The resource tree is Type -> ID -> Language -> data, and every
// data entry holds an image-relative address, expressed as a relocation
// against the section symbol.

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/kehsiaocuba-ux/imon/internal/icon"
)

const (
	rtIcon      = 3
	rtGroupIcon = 14
	rtVersion   = 16
	rtManifest  = 24
	langEnUS    = 0x0409
)

type resource struct {
	typ, id uint16
	data    []byte
}

const manifest = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <description>imon - Internet and website availability monitor</description>
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3">
    <security>
      <requestedPrivileges>
        <requestedExecutionLevel level="asInvoker" uiAccess="false"/>
      </requestedPrivileges>
    </security>
  </trustInfo>
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1">
    <application>
      <supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/>
    </application>
  </compatibility>
  <dependency>
    <dependentAssembly>
      <assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0"
        processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/>
    </dependentAssembly>
  </dependency>
  <application xmlns="urn:schemas-microsoft-com:asm.v3">
    <windowsSettings>
      <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true</dpiAware>
    </windowsSettings>
  </application>
</assembly>
`

// windowsResources builds the resources of imon.exe and imon-cli.exe.
func windowsResources(version, description, filename string) []resource {
	var res []resource
	images := icon.WindowsImages(icon.WindowsSizes)
	var group bytes.Buffer
	binary.Write(&group, binary.LittleEndian, [3]uint16{0, 1, uint16(len(images))}) //nolint:errcheck
	for i, im := range images {
		id := uint16(i + 1)
		res = append(res, resource{rtIcon, id, im.Data})
		wh := byte(im.Size)
		if im.Size >= 256 {
			wh = 0
		}
		group.Write([]byte{wh, wh, 0, 0})
		binary.Write(&group, binary.LittleEndian, [2]uint16{1, 32})     //nolint:errcheck
		binary.Write(&group, binary.LittleEndian, uint32(len(im.Data))) //nolint:errcheck
		binary.Write(&group, binary.LittleEndian, id)                   //nolint:errcheck
	}
	res = append(res, resource{rtGroupIcon, 1, group.Bytes()})
	res = append(res, resource{rtVersion, 1, versionInfo(version, description, filename)})
	res = append(res, resource{rtManifest, 1, []byte(manifest)})
	return res
}

// versionNumbers turns "2.0.1" (or "2.0.1-rc1") into four numbers.
func versionNumbers(v string) [4]uint16 {
	var n [4]uint16
	for i, part := range strings.FieldsFunc(v, func(r rune) bool { return r < '0' || r > '9' }) {
		if i >= 4 {
			break
		}
		x, _ := strconv.Atoi(part)
		n[i] = uint16(x)
	}
	return n
}

func utf16z(s string) []byte {
	var b bytes.Buffer
	for _, u := range utf16.Encode([]rune(s)) {
		binary.Write(&b, binary.LittleEndian, u) //nolint:errcheck
	}
	b.Write([]byte{0, 0})
	return b.Bytes()
}

func pad4(b *bytes.Buffer) {
	for b.Len()%4 != 0 {
		b.WriteByte(0)
	}
}

// verNode serialises one VS_VERSIONINFO-style block (wLength, wValueLength,
// wType, szKey, padding, Value, padding, children).
func verNode(key string, value []byte, valueLength, typ uint16, children ...[]byte) []byte {
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, [3]uint16{0, valueLength, typ}) //nolint:errcheck
	b.Write(utf16z(key))
	pad4(&b)
	b.Write(value)
	for _, c := range children {
		pad4(&b)
		b.Write(c)
	}
	out := b.Bytes()
	binary.LittleEndian.PutUint16(out, uint16(len(out)))
	return out
}

func versionInfo(version, description, filename string) []byte {
	n := versionNumbers(version)
	ms, ls := uint32(n[0])<<16|uint32(n[1]), uint32(n[2])<<16|uint32(n[3])
	var fixed bytes.Buffer
	binary.Write(&fixed, binary.LittleEndian, [13]uint32{ //nolint:errcheck
		0xFEEF04BD, 0x00010000, ms, ls, ms, ls,
		0x3F,    // file flags mask
		0,       // file flags
		0x40004, // VOS_NT_WINDOWS32
		1,       // VFT_APP
		0, 0, 0,
	})
	strs := [][2]string{
		{"CompanyName", "Alejandro Castaneda"},
		{"FileDescription", description},
		{"FileVersion", version},
		{"InternalName", strings.TrimSuffix(filename, ".exe")},
		{"LegalCopyright", "Copyright (c) 2026 Alejandro Castaneda. MIT License."},
		{"OriginalFilename", filename},
		{"ProductName", "imon"},
		{"ProductVersion", version},
	}
	var children [][]byte
	for _, kv := range strs {
		value := utf16z(kv[1])
		children = append(children, verNode(kv[0], value, uint16(len(value)/2), 1))
	}
	table := verNode("040904B0", nil, 0, 1, children...)
	stringInfo := verNode("StringFileInfo", nil, 0, 1, table)
	translation := verNode("Translation", []byte{0x09, 0x04, 0xB0, 0x04}, 4, 0)
	varInfo := verNode("VarFileInfo", nil, 0, 1, translation)
	return verNode("VS_VERSION_INFO", fixed.Bytes(), uint16(fixed.Len()), 0, stringInfo, varInfo)
}

// coffMachine and the ADDR32NB relocation type per architecture.
func coffMachine(goarch string) (machine, relType uint16, err error) {
	switch goarch {
	case "amd64":
		return 0x8664, 0x0003, nil // IMAGE_REL_AMD64_ADDR32NB
	case "arm64":
		return 0xAA64, 0x0002, nil // IMAGE_REL_ARM64_ADDR32NB
	case "386":
		return 0x014C, 0x0007, nil // IMAGE_REL_I386_DIR32NB
	}
	return 0, 0, fmt.Errorf("no Windows resources for %s", goarch)
}

// syso builds a COFF object with a .rsrc section holding res.
func syso(res []resource, goarch string) ([]byte, error) {
	machine, relType, err := coffMachine(goarch)
	if err != nil {
		return nil, err
	}
	sort.Slice(res, func(i, j int) bool {
		if res[i].typ != res[j].typ {
			return res[i].typ < res[j].typ
		}
		return res[i].id < res[j].id
	})
	// group by type
	var types []uint16
	byType := map[uint16][]resource{}
	for _, r := range res {
		if len(byType[r.typ]) == 0 {
			types = append(types, r.typ)
		}
		byType[r.typ] = append(byType[r.typ], r)
	}
	dirSize := func(entries int) int { return 16 + 8*entries }
	// layout: root dir, type dirs, id dirs (one language each), data entries, data
	size := dirSize(len(types))
	typeDirOff := map[uint16]int{}
	for _, t := range types {
		typeDirOff[t] = size
		size += dirSize(len(byType[t]))
	}
	langDirOff := make([]int, len(res))
	for i := range res {
		langDirOff[i] = size
		size += dirSize(1)
	}
	dataEntryOff := make([]int, len(res))
	for i := range res {
		dataEntryOff[i] = size
		size += 16
	}
	dataOff := make([]int, len(res))
	for i, r := range res {
		size = (size + 7) &^ 7
		dataOff[i] = size
		size += len(r.data)
	}
	size = (size + 7) &^ 7

	sec := make([]byte, size)
	le := binary.LittleEndian
	writeDir := func(off, entries int) {
		le.PutUint16(sec[off+14:], uint16(entries)) // NumberOfIdEntries
	}
	writeEntry := func(off int, id uint32, target int, isDir bool) {
		le.PutUint32(sec[off:], id)
		t := uint32(target)
		if isDir {
			t |= 0x80000000
		}
		le.PutUint32(sec[off+4:], t)
	}
	writeDir(0, len(types))
	idx := 0
	for ti, t := range types {
		writeEntry(16+8*ti, uint32(t), typeDirOff[t], true)
		writeDir(typeDirOff[t], len(byType[t]))
		for ei, r := range byType[t] {
			writeEntry(typeDirOff[t]+16+8*ei, uint32(r.id), langDirOff[idx], true)
			writeDir(langDirOff[idx], 1)
			writeEntry(langDirOff[idx]+16, langEnUS, dataEntryOff[idx], false)
			le.PutUint32(sec[dataEntryOff[idx]:], uint32(dataOff[idx])) // relocated to an RVA by the linker
			le.PutUint32(sec[dataEntryOff[idx]+4:], uint32(len(r.data)))
			copy(sec[dataOff[idx]:], r.data)
			idx++
		}
	}

	var out bytes.Buffer
	const headerSize, sectionHeaderSize, relocSize = 20, 40, 10
	relocOff := headerSize + sectionHeaderSize + len(sec)
	symOff := relocOff + relocSize*len(res)
	binary.Write(&out, le, struct { //nolint:errcheck
		Machine                                uint16
		Sections                               uint16
		TimeDateStamp, SymbolTable, NumSymbols uint32
		OptionalHeader, Characteristics        uint16
	}{machine, 1, 0, uint32(symOff), 1, 0, 0x0004})
	var name [8]byte
	copy(name[:], ".rsrc")
	binary.Write(&out, le, struct { //nolint:errcheck
		Name                                  [8]byte
		VirtualSize, VirtualAddress, RawSize  uint32
		RawPointer, RelocPointer, LinePointer uint32
		NumRelocs, NumLines                   uint16
		Characteristics                       uint32
	}{name, 0, 0, uint32(len(sec)), headerSize + sectionHeaderSize, uint32(relocOff), 0, uint16(len(res)), 0, 0x40000040})
	out.Write(sec)
	for i := range res {
		binary.Write(&out, le, uint32(dataEntryOff[i])) //nolint:errcheck // address of the field to patch
		binary.Write(&out, le, uint32(0))               //nolint:errcheck // symbol 0: the section
		binary.Write(&out, le, relType)                 //nolint:errcheck
	}
	binary.Write(&out, le, struct { //nolint:errcheck
		Name          [8]byte
		Value         uint32
		SectionNumber int16
		Type          uint16
		StorageClass  uint8
		AuxSymbols    uint8
	}{name, 0, 1, 0, 3, 0}) // IMAGE_SYM_CLASS_STATIC
	binary.Write(&out, le, uint32(4)) //nolint:errcheck // empty string table
	return out.Bytes(), nil
}
