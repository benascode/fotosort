package media

import (
	"path"
	"strings"
)

// File name extensions by kind, in lower case and without the dot.
var (
	Photo   = Set("jpg jpeg jpe heic heif hif png tif tiff gif bmp webp avif psd " + rawExt)
	Video   = Set("mov mp4 m4v avi mts m2ts 3gp 3g2 mpg mpeg mkv wmv webm dv")
	Raw     = Set(rawExt)
	Sidecar = Set("aae xmp thm")
)

const rawExt = "dng cr2 cr3 crw nef nrw arw srf sr2 raf orf rw2 pef srw raw"

// Set splits a list of words.
func Set(s string) map[string]bool {
	m := map[string]bool{}
	for f := range strings.FieldsSeq(s) {
		m[f] = true
	}
	return m
}

// Ext returns the extension of a path in lower case and without the dot.
func Ext(rel string) string { return strings.ToLower(strings.TrimPrefix(path.Ext(rel), ".")) }

// IsLibrary tells whether a folder is a library of Apple Photos.
func IsLibrary(dir string) bool {
	e := Ext(dir)
	return e == "photoslibrary" || e == "photolibrary" || e == "aplibrary"
}
