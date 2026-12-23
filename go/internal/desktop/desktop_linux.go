package desktop

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

const entry = `[Desktop Entry]
Type=Application
Name=fotosort
Comment=Sort photos and videos into event folders
Comment[de]=Fotos und Videos in Event-Ordner sortieren
Exec=%s start -background
Icon=fotosort
Terminal=false
Categories=Graphics;Photography;
`

// Clicked tells whether the program was started as an application. The menu
// entry says so with a flag instead.
func Clicked() bool { return false }

func places() (menu, image string, err error) {
	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", "", err
		}
		data = filepath.Join(home, ".local", "share")
	}
	size := fmt.Sprintf("%dx%d", iconSize, iconSize)
	return filepath.Join(data, "applications", "fotosort.desktop"),
		filepath.Join(data, "icons", "hicolor", size, "apps", "fotosort.png"), nil
}

// quote follows the rules for the Exec key.
func quote(p string) string {
	p = strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", `$`, `\\$`, `%`, `%%`).Replace(p)
	return `"` + p + `"`
}

// Install creates the menu entry and returns its place.
func Install(string) (string, error) {
	self, err := executable()
	if err != nil {
		return "", err
	}
	if strings.ContainsFunc(self, unicode.IsControl) { // could add lines to the entry
		return "", fmt.Errorf("unusual characters in the path %q", self)
	}
	menu, image, err := places()
	if err != nil {
		return "", err
	}
	return menu, errors.Join(write(image, icon), write(menu, fmt.Appendf(nil, entry, quote(self))))
}

// Uninstall removes the menu entry and tells whether there was one.
func Uninstall() (bool, error) {
	menu, image, err := places()
	if err != nil {
		return false, err
	}
	return remove(menu, image)
}
