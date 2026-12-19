package core

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
)

const (
	icoMaxFileBytes = 16 << 20
	icoMaxSide      = 1024
)

var errInvalidICO = errors.New("core: invalid ICO image")

func init() {
	image.RegisterFormat("ico", "\x00\x00\x01\x00", decodeICO, decodeICOConfig)
}

type icoDirEntry struct {
	width    int
	height   int
	bitCount int
	offset   uint32
	size     uint32
}

func parseICODirectory(data []byte) ([]icoDirEntry, error) {
	if len(data) < 6 {
		return nil, errInvalidICO
	}
	if binary.LittleEndian.Uint16(data[0:2]) != 0 || binary.LittleEndian.Uint16(data[2:4]) != 1 {
		return nil, errInvalidICO
	}
	count := int(binary.LittleEndian.Uint16(data[4:6]))
	if count <= 0 || len(data) < 6+count*16 {
		return nil, errInvalidICO
	}
	entries := make([]icoDirEntry, 0, count)
	for i := range count {
		base := 6 + i*16
		w := int(data[base])
		h := int(data[base+1])
		if w == 0 {
			w = 256
		}
		if h == 0 {
			h = 256
		}
		bitCount := int(binary.LittleEndian.Uint16(data[base+6 : base+8]))
		size := binary.LittleEndian.Uint32(data[base+8 : base+12])
		offset := binary.LittleEndian.Uint32(data[base+12 : base+16])
		if size == 0 || uint64(offset)+uint64(size) > uint64(len(data)) {
			continue
		}
		entries = append(entries, icoDirEntry{
			width:    w,
			height:   h,
			bitCount: bitCount,
			offset:   offset,
			size:     size,
		})
	}
	if len(entries) == 0 {
		return nil, errInvalidICO
	}
	return entries, nil
}

func bestICOEntry(entries []icoDirEntry) icoDirEntry {
	best := entries[0]
	for _, e := range entries[1:] {
		bestArea := best.width * best.height
		eArea := e.width * e.height
		if eArea > bestArea || (eArea == bestArea && e.bitCount > best.bitCount) {
			best = e
		}
	}
	return best
}

func readICOLimited(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, icoMaxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > icoMaxFileBytes {
		return nil, errInvalidICO
	}
	return data, nil
}

func decodeICOConfig(r io.Reader) (image.Config, error) {
	data, err := readICOLimited(r)
	if err != nil {
		return image.Config{}, err
	}
	entries, err := parseICODirectory(data)
	if err != nil {
		return image.Config{}, err
	}
	best := bestICOEntry(entries)
	payload := data[best.offset : best.offset+best.size]
	if bytes.HasPrefix(payload, []byte("\x89PNG\r\n\x1a\n")) {
		return png.DecodeConfig(bytes.NewReader(payload))
	}
	w, h, _, err := parseICODIBDimensions(payload, best)
	if err != nil {
		return image.Config{}, err
	}
	return image.Config{
		ColorModel: color.NRGBAModel,
		Width:      w,
		Height:     h,
	}, nil
}

func decodeICO(r io.Reader) (image.Image, error) {
	data, err := readICOLimited(r)
	if err != nil {
		return nil, err
	}
	entries, err := parseICODirectory(data)
	if err != nil {
		return nil, err
	}
	best := bestICOEntry(entries)
	payload := data[best.offset : best.offset+best.size]
	if bytes.HasPrefix(payload, []byte("\x89PNG\r\n\x1a\n")) {
		return png.Decode(bytes.NewReader(payload))
	}
	return decodeICODIB(payload, best)
}

func parseICODIBDimensions(payload []byte, entry icoDirEntry) (w, h int, topDown bool, err error) {
	if len(payload) < 40 {
		return 0, 0, false, errInvalidICO
	}
	headerSize := int(binary.LittleEndian.Uint32(payload[0:4]))
	if headerSize < 40 || headerSize > len(payload) {
		return 0, 0, false, errInvalidICO
	}
	rawW := int(int32(binary.LittleEndian.Uint32(payload[4:8])))
	rawH := int(int32(binary.LittleEndian.Uint32(payload[8:12])))
	if rawH < 0 {
		topDown = true
		rawH = -rawH
	}
	w = rawW
	h = rawH / 2
	if w <= 0 || h <= 0 {
		w, h = entry.width, entry.height
	}
	if w <= 0 || h <= 0 || w > icoMaxSide || h > icoMaxSide {
		return 0, 0, false, errInvalidICO
	}
	return w, h, topDown, nil
}

func decodeICODIB(payload []byte, entry icoDirEntry) (image.Image, error) {
	w, h, topDown, err := parseICODIBDimensions(payload, entry)
	if err != nil {
		return nil, err
	}
	headerSize := int(binary.LittleEndian.Uint32(payload[0:4]))
	bitCount := int(binary.LittleEndian.Uint16(payload[14:16]))
	compression := binary.LittleEndian.Uint32(payload[16:20])
	if compression != 0 {
		return nil, errInvalidICO
	}
	clrUsed := int(binary.LittleEndian.Uint32(payload[32:36]))

	paletteCount := 0
	switch bitCount {
	case 1, 4, 8:
		paletteCount = clrUsed
		if paletteCount == 0 {
			paletteCount = 1 << bitCount
		}
	case 24, 32:
	default:
		return nil, errInvalidICO
	}

	paletteStart := headerSize
	pixelStart := paletteStart + paletteCount*4
	if pixelStart > len(payload) {
		return nil, errInvalidICO
	}
	palette := make([]color.NRGBA, paletteCount)
	for i := range paletteCount {
		p := payload[paletteStart+i*4 : paletteStart+i*4+4]
		palette[i] = color.NRGBA{R: p[2], G: p[1], B: p[0], A: 255}
	}

	xorStride := ((w*bitCount + 31) / 32) * 4
	xorEnd := pixelStart + xorStride*h
	if xorEnd > len(payload) {
		return nil, errInvalidICO
	}
	xorData := payload[pixelStart:xorEnd]

	andStride := ((w + 31) / 32) * 4
	hasAND := xorEnd+andStride*h <= len(payload)
	var andData []byte
	if hasAND {
		andData = payload[xorEnd : xorEnd+andStride*h]
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	anyAlpha := false

	for y := range h {
		srcRow := y
		if !topDown {
			srcRow = h - 1 - y
		}
		row := xorData[srcRow*xorStride : (srcRow+1)*xorStride]
		for x := range w {
			var c color.NRGBA
			switch bitCount {
			case 32:
				px := row[x*4 : x*4+4]
				c = color.NRGBA{R: px[2], G: px[1], B: px[0], A: px[3]}
				if c.A != 0 {
					anyAlpha = true
				}
			case 24:
				px := row[x*3 : x*3+3]
				c = color.NRGBA{R: px[2], G: px[1], B: px[0], A: 255}
			case 8:
				idx := int(row[x])
				if idx < len(palette) {
					c = palette[idx]
				}
			case 4:
				b := row[x/2]
				idx := int(b & 0x0f)
				if x%2 == 0 {
					idx = int(b >> 4)
				}
				if idx < len(palette) {
					c = palette[idx]
				}
			case 1:
				b := row[x/8]
				idx := int((b >> uint(7-x%8)) & 1)
				if idx < len(palette) {
					c = palette[idx]
				}
			}
			if hasAND && bitCount != 32 {
				maskByte := andData[srcRow*andStride+x/8]
				if (maskByte>>uint(7-x%8))&1 == 1 {
					c.A = 0
				}
			}
			img.SetNRGBA(x, y, c)
		}
	}

	// Older 32-bit ICOs store zero in every alpha byte and rely on the AND mask.
	if bitCount == 32 && !anyAlpha {
		for y := range h {
			srcRow := y
			if !topDown {
				srcRow = h - 1 - y
			}
			for x := range w {
				alpha := uint8(255)
				if hasAND {
					maskByte := andData[srcRow*andStride+x/8]
					if (maskByte>>uint(7-x%8))&1 == 1 {
						alpha = 0
					}
				}
				off := img.PixOffset(x, y)
				img.Pix[off+3] = alpha
			}
		}
	}
	return img, nil
}
