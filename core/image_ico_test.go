package core

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func buildDIBICO(t *testing.T, w, h, bitCount int, zeroAlpha bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	// ICONDIR
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0)) // reserved
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1)) // type = ICO
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1)) // count = 1

	xorStride := ((w*bitCount + 31) / 32) * 4
	andStride := ((w + 31) / 32) * 4
	dibSize := 40 + xorStride*h + andStride*h

	// ICONDIRENTRY
	buf.WriteByte(byte(w))
	buf.WriteByte(byte(h))
	buf.WriteByte(0)
	buf.WriteByte(0)
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(bitCount))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(dibSize))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(22))

	// BITMAPINFOHEADER
	_ = binary.Write(&buf, binary.LittleEndian, uint32(40))
	_ = binary.Write(&buf, binary.LittleEndian, int32(w))
	_ = binary.Write(&buf, binary.LittleEndian, int32(h*2))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(bitCount))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0)) // BI_RGB
	_ = binary.Write(&buf, binary.LittleEndian, uint32(xorStride*h))
	_ = binary.Write(&buf, binary.LittleEndian, int32(0))
	_ = binary.Write(&buf, binary.LittleEndian, int32(0))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))

	// XOR pixels (bottom-up): solid red-ish BGR(0x22, 0x44, 0xee)
	for range h {
		row := make([]byte, xorStride)
		for x := range w {
			if bitCount == 32 {
				row[x*4] = 0x22
				row[x*4+1] = 0x44
				row[x*4+2] = 0xee
				if !zeroAlpha {
					row[x*4+3] = 0xff
				}
			} else if bitCount == 24 {
				row[x*3] = 0x22
				row[x*3+1] = 0x44
				row[x*3+2] = 0xee
			}
		}
		buf.Write(row)
	}
	// AND mask: top-left pixel (row h-1 in bottom-up) transparent (bit 0x80 set).
	for y := range h {
		mask := make([]byte, andStride)
		if y == h-1 {
			mask[0] = 0x80
		}
		buf.Write(mask)
	}
	return buf.Bytes()
}

func buildPNGICO(t *testing.T, small, large int) []byte {
	t.Helper()
	encodePNG := func(size int, c color.NRGBA) []byte {
		img := image.NewNRGBA(image.Rect(0, 0, size, size))
		img.SetNRGBA(0, 0, c)
		var out bytes.Buffer
		if err := png.Encode(&out, img); err != nil {
			t.Fatal(err)
		}
		return out.Bytes()
	}
	pSmall := encodePNG(small, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
	pLarge := encodePNG(large, color.NRGBA{R: 200, G: 100, B: 50, A: 255})

	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(2))

	off1 := uint32(6 + 2*16)
	off2 := off1 + uint32(len(pSmall))

	writeEntry := func(size int, data []byte, off uint32) {
		buf.WriteByte(byte(size))
		buf.WriteByte(byte(size))
		buf.WriteByte(0)
		buf.WriteByte(0)
		_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
		_ = binary.Write(&buf, binary.LittleEndian, uint16(32))
		_ = binary.Write(&buf, binary.LittleEndian, uint32(len(data)))
		_ = binary.Write(&buf, binary.LittleEndian, off)
	}
	writeEntry(small, pSmall, off1)
	writeEntry(large, pLarge, off2)
	buf.Write(pSmall)
	buf.Write(pLarge)
	return buf.Bytes()
}

func TestDecodeICO32BitZeroAlphaUsesANDMask(t *testing.T) {
	raw := buildDIBICO(t, 4, 4, 32, true)
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("DecodeConfig: %v", err)
	}
	if format != "ico" || cfg.Width != 4 || cfg.Height != 4 {
		t.Fatalf("cfg = %+v format = %q", cfg, format)
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	topLeft := color.NRGBAModel.Convert(img.At(0, 0)).(color.NRGBA)
	center := color.NRGBAModel.Convert(img.At(2, 2)).(color.NRGBA)
	if topLeft.A != 0 {
		t.Fatalf("topLeft alpha = %d, want 0 from AND mask", topLeft.A)
	}
	if center.R != 0xee || center.G != 0x44 || center.B != 0x22 || center.A != 255 {
		t.Fatalf("center = %+v, want {238 68 34 255}", center)
	}
}

func TestDecodeICOPicksLargestEmbeddedPNG(t *testing.T) {
	raw := buildPNGICO(t, 16, 48)
	img, format, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if format != "ico" || img.Bounds().Dx() != 48 || img.Bounds().Dy() != 48 {
		t.Fatalf("got %s %v, want ico 48x48", format, img.Bounds())
	}
	px := color.NRGBAModel.Convert(img.At(0, 0)).(color.NRGBA)
	if px.R != 200 || px.G != 100 || px.B != 50 {
		t.Fatalf("pixel = %+v, want largest PNG entry", px)
	}
}

func TestDecodeICORejectsCorruptHeader(t *testing.T) {
	if _, _, err := image.Decode(bytes.NewReader([]byte("\x00\x00\x01\x00\x00\x00"))); err == nil {
		t.Fatal("expected error for zero-entry ICO")
	}
}
