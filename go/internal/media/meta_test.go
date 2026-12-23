package media

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"

	"github.com/benascode/fotosort/go/internal/mediatest"
)

func TestJPEGMeta(t *testing.T) {
	want := time.Date(2014, 1, 23, 14, 35, 12, 0, time.UTC)
	for _, exif := range [][]byte{
		mediatest.EXIF(binary.LittleEndian, "2014:01:23 14:35:12"),
		mediatest.EXIF(binary.BigEndian, "2014:01:23 14:35:12"),
	} {
		b := mediatest.JPEG(exif)
		m, err := parseMeta(bytes.NewReader(b), int64(len(b)))
		if err != nil || !m.Taken.Equal(want) {
			t.Errorf("Taken = %v, %v", m.Taken, err)
		}
		if !m.HasGPS || m.Lat != -33.5 || m.Lon != 18.25 {
			t.Errorf("GPS = %v %v %v", m.HasGPS, m.Lat, m.Lon)
		}
	}
}

func TestVideoDates(t *testing.T) {
	want := time.Date(2014, 7, 12, 23, 15, 42, 0, time.UTC)
	sei := []byte("MDPM\x02\x18\x42\x20\x14\x07\x19\x12\x23\x15\x42")
	packet := append([]byte{0x47, 0x10, 0x11, 0x10}, sei...)
	packet = append(packet, make([]byte, 188-len(packet))...)
	ns := want.Sub(time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)).Nanoseconds()
	mkv := []byte("\x1a\x45\xdf\xa3\x80\x18\x53\x80\x67\x90\x15\x49\xa9\x66\x8b\x44\x61\x88")
	mkv = binary.BigEndian.AppendUint64(mkv, uint64(ns))
	for name, b := range map[string][]byte{
		"mts":  bytes.Repeat(packet, 2),
		"m2ts": bytes.Repeat(append([]byte{1, 2, 3, 4}, packet...), 2),
		"mkv":  mkv,
	} {
		m, err := parseMeta(bytes.NewReader(b), int64(len(b)))
		if err != nil || !m.Taken.Equal(want) || m.UTC != (name == "mkv") {
			t.Errorf("%s: %v, UTC %v, %v", name, m.Taken, m.UTC, err)
		}
	}
}

func TestScannerNames(t *testing.T) {
	for name, want := range map[string]bool{"EPSON Perfection V600": true, "Canon CanoScan 9000F": true, "VueScan 9": true, "Canon EOS 5D": false, "Apple iPhone 15": false} {
		if scannerName.MatchString(name) != want {
			t.Errorf("%s: want %v", name, want)
		}
	}
}

func TestUnsetClock(t *testing.T) {
	for _, s := range []string{"0000:00:00 00:00:00", "1970:01:01 00:00:00", "    :  :     :  :  ", "2999:01:01 00:00:00", "1980:01:01 00:00:07"} {
		if got := parseExifTime(s); !got.IsZero() {
			t.Errorf("parseExifTime(%q) = %v", s, got)
		}
	}
}

func TestDateFromName(t *testing.T) {
	for name, want := range map[string]string{
		"IMG-20140123-WA0001.jpg":                       "2014-01-23 00:00:00 false",
		"IMG_20140123_143512.jpg":                       "2014-01-23 14:35:12 true",
		"PXL_20210704_091500123.jpg":                    "2021-07-04 00:00:00 false",
		"Screenshot 2014-01-23 at 14.35.12.png":         "2014-01-23 14:35:12 true",
		"Bildschirmfoto 2014-01-23 um 14.35.12.png":     "2014-01-23 14:35:12 true",
		"WhatsApp Image 2019-08-01 at 10.11.12.jpeg":    "2019-08-01 10:11:12 true",
		"2014-01-23.jpg":                                "2014-01-23 00:00:00 false",
		"Screenshot 2024-01-23 at 2.35.12 PM.png":       "2024-01-23 14:35:12 true",
		"Screenshot 2024-01-23 at 10.35.12\u202fPM.png": "2024-01-23 22:35:12 true",
		"20149923.jpg":                                  "",
		"IMG_1234.jpg":                                  "",
		"1201401231.jpg":                                "",
		"IMG_20140123_996512.jpg":                       "2014-01-23 00:00:00 false",
	} {
		got := ""
		if d, hasTime := DateFromName(name); !d.IsZero() {
			got = d.Format(time.DateTime)
			if hasTime {
				got += " true"
			} else {
				got += " false"
			}
		}
		if got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
}

func FuzzParseMeta(f *testing.F) {
	f.Add(mediatest.JPEG(mediatest.EXIF(binary.LittleEndian, "2014:01:23 14:35:12")))
	f.Add(mediatest.EXIF(binary.BigEndian, "2014:01:23 14:35:12"))
	f.Add([]byte("\x00\x00\x00\x10ftypheic\x00\x00\x00\x00\x00\x00\x00\x30meta\x00\x00\x00\x00\x00\x00\x00\x1ciinf\x00\x00\x00\x00\x00\x01"))
	f.Add([]byte("\x00\x00\x00\x08wide\x00\x00\x00\x40moov\x00\x00\x00\x38meta\x00\x00\x00\x10hdlr\x00\x00\x00\x00\x00\x00\x00\x00"))
	f.Fuzz(func(t *testing.T, b []byte) {
		m, _ := parseMeta(bytes.NewReader(b), int64(len(b)))
		if !m.Taken.IsZero() && !plausible(m.Taken) {
			t.Errorf("implausible time %v", m.Taken)
		}
	})
}
