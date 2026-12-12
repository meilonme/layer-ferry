package brand

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"testing"
)

func TestICOFrames(t *testing.T) {
	ico, err := ICO()
	if err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint16(ico[2:]) != 1 {
		t.Fatal("not ICO")
	}
	sizes := []int{16, 20, 24, 32, 40, 48, 64, 128, 256}
	if int(binary.LittleEndian.Uint16(ico[4:])) != len(sizes) {
		t.Fatal("unexpected frame count")
	}
	for i, size := range sizes {
		e := ico[6+i*16:]
		n := int(binary.LittleEndian.Uint32(e[8:]))
		off := int(binary.LittleEndian.Uint32(e[12:]))
		if off < 6+16*len(sizes) || n <= 0 || off+n > len(ico) {
			t.Fatal("invalid icon frame bounds")
		}
		im, err := png.Decode(bytes.NewReader(ico[off : off+n]))
		if err != nil {
			t.Fatal(err)
		}
		if im.Bounds().Dx() != size || im.Bounds().Dy() != size {
			t.Fatal("invalid icon size")
		}
		_, _, _, a := im.At(0, 0).RGBA()
		if a != 0 {
			t.Fatal("corner is not transparent")
		}
		_, _, _, a = im.At(size/2, size/2).RGBA()
		if a == 0 {
			t.Fatal("center is transparent")
		}
	}
}
