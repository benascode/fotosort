package desktop

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// shared is the folder for all users.
var shared = "/Applications"

const (
	bundle          = "fotosort.app"
	identifierEntry = "<key>CFBundleIdentifier</key><string>io.github.benascode.fotosort</string>"
)

// LSUIElement: the program has no window of its own, so it needs no icon in
// the Dock while it runs.
const infoPlist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	` + identifierEntry + `
	<key>CFBundleName</key><string>fotosort</string>
	<key>CFBundleExecutable</key><string>fotosort</string>
	<key>CFBundleIconFile</key><string>fotosort.icns</string>
	<key>CFBundlePackageType</key><string>APPL</string>
	<key>CFBundleShortVersionString</key><string>%s</string>
	<key>LSUIElement</key><true/>
	<key>NSHighResolutionCapable</key><true/>
</dict>
</plist>
`

// Clicked tells whether the program was started as an application.
func Clicked() bool {
	p, err := os.Executable()
	return err == nil && strings.Contains(p, ".app/Contents/MacOS/")
}

func folders() ([]string, error) {
	home, err := os.UserHomeDir()
	return []string{shared, filepath.Join(home, "Applications")}, err
}

// Install creates the application and returns its place.
func Install(version string) (string, error) {
	dirs, err := folders()
	if err != nil {
		return "", err
	}
	for _, dir := range dirs { // not every user may write to the first one
		var p string
		if p, err = installIn(dir, version); err == nil || !errors.Is(err, os.ErrPermission) {
			return p, err
		}
	}
	return "", err
}

func installIn(dir, version string) (string, error) {
	self, err := executable()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(dir, ".fotosort-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	app := filepath.Join(tmp, bundle)
	err = errors.Join(
		copyProgram(self, filepath.Join(app, "Contents", "MacOS", "fotosort")),
		write(filepath.Join(app, "Contents", "Resources", "fotosort.icns"), icns()),
		write(filepath.Join(app, "Contents", "Info.plist"), fmt.Appendf(nil, infoPlist, strings.TrimPrefix(version, "v"))))
	if err != nil {
		return "", err
	}
	// A local signature lets macOS remember the access to folders. The
	// application works without it, too.
	_ = exec.Command("/usr/bin/codesign", "--force", "--sign", "-", app).Run()
	dst := filepath.Join(dir, bundle)
	there, err := installed(dst)
	if err != nil {
		return "", err
	}
	old := filepath.Join(tmp, "old.app")
	if there {
		if err := os.Rename(dst, old); err != nil {
			return "", err
		}
	}
	if err := os.Rename(app, dst); err != nil {
		if there {
			err = errors.Join(err, os.Rename(old, dst))
		}
		return "", err
	}
	return dst, nil
}

// Uninstall removes the application and tells whether there was one.
func Uninstall() (removed bool, err error) {
	dirs, err := folders()
	if err != nil {
		return false, err
	}
	for _, dir := range dirs {
		ok, e := uninstallFrom(dir)
		removed, err = removed || ok, errors.Join(err, e)
	}
	return removed, err
}

func uninstallFrom(dir string) (bool, error) {
	app := filepath.Join(dir, bundle)
	there, err := installed(app)
	if !there || err != nil {
		return false, err
	}
	return true, os.RemoveAll(app)
}

// installed tells whether fotosort is there. Another application in its place
// is an error.
func installed(app string) (bool, error) {
	if _, err := os.Lstat(app); errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	b, err := os.ReadFile(filepath.Join(app, "Contents", "Info.plist"))
	if err != nil || !bytes.Contains(b, []byte(identifierEntry)) {
		return false, fmt.Errorf("%s is another application", app)
	}
	return true, nil
}

func copyProgram(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}
