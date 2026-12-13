package ui

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"hash/crc32"
)

var pngSignature = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

// EncodeRGBPNG encodes packed 8-bit R,G,B pixels (width*height*3 bytes) into an
// unfiltered 8-bit RGB PNG (depth=8, color=2, interlace=0, filter=0) compatible
// with examples/screens.py.
func EncodeRGBPNG(width, height int, rgb []byte) ([]byte, error) {
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("invalid PNG dimensions %dx%d", width, height)
	}
	stride := width * 3
	if len(rgb) < stride*height {
		return nil, fmt.Errorf("rgb buffer too small: got %d, want %d", len(rgb), stride*height)
	}

	var idat bytes.Buffer
	zw := zlib.NewWriter(&idat)
	filterZero := []byte{0}
	for y := range height {
		if _, err := zw.Write(filterZero); err != nil {
			return nil, err
		}
		row := rgb[y*stride : (y+1)*stride]
		if _, err := zw.Write(row); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}

	var out bytes.Buffer
	out.Grow(8 + 25 + 12 + idat.Len() + 12)
	out.Write(pngSignature)

	var ihdr [13]byte
	binary.BigEndian.PutUint32(ihdr[0:4], uint32(width))
	binary.BigEndian.PutUint32(ihdr[4:8], uint32(height))
	ihdr[8] = 8 // bit depth
	ihdr[9] = 2 // color type: RGB
	writePNGChunk(&out, "IHDR", ihdr[:])
	writePNGChunk(&out, "IDAT", idat.Bytes())
	writePNGChunk(&out, "IEND", nil)
	return out.Bytes(), nil
}

func writePNGChunk(out *bytes.Buffer, kind string, body []byte) {
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(body)))
	out.Write(lenBuf[:])
	out.WriteString(kind)
	out.Write(body)

	h := crc32.NewIEEE()
	_, _ = h.Write([]byte(kind))
	_, _ = h.Write(body)
	var crcBuf [4]byte
	binary.BigEndian.PutUint32(crcBuf[:], h.Sum32())
	out.Write(crcBuf[:])
}
