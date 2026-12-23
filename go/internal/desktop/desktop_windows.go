package desktop

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// The values come from the environment, so nothing in them is executed.
// Style 7 starts minimized: the window closes again at once.
const createShortcut = `$ErrorActionPreference = 'Stop'
$s = (New-Object -ComObject WScript.Shell).CreateShortcut($env:FOTOSORT_LINK)
$s.TargetPath = $env:FOTOSORT_PROGRAM
$s.Arguments = 'start -background'
$s.IconLocation = $env:FOTOSORT_ICON
$s.WindowStyle = 7
$s.Description = 'Sort photos and videos into event folders'
$s.Save()`

// Clicked tells whether the program was started as an application. The
// shortcut says so with a flag instead.
func Clicked() bool { return false }

func places() (link, image string, err error) {
	roaming, err := os.UserConfigDir()
	if err != nil {
		return "", "", err
	}
	local, err := os.UserCacheDir()
	return filepath.Join(roaming, "Microsoft", "Windows", "Start Menu", "Programs", "fotosort.lnk"),
		filepath.Join(local, "fotosort", "fotosort.ico"), err
}

// Install creates the entry in the start menu and returns its place.
func Install(string) (string, error) {
	self, err := executable()
	if err != nil {
		return "", err
	}
	link, image, err := places()
	if err != nil {
		return "", err
	}
	if err := write(image, ico()); err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		return "", err
	}
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", createShortcut)
	cmd.Env = append(os.Environ(), "FOTOSORT_LINK="+link, "FOTOSORT_PROGRAM="+self, "FOTOSORT_ICON="+image)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("cannot create the shortcut: %w: %s", err, out)
	}
	return link, nil
}

// Uninstall removes the entry and tells whether there was one.
func Uninstall() (bool, error) {
	link, image, err := places()
	if err != nil {
		return false, err
	}
	return remove(link, image)
}
