package main

import (
	"bytes"
	"debug/macho"
	"encoding/binary"
	"fmt"
)

// universal merges thin Mach-O executables into one universal ("fat")
// binary, like `lipo -create`. Each slice is copied unchanged, so the ad-hoc
// signature the Go linker adds to arm64 binaries stays valid.
func universal(thin ...[]byte) ([]byte, error) {
	const align = 14 // 2^14 = 16 KiB, the arm64 page size (lipo uses the same)
	type slice struct {
		cpu, sub uint32
		data     []byte
	}
	var slices []slice
	for _, data := range thin {
		f, err := macho.NewFile(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("not a thin Mach-O file: %w", err)
		}
		slices = append(slices, slice{uint32(f.Cpu), f.SubCpu &^ 0xff000000, data})
		f.Close()
	}
	var out bytes.Buffer
	binary.Write(&out, binary.BigEndian, [2]uint32{macho.MagicFat, uint32(len(slices))}) //nolint:errcheck
	offset := uint32(8 + 20*len(slices))
	offsets := make([]uint32, len(slices))
	for i, s := range slices {
		offset = (offset + (1 << align) - 1) &^ ((1 << align) - 1)
		offsets[i] = offset
		binary.Write(&out, binary.BigEndian, [5]uint32{s.cpu, s.sub, offset, uint32(len(s.data)), align}) //nolint:errcheck
		offset += uint32(len(s.data))
	}
	for i, s := range slices {
		for uint32(out.Len()) < offsets[i] {
			out.WriteByte(0)
		}
		out.Write(s.data)
	}
	return out.Bytes(), nil
}
