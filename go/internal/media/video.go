package media

import (
	"bytes"
	"encoding/binary"
	"io"
	"math/bits"
	"time"
)

// parseMatroska reads DateUTC from the segment information of MKV and WebM.
func parseMatroska(r io.ReaderAt, size int64, m *Meta) {
	const segment, info, dateUTC, cluster = 0x18538067, 0x1549A966, 0x4461, 0x1F43B675
	off, end := int64(0), size
	for range 1000 {
		id, n, body := matroskaElement(r, off)
		if body == 0 || id == cluster || off >= end {
			return
		}
		switch id {
		case segment:
			off = body
			continue
		case info:
			off, end = body, min(end, body+n)
			continue
		case dateUTC:
			if b := readBlock(r, body, 8); b != nil && n == 8 {
				ns := int64(binary.BigEndian.Uint64(b)) // since 2001
				if t := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(ns)).Truncate(time.Second); plausible(t) {
					m.Taken, m.UTC = t, true
				}
			}
			return
		}
		if n > end-body {
			return
		}
		off = body + n
	}
}

// matroskaElement returns the header of the element at off; body is 0 if there
// is none.
func matroskaElement(r io.ReaderAt, off int64) (id uint32, n, body int64) {
	b := make([]byte, 12)
	got, _ := r.ReadAt(b, off)
	b = b[:got]
	if len(b) == 0 || b[0] < 0x10 {
		return 0, 0, 0
	}
	l := bits.LeadingZeros8(b[0]) + 1
	if len(b) <= l {
		return 0, 0, 0
	}
	for _, x := range b[:l] {
		id = id<<8 | uint32(x)
	}
	b = b[l:]
	s := bits.LeadingZeros8(b[0]) + 1
	if s > 8 || len(b) < s {
		return 0, 0, 0
	}
	v := uint64(b[0]) & (1<<(8-s) - 1)
	for _, x := range b[1:s] {
		v = v<<8 | uint64(x)
	}
	return id, int64(v), off + int64(l+s)
}

// parseTransportStream reads the recording time that AVCHD camcorders store
// in the H.264 stream. It is wall clock time.
func parseTransportStream(r io.ReaderAt, m *Meta) {
	b := make([]byte, 4<<20)
	n, _ := r.ReadAt(b, 0)
	b = b[:n]
	packet, start := 188, 0
	if len(b) > 196 && b[0] != 0x47 || len(b) > 188 && b[188] != 0x47 { // M2TS has a time code before each packet
		packet, start = 192, 4
	}
	streams := map[uint16][]byte{}
	for p := start; p+188 <= len(b) && b[p] == 0x47; p += packet {
		x := b[p : p+188]
		payload := 4
		if x[3]&0x20 != 0 { // adaptation field
			payload += 1 + int(x[4])
		}
		if x[3]&0x10 != 0 && payload < 188 {
			pid := binary.BigEndian.Uint16(x[1:]) & 0x1FFF
			streams[pid] = append(streams[pid], x[payload:]...)
		}
	}
	for _, s := range streams {
		if t := findMDPM(s); !t.IsZero() {
			m.Taken = t
			return
		}
	}
}

func findMDPM(b []byte) time.Time {
	for {
		i := bytes.Index(b, []byte("MDPM"))
		if i < 0 || i+5 > len(b) {
			return time.Time{}
		}
		b = b[i+4:]
		var date, clock []byte
		for n, e := int(b[0]), b[1:]; n > 0 && len(e) >= 5; n, e = n-1, e[5:] {
			switch e[0] {
			case 0x18: // time zone, century, year, month
				date = e[2:5]
			case 0x19: // day, hour, minute, second
				clock = e[1:5]
			}
		}
		if date == nil || clock == nil {
			continue
		}
		digits := ""
		for _, x := range append(bytes.Clone(date), clock...) {
			digits += string([]byte{'0' + x>>4, '0' + x&15})
		}
		if t, err := time.Parse("20060102150405", digits); err == nil && plausible(t) {
			return t
		}
	}
}
