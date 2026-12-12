// Package brand defines the LayerFerry layered emblem, shared by the
// runtime window and the Windows executable resources. No external assets.
package brand

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
)

type point struct{ x, y float64 }

// Segments uses the same 24-unit geometry for both the native vector
// sidebar icon and the rasterized executable/window icon.
func Segments() [][4]float64 {
	return [][4]float64{
		{12, 3, 21, 8}, {21, 8, 12, 13}, {12, 13, 3, 8}, {3, 8, 12, 3},
		{3, 13, 12, 18}, {12, 18, 21, 13},
		{3, 18, 12, 23}, {12, 23, 21, 18},
	}
}

var layers = func() [][2]point {
	var out [][2]point
	for _, s := range Segments() {
		out = append(out, [2]point{{s[0], s[1]}, {s[2], s[3]}})
	}
	return out
}()

func segmentDistance(x, y float64, s [2]point) float64 {
	a, b := s[0], s[1]
	dx, dy := b.x-a.x, b.y-a.y
	t := math.Max(0, math.Min(1, ((x-a.x)*dx+(y-a.y)*dy)/(dx*dx+dy*dy)))
	return math.Hypot(x-a.x-t*dx, y-a.y-t*dy)
}
func sample(x, y float64) color.NRGBA {
	dx, dy := math.Max(math.Abs(x-32)-21, 0), math.Max(math.Abs(y-32)-21, 0)
	if math.Hypot(dx, dy) > 9 {
		return color.NRGBA{}
	}
	bg := color.NRGBA{30, 75, 105, 255}
	for _, s := range layers {
		if segmentDistance((x-10)/44*24, (y-10)/44*24, s) <= 1.1 {
			return color.NRGBA{112, 210, 243, 255}
		}
	}
	return bg
}

// Image rasterizes the rounded tile and layered emblem with 4x4 supersampling.
func Image(size int) *image.NRGBA {
	im := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var a, r, g, b int
			for j := 0; j < 4; j++ {
				for i := 0; i < 4; i++ {
					c := sample((float64(x)+(float64(i)+.5)/4)*64/float64(size), (float64(y)+(float64(j)+.5)/4)*64/float64(size))
					alpha := int(c.A)
					a += alpha
					r += int(c.R) * alpha
					g += int(c.G) * alpha
					b += int(c.B) * alpha
				}
			}
			if a > 0 {
				im.SetNRGBA(x, y, color.NRGBA{uint8(r / a), uint8(g / a), uint8(b / a), uint8((a + 8) / 16)})
			}
		}
	}
	return im
}

// ICO writes a multi-resolution Windows icon using PNG-compressed frames.
func ICO() ([]byte, error) {
	sizes := []int{16, 20, 24, 32, 40, 48, 64, 128, 256}
	data := make([][]byte, len(sizes))
	for i, s := range sizes {
		var b bytes.Buffer
		if err := png.Encode(&b, Image(s)); err != nil {
			return nil, err
		}
		data[i] = b.Bytes()
	}
	header := make([]byte, 6+16*len(sizes))
	binary.LittleEndian.PutUint16(header[2:], 1)
	binary.LittleEndian.PutUint16(header[4:], uint16(len(sizes)))
	offset := len(header)
	for i, s := range sizes {
		e := header[6+i*16:]
		e[0] = byte(s)
		e[1] = byte(s)
		binary.LittleEndian.PutUint16(e[4:], 1)
		binary.LittleEndian.PutUint16(e[6:], 32)
		binary.LittleEndian.PutUint32(e[8:], uint32(len(data[i])))
		binary.LittleEndian.PutUint32(e[12:], uint32(offset))
		offset += len(data[i])
	}
	for _, frame := range data {
		header = append(header, frame...)
	}
	return header, nil
}
