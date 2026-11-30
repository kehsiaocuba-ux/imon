// Package icon draws the imon icon (a pulse line on a blue rounded square)
// and encodes it as PNG, Windows .ico and macOS .icns. Everything is
// generated from code, so no binary image files live in the repository.
package icon

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
)

// Style selects the padding around the rounded square.
type Style int

const (
	// Windows icons use (almost) the whole canvas.
	Windows Style = iota
	// MacOS icons follow Apple's grid: the body is 824/1024 of the canvas.
	MacOS
)

type pt struct{ x, y float64 }

var pulse = []pt{{0.14, 0.56}, {0.33, 0.56}, {0.42, 0.32}, {0.53, 0.76}, {0.61, 0.45}, {0.67, 0.56}, {0.86, 0.56}}

func distToSegment(p, a, b pt) float64 {
	dx, dy := b.x-a.x, b.y-a.y
	t := ((p.x-a.x)*dx + (p.y-a.y)*dy) / (dx*dx + dy*dy)
	t = math.Max(0, math.Min(1, t))
	ex, ey := p.x-(a.x+t*dx), p.y-(a.y+t*dy)
	return math.Hypot(ex, ey)
}

func lerp(a, b uint8, t float64) float64 { return float64(a) + (float64(b)-float64(a))*t }

// Status is what the dot of the status icon (notification area, menu bar) shows.
type Status int

// Statuses of the status icon.
const (
	StatusOK      Status = iota // green: the internet and every website are up
	StatusWarning               // amber: one of your websites is down
	StatusDown                  // red: the internet is down
	StatusUnknown               // grey: not known yet (loading, first check)
)

var statusColors = map[Status]color.NRGBA{
	StatusOK:      {0x22, 0xc5, 0x5e, 255},
	StatusWarning: {0xf5, 0x9e, 0x0b, 255},
	StatusDown:    {0xef, 0x44, 0x44, 255},
	StatusUnknown: {0x9c, 0xa3, 0xaf, 255},
}

// Render draws the icon at size x size pixels.
func Render(size int, style Style) *image.NRGBA { return render(size, style, StatusOK) }

// StatusImage draws the icon with the dot showing status (a larger dot at
// small sizes, so it can be seen in the notification area or menu bar).
func StatusImage(size int, status Status) *image.NRGBA { return render(size, Windows, status) }

// StatusPNG encodes StatusImage.
func StatusPNG(size int, status Status) []byte {
	var buf bytes.Buffer
	png.Encode(&buf, StatusImage(size, status)) //nolint:errcheck // bytes.Buffer cannot fail
	return buf.Bytes()
}

// StatusDIB is StatusImage as the data of one .ico image (for CreateIconFromResourceEx).
func StatusDIB(size int, status Status) []byte { return dib(StatusImage(size, status)) }

func render(size int, style Style, status Status) *image.NRGBA {
	pad := 0.02
	if style == MacOS {
		pad = 100.0 / 1024
	}
	body := 1 - 2*pad
	radius := 0.225
	thick := math.Max(0.085, 1.7/(float64(size)*body)) // keep the line visible at 16 px
	dot, dotR, ring := pt{0.76, 0.26}, 0.095, 0.035
	if size <= 24 {
		dotR, ring = 0.13, 0.0
	}
	if status != StatusOK && size <= 48 { // a status must be seen at a glance
		dot, dotR, ring = pt{0.74, 0.28}, 0.2, 0.05
	}
	top, bottom := color.NRGBA{0x3b, 0x82, 0xf6, 255}, color.NRGBA{0x1d, 0x4e, 0xd8, 255}
	green := statusColors[status]

	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	const ss = 4 // 4x4 supersampling
	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var r, g, b, a float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					x := (float64(px) + (float64(sx)+0.5)/ss) / float64(size)
					y := (float64(py) + (float64(sy)+0.5)/ss) / float64(size)
					u, v := (x-pad)/body, (y-pad)/body // body coordinates
					qx := math.Max(math.Abs(u-0.5)-(0.5-radius), 0)
					qy := math.Max(math.Abs(v-0.5)-(0.5-radius), 0)
					if u < 0 || u > 1 || v < 0 || v > 1 || qx*qx+qy*qy > radius*radius {
						continue // outside the rounded square: transparent
					}
					cr, cg, cb := lerp(top.R, bottom.R, v), lerp(top.G, bottom.G, v), lerp(top.B, bottom.B, v)
					p := pt{u, v}
					d := math.Hypot(u-dot.x, v-dot.y)
					onLine := false
					for i := 0; i+1 < len(pulse); i++ {
						if distToSegment(p, pulse[i], pulse[i+1]) <= thick/2 {
							onLine = true
							break
						}
					}
					switch {
					case d <= dotR:
						cr, cg, cb = float64(green.R), float64(green.G), float64(green.B)
					case d <= dotR+ring || onLine:
						cr, cg, cb = 255, 255, 255
					}
					r, g, b, a = r+cr, g+cg, b+cb, a+1
				}
			}
			if a == 0 {
				continue
			}
			n := float64(ss * ss)
			img.SetNRGBA(px, py, color.NRGBA{uint8(r/a + 0.5), uint8(g/a + 0.5), uint8(b/a + 0.5), uint8(255*a/n + 0.5)})
		}
	}
	return img
}

// PNG encodes the icon at one size.
func PNG(size int, style Style) []byte {
	var buf bytes.Buffer
	png.Encode(&buf, Render(size, style)) //nolint:errcheck // bytes.Buffer cannot fail
	return buf.Bytes()
}

// WindowsSizes are the sizes stored in .ico files and Windows executables.
var WindowsSizes = []int{16, 20, 24, 32, 40, 48, 64, 128, 256}

// IconImage is the data of one image in an icon: a PNG (256 px) or a DIB.
type IconImage struct {
	Size int
	Data []byte
}

// WindowsImages renders the Windows icon sizes (DIB below 256 px, PNG at 256 px).
func WindowsImages(sizes []int) []IconImage {
	out := make([]IconImage, 0, len(sizes))
	for _, s := range sizes {
		if s >= 256 {
			out = append(out, IconImage{s, PNG(s, Windows)})
		} else {
			out = append(out, IconImage{s, dib(Render(s, Windows))})
		}
	}
	return out
}

// dib encodes a 32-bit BGRA bitmap with an AND mask, as stored in .ico files.
func dib(img *image.NRGBA) []byte {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	var buf bytes.Buffer
	hdr := struct {
		Size                          uint32
		Width, Height                 int32
		Planes, BitCount              uint16
		Compression, SizeImage        uint32
		XPels, YPels, ClrUsed, ClrImp int32
	}{40, int32(w), int32(2 * h), 1, 32, 0, uint32(w * h * 4), 0, 0, 0, 0}
	binary.Write(&buf, binary.LittleEndian, hdr) //nolint:errcheck
	for y := h - 1; y >= 0; y-- {                // bottom-up
		for x := 0; x < w; x++ {
			c := img.NRGBAAt(x, y)
			buf.Write([]byte{c.B, c.G, c.R, c.A})
		}
	}
	stride := ((w + 31) / 32) * 4
	for y := h - 1; y >= 0; y-- {
		row := make([]byte, stride)
		for x := 0; x < w; x++ {
			if img.NRGBAAt(x, y).A == 0 {
				row[x/8] |= 0x80 >> (x % 8)
			}
		}
		buf.Write(row)
	}
	return buf.Bytes()
}

// ICO encodes images as a .ico file.
func ICO(images []IconImage) []byte {
	var buf bytes.Buffer
	binary.Write(&buf, binary.LittleEndian, [3]uint16{0, 1, uint16(len(images))}) //nolint:errcheck
	offset := 6 + 16*len(images)
	for _, im := range images {
		wh := byte(im.Size)
		if im.Size >= 256 {
			wh = 0
		}
		buf.Write([]byte{wh, wh, 0, 0})
		binary.Write(&buf, binary.LittleEndian, [2]uint16{1, 32})                                //nolint:errcheck
		binary.Write(&buf, binary.LittleEndian, [2]uint32{uint32(len(im.Data)), uint32(offset)}) //nolint:errcheck
		offset += len(im.Data)
	}
	for _, im := range images {
		buf.Write(im.Data)
	}
	return buf.Bytes()
}

// ICNS encodes the macOS icon file (PNG entries, 16 px to 1024 px).
func ICNS() []byte {
	entries := []struct {
		kind string
		size int
	}{
		{"icp4", 16}, {"icp5", 32}, {"icp6", 64}, {"ic07", 128}, {"ic08", 256}, {"ic09", 512}, {"ic10", 1024},
		{"ic11", 32}, {"ic12", 64}, {"ic13", 256}, {"ic14", 512},
	}
	cache := map[int][]byte{}
	var body bytes.Buffer
	for _, e := range entries {
		data, ok := cache[e.size]
		if !ok {
			data = PNG(e.size, MacOS)
			cache[e.size] = data
		}
		body.WriteString(e.kind)
		binary.Write(&body, binary.BigEndian, uint32(8+len(data))) //nolint:errcheck
		body.Write(data)
	}
	var out bytes.Buffer
	out.WriteString("icns")
	binary.Write(&out, binary.BigEndian, uint32(8+body.Len())) //nolint:errcheck
	out.Write(body.Bytes())
	return out.Bytes()
}
