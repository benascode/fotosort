package cli

import (
	"fmt"
	"io"

	"github.com/benascode/fotosort/go/internal/web"
)

const usage = `fotosort sorts photos and videos into one folder per event.

Usage:
  fotosort [command]
  fotosort [flags] [photo folder] [destination folder]

Commands:
  start            open the page in the browser (default)
  stop             end a fotosort that is running
  install          add fotosort to the applications of this computer
  uninstall        remove it from the applications
  language [en|de] show or change the language of the page and of this help
  version          print the version
  help             print this help

Flags of start:
  -port n          port of the local page (default: any free port)
  -no-browser      do not open the browser
  -background      give the terminal back; ends when the page is closed

Without folders, you choose them in the browser. The destination defaults to
"<photo folder>-sorted". The originals are never changed.

Examples:
  fotosort
  fotosort ~/Pictures/Photos
  fotosort start -background .
`

const usageGerman = `fotosort sortiert Fotos und Videos in einen Ordner pro Event.

Aufruf:
  fotosort [Befehl]
  fotosort [Optionen] [Fotoordner] [Zielordner]

Befehle:
  start            öffnet die Seite im Browser (Standard)
  stop             beendet ein laufendes fotosort
  install          fügt fotosort zu den Programmen dieses Computers hinzu
  uninstall        entfernt es aus den Programmen
  language [en|de] zeigt oder ändert die Sprache der Seite und dieser Hilfe
  version          zeigt die Version
  help             zeigt diese Hilfe

Optionen von start:
  -port n          Port der lokalen Seite (Standard: ein freier Port)
  -no-browser      öffnet den Browser nicht
  -background      gibt das Terminal frei; endet, wenn die Seite geschlossen wird

Ohne Ordner wählst du sie im Browser. Das Ziel ist sonst
"<Fotoordner>-sorted". Die Originale werden nie verändert.

Beispiele:
  fotosort
  fotosort ~/Pictures/Photos
  fotosort start -background .
`

// german contains the other texts; error messages stay English.
var german = map[string]string{
	usage:                        usageGerman,
	"fotosort is not running.\n": "fotosort läuft nicht.\n",
	"fotosort has ended. Your input is saved.\n":                                                         "fotosort ist beendet. Deine Eingaben sind gespeichert.\n",
	"Created %s\nYou can now start fotosort like any other application.\n":                               "%s wurde angelegt.\nDu kannst fotosort jetzt wie jedes andere Programm starten.\n",
	"fotosort is no longer one of the applications. Your photos and your input stay.\n":                  "fotosort ist aus den Programmen entfernt. Deine Fotos und Eingaben bleiben.\n",
	"fotosort is not one of the applications.\n":                                                         "fotosort ist nicht bei den Programmen.\n",
	"fotosort is already running and opens in the browser.\n":                                            "fotosort läuft bereits und öffnet sich im Browser.\n",
	"fotosort runs in the background: %s\nIt ends when you close the page, or with \"fotosort stop\".\n": "fotosort läuft im Hintergrund: %s\nEs endet, wenn du die Seite schliesst, oder mit \"fotosort stop\".\n",
	"The language is %s.\n": "Die Sprache ist %s.\n",
	"\nOpen %s\nPress Ctrl+C to quit. Your input is saved, you can continue at any time.\n": "\nÖffne %s\nCtrl+C beendet fotosort. Deine Eingaben sind gespeichert, du kannst jederzeit weitermachen.\n",
}

// say prints a text in the language of the user.
func say(out io.Writer, text string, values ...any) {
	if web.Language() == "de" {
		text = german[text]
	}
	if len(values) == 0 {
		fmt.Fprint(out, text)
		return
	}
	fmt.Fprintf(out, text, values...)
}
