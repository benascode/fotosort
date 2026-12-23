// Package media reads capture dates and positions from photos and videos.
package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Meta is what the sorter needs to know about a file. All times are wall clock
// times: the clock reading at the place of capture, stored with location UTC.
type Meta struct {
	Taken    time.Time // capture time, zero if unknown
	UTC      bool      // Taken is UTC instead of wall clock time
	Modified time.Time // EXIF DateTime, may stem from an editor
	Scanned  time.Time // set for scans, whose real date is unknown

	Offset      time.Duration // of the wall clock from UTC
	OffsetKnown bool
	Orientation int // EXIF orientation, 0 if unknown

	Lat, Lon float64
	HasGPS   bool
}

const maxMetaBlock = 16 << 20

// ErrFormat means that the file has no metadata that can be read.
var ErrFormat = errors.New("unsupported or damaged metadata")

// Read extracts capture time and position. The format is detected from the
// content because file extensions are not reliable.
func Read(path string) (Meta, error) {
	f, err := os.Open(path)
	if err != nil {
		return Meta{}, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return Meta{}, err
	}
	return parseMeta(f, st.Size())
}

func parseMeta(r io.ReaderAt, size int64) (Meta, error) {
	head := make([]byte, 16)
	n, err := r.ReadAt(head, 0)
	if err != nil && err != io.EOF {
		return Meta{}, err
	}
	if n < len(head) {
		return Meta{}, ErrFormat
	}
	var m Meta
	switch {
	case head[0] == 0xFF && head[1] == 0xD8:
		parseJPEG(r, 0, size, &m)
	case string(head[:4]) == "\x89PNG":
		parsePNG(r, size, &m)
	case string(head[:4]) == "RIFF" && string(head[8:12]) == "WEBP":
		parseWebP(r, size, &m)
	case string(head[:4]) == "RIFF" && string(head[8:12]) == "AVI ":
		parseAVI(r, &m)
	case string(head[:8]) == "FUJIFILM":
		if b := readBlock(r, 84, 8); b != nil {
			off := int64(binary.BigEndian.Uint32(b))
			parseJPEG(r, off, min(size, off+int64(binary.BigEndian.Uint32(b[4:]))), &m)
		}
	case string(head[:2]) == "II" || string(head[:2]) == "MM":
		parseTIFF(r, 0, &m)
	case string(head[:4]) == "\x1a\x45\xdf\xa3":
		parseMatroska(r, size, &m)
	case head[0] == 0x47 || head[4] == 0x47:
		parseTransportStream(r, &m)
	case IsBoxType(head[4:8]):
		parseBoxes(r, 0, size, 0, &m)
	default:
		return m, ErrFormat
	}
	return m, nil
}

// readBlock returns n bytes at off, or nil if they are not available.
func readBlock(r io.ReaderAt, off, n int64) []byte {
	if off < 0 || n <= 0 || n > maxMetaBlock {
		return nil
	}
	b := make([]byte, n)
	if got, _ := r.ReadAt(b, off); int64(got) != n {
		return nil
	}
	return b
}

func parseJPEG(r io.ReaderAt, start, end int64, m *Meta) {
	for off := start + 2; off+4 <= end; {
		h := readBlock(r, off, 4)
		if h == nil || h[0] != 0xFF {
			return
		}
		if h[1] == 0xFF { // fill byte
			off++
			continue
		}
		if h[1] == 0xDA || h[1] == 0xD9 {
			return
		}
		n := int64(binary.BigEndian.Uint16(h[2:]))
		if h[1] == 0xE1 && n > 8 {
			if id := readBlock(r, off+4, 6); string(id) == "Exif\x00\x00" {
				parseTIFF(r, off+10, m)
				return
			}
		}
		off += 2 + n
	}
}

func parsePNG(r io.ReaderAt, size int64, m *Meta) {
	for off := int64(8); off+8 <= size; {
		h := readBlock(r, off, 8)
		if h == nil {
			return
		}
		if string(h[4:]) == "eXIf" {
			parseTIFF(r, off+8, m)
			return
		}
		off += 12 + int64(binary.BigEndian.Uint32(h))
	}
}

func parseWebP(r io.ReaderAt, size int64, m *Meta) {
	for off := int64(12); off+8 <= size; {
		h := readBlock(r, off, 8)
		if h == nil {
			return
		}
		if string(h[:4]) == "EXIF" {
			base := off + 8
			if id := readBlock(r, base, 6); string(id) == "Exif\x00\x00" {
				base += 6
			}
			parseTIFF(r, base, m)
			return
		}
		n := int64(binary.LittleEndian.Uint32(h[4:]))
		off += 8 + n + n%2
	}
}

// parseAVI reads the IDIT chunk that digital cameras write into the header.
func parseAVI(r io.ReaderAt, m *Meta) {
	b := make([]byte, 64<<10)
	n, _ := r.ReadAt(b, 0)
	b = b[:n]
	i := bytes.Index(b, []byte("IDIT"))
	if i < 0 || i+8 > len(b) {
		return
	}
	l := int(binary.LittleEndian.Uint32(b[i+4:]))
	if l < 0 || l > 64 || i+8+l > len(b) {
		return
	}
	s := strings.Join(strings.Fields(strings.Trim(string(b[i+8:i+8+l]), "\x00 \r\n")), " ")
	for _, layout := range []string{"Mon Jan 2 15:04:05 2006", "2006:01:02 15:04:05", "2006-01-02 15:04:05", "2006/01/02 15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil && plausible(t) {
			m.Taken = t
			return
		}
		if t, err := time.Parse(layout, titleCase(s)); err == nil && plausible(t) {
			m.Taken = t
			return
		}
	}
}

// titleCase turns "THU JAN 23" into "Thu Jan 23".
func titleCase(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		words[i] = w[:1] + strings.ToLower(w[1:])
	}
	return strings.Join(words, " ")
}

// parseTIFF reads the EXIF structure starting at base. TIFF based raw formats
// (CR2, NEF, ARW, DNG, ORF, RW2, PEF) share it.
func parseTIFF(r io.ReaderAt, base int64, m *Meta) {
	h := readBlock(r, base, 8)
	if h == nil {
		return
	}
	var bo binary.ByteOrder
	switch string(h[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return
	}
	t := tiffReader{r: r, base: base, bo: bo}
	ifd0 := t.ifd(int64(bo.Uint32(h[4:])))
	exif := ifd0
	if e, ok := ifd0[0x8769]; ok {
		exif = t.ifd(int64(bo.Uint32(e.raw[:])))
	}
	get := func(tag uint16) tiffEntry {
		if e, ok := exif[tag]; ok {
			return e
		}
		return ifd0[tag] // some writers misplace the tags
	}
	if m.Orientation == 0 {
		if e := ifd0[0x0112]; e.typ == 3 && bo.Uint16(e.raw[:]) <= 8 {
			m.Orientation = int(bo.Uint16(e.raw[:]))
		}
	}
	if m.Modified.IsZero() {
		m.Modified = parseExifTime(t.ascii(ifd0[0x0132]))
	}
	if m.Taken.IsZero() {
		original, digitized := parseExifTime(t.ascii(get(0x9003))), parseExifTime(t.ascii(get(0x9004)))
		scanner := get(0xA300).raw[0] == 1 || get(0xA300).raw[0] == 2 ||
			scannerName.MatchString(t.ascii(ifd0[0x010F])+" "+t.ascii(ifd0[0x0110])+" "+t.ascii(ifd0[0x0131]))
		exposed := get(0x829A).count > 0 || get(0x829D).count > 0
		switch {
		case !original.IsZero() && (!scanner || !digitized.IsZero() && !original.Equal(digitized)):
			m.Taken = original // dates that people add to their scans count
		case !digitized.IsZero() && !scanner && exposed:
			m.Taken = digitized
		case !digitized.IsZero():
			m.Scanned = digitized
		case !original.IsZero():
			m.Scanned = original
		case scanner:
			m.Scanned = m.Modified
		}
	}
	if off, err := time.Parse("-07:00", t.ascii(get(0x9011))); err == nil {
		_, sec := off.Zone()
		m.Offset, m.OffsetKnown = time.Duration(sec)*time.Second, true
	}
	gps := ifd0 // the GPS block of CR3 files has its tags at the top level
	if e, ok := ifd0[0x8825]; ok {
		gps = t.ifd(int64(bo.Uint32(e.raw[:])))
	}
	lat, ok1 := t.degrees(gps[2], t.ascii(gps[1]), "S")
	lon, ok2 := t.degrees(gps[4], t.ascii(gps[3]), "W")
	if ok1 && ok2 {
		m.setGPS(lat, lon)
	}
	// Without an explicit offset, the time of the satellites reveals it.
	if day, err := time.Parse("2006:01:02", t.ascii(gps[29])); err == nil && !m.OffsetKnown && !m.Taken.IsZero() {
		if hours, ok := t.degrees(gps[7], "+", "-"); ok {
			diff := m.Taken.Sub(day.Add(time.Duration(hours * float64(time.Hour))))
			off := diff.Round(15 * time.Minute)
			if (diff-off).Abs() <= 2*time.Minute && off.Abs() <= 14*time.Hour {
				m.Offset, m.OffsetKnown = off, true
			}
		}
	}
}

var scannerName = regexp.MustCompile(`(?i)scan|silverfast|perfection`)

func (m *Meta) setGPS(lat, lon float64) {
	if math.Abs(lat) <= 90 && math.Abs(lon) <= 180 && (lat != 0 || lon != 0) {
		m.Lat, m.Lon, m.HasGPS = lat, lon, true
	}
}

type tiffEntry struct {
	typ   uint16
	count uint32
	raw   [4]byte
}

type tiffReader struct {
	r    io.ReaderAt
	base int64
	bo   binary.ByteOrder
}

func (t tiffReader) ifd(off int64) map[uint16]tiffEntry {
	out := map[uint16]tiffEntry{}
	c := readBlock(t.r, t.base+off, 2)
	if c == nil || off == 0 {
		return out
	}
	b := readBlock(t.r, t.base+off+2, int64(t.bo.Uint16(c))*12)
	for ; len(b) >= 12; b = b[12:] {
		e := tiffEntry{typ: t.bo.Uint16(b[2:]), count: t.bo.Uint32(b[4:])}
		copy(e.raw[:], b[8:12])
		out[t.bo.Uint16(b)] = e
	}
	return out
}

func (t tiffReader) ascii(e tiffEntry) string {
	if e.typ != 2 || e.count == 0 || e.count > 256 {
		return ""
	}
	b := e.raw[:]
	if e.count > 4 {
		b = readBlock(t.r, t.base+int64(t.bo.Uint32(e.raw[:])), int64(e.count))
	} else {
		b = b[:e.count]
	}
	s, _, _ := strings.Cut(string(b), "\x00")
	return strings.TrimSpace(s)
}

func (t tiffReader) degrees(e tiffEntry, ref, negative string) (float64, bool) {
	if e.typ != 5 || e.count != 3 || ref == "" {
		return 0, false
	}
	b := readBlock(t.r, t.base+int64(t.bo.Uint32(e.raw[:])), 24)
	if b == nil {
		return 0, false
	}
	v := 0.0
	for i, unit := range []float64{1, 60, 3600} {
		num, den := t.bo.Uint32(b[i*8:]), t.bo.Uint32(b[i*8+4:])
		if den == 0 {
			if num != 0 || i == 0 {
				return 0, false
			}
			continue
		}
		v += float64(num) / float64(den) / unit
	}
	if strings.EqualFold(ref, negative) {
		v = -v
	}
	return v, true
}

func parseExifTime(s string) time.Time {
	if len(s) < 19 {
		return time.Time{}
	}
	for _, layout := range []string{"2006:01:02 15:04:05", "2006-01-02 15:04:05", "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, s[:19]); err == nil && plausible(t) {
			return t
		}
	}
	return time.Time{}
}

// plausible rejects the defaults of unset clocks. Older dates are valid:
// people date the scans of their old photos.
func plausible(t time.Time) bool {
	for _, year := range []int{1904, 1970, 1980} {
		if t.Sub(time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)).Abs() <= 24*time.Hour {
			return false
		}
	}
	return InRange(t)
}

// InRange rejects dates before photography and in the future.
func InRange(t time.Time) bool {
	return t.Year() >= 1840 && t.Before(time.Now().AddDate(0, 0, 2))
}

// IsBoxType recognises the start of HEIC, CR3, MOV and MP4 files.
func IsBoxType(b []byte) bool {
	switch string(b) {
	case "ftyp", "moov", "mdat", "wide", "free", "skip", "pnot":
		return true
	}
	return false
}

// parseBoxes walks the ISO base media structure of HEIC, CR3, MOV and MP4.
func parseBoxes(r io.ReaderAt, off, end int64, depth int, m *Meta) {
	for off+8 <= end && depth < 8 {
		h := readBlock(r, off, 8)
		if h == nil {
			return
		}
		n, body := int64(binary.BigEndian.Uint32(h)), off+8
		switch n {
		case 0:
			n = end - off
		case 1:
			b := readBlock(r, off+8, 8)
			if b == nil {
				return
			}
			n, body = int64(binary.BigEndian.Uint64(b)), off+16
		}
		if n < body-off || n > end-off {
			return
		}
		next := off + n
		switch string(h[4:]) {
		case "moov", "udta":
			parseBoxes(r, body, next, depth+1, m)
		case "uuid": // Canon CR3 keeps its CMT boxes in here
			if string(readBlock(r, body, 4)) == "\x85\xc0\xb6\x87" {
				parseBoxes(r, body+16, next, depth+1, m)
			}
		case "CMT1", "CMT2", "CMT4":
			parseTIFF(r, body, m)
		case "mvhd":
			parseMvhd(r, body, m)
		case "\xa9xyz":
			if b := readBlock(r, body, next-body); len(b) > 4 {
				m.parseISO6709(string(b[4:]))
			}
		case "meta":
			if b := readBlock(r, body, next-body); b != nil {
				if len(b) >= 8 && string(b[4:8]) != "hdlr" { // full box with version and flags
					b = b[4:]
				}
				parseMetaBox(r, b, m)
			}
		}
		off = next
	}
}

// parseMvhd reads the creation time, which is UTC.
func parseMvhd(r io.ReaderAt, off int64, m *Meta) {
	b := readBlock(r, off, 12)
	if b == nil || !m.Taken.IsZero() {
		return
	}
	sec := int64(binary.BigEndian.Uint32(b[4:]))
	if b[0] == 1 {
		sec = int64(binary.BigEndian.Uint64(b[4:]))
	}
	const epoch1904 = 2082844800
	if sec <= epoch1904 || sec > epoch1904+1<<33 {
		return
	}
	if t := time.Unix(sec-epoch1904, 0).UTC(); plausible(t) {
		m.Taken, m.UTC = t, true
	}
}

// WallClock keeps the local date and time and drops the time zone.
func WallClock(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.UTC)
}

type box struct {
	typ  string
	body []byte
}

func splitBoxes(b []byte) []box {
	var out []box
	for len(b) >= 8 {
		n := uint64(binary.BigEndian.Uint32(b))
		if n == 0 {
			n = uint64(len(b))
		}
		if n < 8 || n > uint64(len(b)) {
			break
		}
		out = append(out, box{string(b[4:8]), b[8:n]})
		b = b[n:]
	}
	return out
}

// parseMetaBox handles both the item list of HEIC images and the key/value
// list of QuickTime movies.
func parseMetaBox(r io.ReaderAt, b []byte, m *Meta) {
	var keys []string
	exifID, haveExif := uint32(0), false
	boxes := splitBoxes(b)
	for _, x := range boxes {
		switch x.typ {
		case "keys":
			if len(x.body) > 8 {
				for _, k := range splitBoxes(x.body[8:]) {
					keys = append(keys, string(k.body))
				}
			}
		case "iinf":
			exifID, haveExif = findExifItem(x.body)
		}
	}
	for _, x := range boxes {
		switch {
		case x.typ == "ilst" && len(keys) > 0:
			for _, item := range splitBoxes(x.body) {
				i := binary.BigEndian.Uint32([]byte(item.typ))
				if i == 0 || uint64(i) > uint64(len(keys)) {
					continue
				}
				for _, d := range splitBoxes(item.body) {
					if d.typ == "data" && len(d.body) > 8 {
						m.setMovieKey(keys[i-1], string(d.body[8:]))
					}
				}
			}
		case x.typ == "iloc" && haveExif:
			if off, ok := locateItem(x.body, exifID); ok {
				if h := readBlock(r, off, 4); h != nil {
					parseTIFF(r, off+4+int64(binary.BigEndian.Uint32(h)), m)
				}
			}
		}
	}
}

func (m *Meta) setMovieKey(key, value string) {
	switch key {
	case "com.apple.quicktime.creationdate":
		for _, layout := range []string{"2006-01-02T15:04:05-0700", time.RFC3339} {
			if t, err := time.Parse(layout, value); err == nil && plausible(WallClock(t)) {
				m.Taken, m.UTC = WallClock(t), false // better than mvhd: includes the offset
				_, sec := t.Zone()
				m.Offset, m.OffsetKnown = time.Duration(sec)*time.Second, true
				return
			}
		}
	case "com.apple.quicktime.location.ISO6709":
		m.parseISO6709(value)
	}
}

var iso6709 = regexp.MustCompile(`^([+-]\d{2}(?:\.\d+)?)([+-]\d{3}(?:\.\d+)?)`)

func (m *Meta) parseISO6709(s string) {
	if g := iso6709.FindStringSubmatch(s); g != nil {
		lat, _ := strconv.ParseFloat(g[1], 64)
		lon, _ := strconv.ParseFloat(g[2], 64)
		m.setGPS(lat, lon)
	}
}

func findExifItem(b []byte) (uint32, bool) {
	skip := 6
	if len(b) > 0 && b[0] != 0 {
		skip = 8
	}
	if len(b) < skip {
		return 0, false
	}
	for _, x := range splitBoxes(b[skip:]) {
		if x.typ != "infe" || len(x.body) < 12 {
			continue
		}
		switch x.body[0] {
		case 2:
			if string(x.body[8:12]) == "Exif" {
				return uint32(binary.BigEndian.Uint16(x.body[4:])), true
			}
		case 3:
			if len(x.body) >= 14 && string(x.body[10:14]) == "Exif" {
				return binary.BigEndian.Uint32(x.body[4:]), true
			}
		}
	}
	return 0, false
}

// byteCursor reads big endian integers and remembers whether it ran out of data.
type byteCursor struct {
	b   []byte
	bad bool
}

func (c *byteCursor) uint(n int) uint64 {
	if len(c.b) < n {
		c.bad = true
		return 0
	}
	v := uint64(0)
	for _, x := range c.b[:n] {
		v = v<<8 | uint64(x)
	}
	c.b = c.b[n:]
	return v
}

// locateItem returns the file offset of an item from an iloc box.
func locateItem(b []byte, id uint32) (int64, bool) {
	c := &byteCursor{b: b}
	version := c.uint(1)
	c.uint(3)
	sizes := c.uint(2)
	offsetSize, lengthSize := int(sizes>>12), int(sizes>>8&15)
	baseSize, indexSize := int(sizes>>4&15), int(sizes&15)
	idSize := 2
	if version == 2 {
		idSize = 4
	}
	if version == 0 {
		indexSize = 0
	}
	if offsetSize == 0 || lengthSize == 0 { // also keeps damaged files from looping
		return 0, false
	}
	for n := c.uint(idSize); n > 0 && !c.bad; n-- {
		item := c.uint(idSize)
		method := uint64(0)
		if version > 0 {
			method = c.uint(2) & 15
		}
		c.uint(2)
		base := c.uint(baseSize)
		for i, extents := uint64(0), c.uint(2); i < extents && !c.bad; i++ {
			c.uint(indexSize)
			off := c.uint(offsetSize)
			c.uint(lengthSize)
			if item == uint64(id) && i == 0 && !c.bad {
				return int64(base + off), method == 0
			}
		}
	}
	return 0, false
}

var nameDate = regexp.MustCompile(`(?:^|\D)((?:19|20)\d{2})([-_.]?)(\d{2})([-_.]?)(\d{2})(?:(?:[-_ T.]| um | at )(\d{2})[-_.:h]?(\d{2})[-_.:m]?(\d{2}))?(?:\D|$)`)

var nameClock12 = regexp.MustCompile(`(?i) at (\d{1,2})\.(\d{2})\.(\d{2})\s*\x{202f}?([ap]m)`)

// DateFromName recognises names such as IMG-20140123-WA0001,
// IMG_20140123_143512 and "Bildschirmfoto 2014-01-23 um 14.35.12".
func DateFromName(name string) (t time.Time, hasTime bool) {
	g := nameDate.FindStringSubmatch(name)
	if g == nil || g[2] != g[4] {
		return time.Time{}, false
	}
	day, err := time.Parse("20060102", g[1]+g[3]+g[5])
	if err != nil || !InRange(day) {
		return time.Time{}, false
	}
	if c := nameClock12.FindStringSubmatch(name); c != nil { // "Screenshot 2024-01-23 at 2.35.12 PM"
		if clock, err := time.Parse("3:04:05PM", c[1]+":"+c[2]+":"+c[3]+strings.ToUpper(c[4])); err == nil {
			return day.Add(clock.Sub(DayOf(clock))), true
		}
	}
	if g[6] != "" {
		if full, err := time.Parse("20060102150405", g[1]+g[3]+g[5]+g[6]+g[7]+g[8]); err == nil {
			return full, true
		}
	}
	return day, false
}

// DayOf returns midnight.
func DayOf(t time.Time) time.Time { return t.Truncate(24 * time.Hour) }
