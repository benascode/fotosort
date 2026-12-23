// Package mediatest builds small files with metadata for tests.
package mediatest

import "encoding/binary"

type byteOrder interface {
	binary.ByteOrder
	binary.AppendByteOrder
}

// EXIF builds a TIFF structure with a capture time and a position.
func EXIF(bo byteOrder, taken string) []byte {
	b := []byte("II*\x00")
	if bo.String() == "BigEndian" {
		b = []byte("MM\x00*")
	}
	b = bo.AppendUint32(b, 8)
	entry := func(tag, typ uint16, count, value uint32) {
		b = bo.AppendUint16(b, tag)
		b = bo.AppendUint16(b, typ)
		b = bo.AppendUint32(b, count)
		b = bo.AppendUint32(b, value)
	}
	const exifAt, gpsAt, dataAt = 38, 56, 110
	b = bo.AppendUint16(b, 2)
	entry(0x8769, 4, 1, exifAt)
	entry(0x8825, 4, 1, gpsAt)
	b = bo.AppendUint32(b, 0)
	b = bo.AppendUint16(b, 1)
	entry(0x9003, 2, 20, dataAt)
	b = bo.AppendUint32(b, 0)
	b = bo.AppendUint16(b, 4)
	ref := func(s string) uint32 { return bo.Uint32([]byte(s + "\x00\x00\x00")) }
	entry(1, 2, 2, ref("S"))
	entry(2, 5, 3, dataAt+20)
	entry(3, 2, 2, ref("E"))
	entry(4, 5, 3, dataAt+44)
	b = bo.AppendUint32(b, 0)
	b = append(b, taken...)
	b = append(b, 0)
	for _, v := range []uint32{33, 1, 30, 1, 0, 1, 18, 1, 15, 1, 0, 1} {
		b = bo.AppendUint32(b, v)
	}
	return b
}

// JPEG wraps EXIF data in a file without an image.
func JPEG(exif []byte) []byte {
	b := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 4, 0, 0, 0xFF, 0xE1}
	b = binary.BigEndian.AppendUint16(b, uint16(len(exif)+8))
	b = append(b, "Exif\x00\x00"...)
	b = append(b, exif...)
	return append(b, 0xFF, 0xD9)
}
