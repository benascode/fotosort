"use strict";

// The English text is the key. Texts from the server are listed as well.
const german = {
  "Language": "Sprache",
  "Other folder": "Anderer Ordner",
  "Quit": "Beenden",
  "Events": "Events",
  "Only open events": "Nur offene Events",
  "Review and copy": "Prüfen und kopieren",
  "Choose your photo folder": "Wähle deinen Fotoordner",
  "fotosort copies the photos and videos in it, including all subfolders, into one folder per event. The originals are not changed.": "fotosort kopiert die Fotos und Videos daraus, auch aus allen Unterordnern, in einen Ordner pro Event. Die Originale bleiben unverändert.",
  "Photo folder": "Fotoordner",
  "Go": "Öffnen",
  "Copy to": "Kopieren nach",
  "Read this folder": "Diesen Ordner einlesen",
  "Reading your photos": "Deine Fotos werden eingelesen",
  "fotosort has quit": "fotosort wurde beendet",
  "Your input is saved. You can close this page.": "Deine Eingaben sind gespeichert. Du kannst diese Seite schliessen.",
  "What was the event?": "Was war das für ein Event?",
  "Event name": "Name des Events",
  "Save and next": "Speichern und weiter",
  "Skip": "Überspringen",
  "Put the photos into _Misc": "Die Fotos in _Misc ablegen",
  "One event per day": "Ein Event pro Tag",
  "Reopen": "Wieder öffnen",
  "Without date": "Ohne Datum",
  "The capture date of these files is unknown. Scans only tell when they were scanned. Select photos and enter a date, or use the date shown below them if it looks right. Everything left here is copied to “_No date”.": "Das Aufnahmedatum dieser Dateien ist unbekannt. Scans verraten nur, wann sie gescannt wurden. Wähle Fotos aus und gib ein Datum ein, oder übernimm das angezeigte Datum, wenn es stimmt. Was hier bleibt, wird nach «_No date» kopiert.",
  "Skip open events with at most this many photos:": "Offene Events überspringen mit höchstens so vielen Fotos:",
  "Skip them": "Überspringen",
  "Copy now": "Jetzt kopieren",
  "Selection": "Auswahl",
  "New date": "Neues Datum",
  "Set date": "Datum setzen",
  "Use date shown": "Angezeigtes Datum übernehmen",
  "Hours": "Stunden",
  "For a wrong camera clock or time zone": "Bei falscher Kamerauhr oder Zeitzone",
  "Shift time": "Zeit verschieben",
  "Clear selection": "Auswahl aufheben",
  "Previous": "Zurück",
  "Next": "Weiter",
  "Close": "Schliessen",

  "Help": "Hilfe",
  "In short": "Kurz erklärt",
  "Choose the folder with your photos. fotosort reads them and groups them by date.": "Wähle den Ordner mit deinen Fotos. fotosort liest sie ein und gruppiert sie nach Datum.",
  "Type a name for each event and press Enter to get to the next one. Events with the same name share one folder.": "Gib jedem Event einen Namen und drücke Enter, um zum nächsten zu gelangen. Events mit gleichem Namen kommen in denselben Ordner.",
  "Open “Review and copy” and choose “Copy now”. Events without a name are left out until you name or skip them.": "Öffne «Prüfen und kopieren» und wähle «Jetzt kopieren». Events ohne Namen bleiben weg, bis du sie benennst oder überspringst.",
  "You can stop at any time and continue later. The originals are never changed.": "Du kannst jederzeit aufhören und später weitermachen. Die Originale werden nie verändert.",
  "Change events": "Events anpassen",
  "“Split here” below a photo starts a new event with it. “Merge with previous” and “Merge with next” join two events.": "«Hier teilen» unter einem Foto beginnt damit ein neues Event. «Mit vorherigem verbinden» und «Mit nächstem verbinden» fügen zwei Events zusammen.",
  "Tick photos to correct their date or time. Shift-click selects a range.": "Hake Fotos an, um Datum oder Zeit zu korrigieren. Ein Klick mit der Umschalttaste wählt einen Bereich aus.",
  "“Without date” lists files whose capture date is unknown.": "«Ohne Datum» zeigt Dateien, deren Aufnahmedatum unbekannt ist.",
  "Where the files go": "Wohin die Dateien kommen",
  "Named events: a folder with the name. The date and time are in the file names.": "Benannte Events: ein Ordner mit dem Namen. Datum und Zeit stehen in den Dateinamen.",
  "Skipped events: _Misc, by year. Files without a date: _No date.": "Übersprungene Events: _Misc, nach Jahr. Dateien ohne Datum: _No date.",
  "Identical duplicates are not copied, but listed under “Review and copy”.": "Identische Duplikate werden nicht kopiert, aber unter «Prüfen und kopieren» aufgelistet.",
  "Quit and continue": "Beenden und weitermachen",
  "Choose “Quit”. If you started fotosort like an application, you can also just close the page: it ends by itself after a minute.": "Wähle «Beenden». Hast du fotosort wie ein Programm gestartet, kannst du auch einfach die Seite schliessen: Es beendet sich nach einer Minute selbst.",
  "All commands for the terminal are shown by:": "Alle Befehle für das Terminal zeigt:",

  "{n} of {events} done": "{n} von {events} erledigt",
  "Without date ({n})": "Ohne Datum ({n})",
  "No name yet": "Noch kein Name",
  "Skipped": "Übersprungen",
  "Select {name}": "{name} auswählen",
  "Split here": "Hier teilen",
  "Start a new event with this photo": "Mit diesem Foto ein neues Event beginnen",
  "Video": "Video",
  "{n} selected": "{n} ausgewählt",
  "{items} · event {i} of {n}": "{items} · Event {i} von {n}",
  "Show place on OpenStreetMap": "Ort auf OpenStreetMap zeigen",
  "Sends this position to openstreetmap.org": "Sendet diese Position an openstreetmap.org",
  "Merge with previous": "Mit vorherigem verbinden",
  "Merge with next": "Mit nächstem verbinden",
  "New event from this day": "Ab diesem Tag neues Event",
  "time unknown": "Zeit unbekannt",
  "Scanned {date}": "Gescannt {date}",
  "File date {date}": "Dateidatum {date}",
  "Folders": "Ordner",
  "Identical duplicates, not copied": "Identische Duplikate, nicht kopiert",
  "Other files, not copied": "Andere Dateien, nicht kopiert",
  "Problems": "Probleme",
  "Destination: {path}": "Ziel: {path}",
  "To copy": "Zu kopieren",
  "To move because of changed names": "Zu verschieben wegen geänderter Namen",
  "Folders to rename": "Umzubenennende Ordner",
  "Already in place": "Bereits am Ziel",
  "Open events, left out for now": "Offene Events, vorerst ausgelassen",
  "{n} of {files}, {bytes} of {size}": "{n} von {files}, {bytes} von {size}",
  "{n} done, {failed} failed:": "{n} erledigt, {failed} fehlgeschlagen:",
  "Done. {files} copied and verified or moved.": "Fertig. {files} kopiert und geprüft oder verschoben.",
  "This browser cannot show the file. Open original": "Dieser Browser kann die Datei nicht anzeigen. Original öffnen",
  "no date": "kein Datum",
  "Up": "Nach oben",
  "{path}: {media} and {folders} directly in this folder": "{path}: {media} und {folders} direkt in diesem Ordner",
  "Continue with {path}": "Weiter mit {path}",
  "Copies to {path}": "Kopiert nach {path}",
  "Looking for files": "Dateien werden gesucht",
  "Please wait for the last change.": "Bitte warte auf die letzte Änderung.",
  "fotosort is not running any more. Start it again and use the new address.": "fotosort läuft nicht mehr. Starte es neu und verwende die neue Adresse.",

  "please wait until fotosort has finished its work": "Bitte warte, bis fotosort fertig ist.",
  "No folder is open.": "Es ist kein Ordner geöffnet.",
  "Another folder was opened. Please reload this page.": "Ein anderer Ordner wurde geöffnet. Bitte lade diese Seite neu.",
  "please choose a folder": "Bitte wähle einen Ordner.",
  "Please wait until copying has finished.": "Bitte warte, bis das Kopieren fertig ist.",
  "Please open the address that fotosort shows in the terminal.": "Bitte öffne die Adresse, die fotosort im Terminal anzeigt.",
  "Copying is in progress.": "Das Kopieren läuft.",
  "the original has changed, please restart fotosort": "Das Original wurde geändert, bitte starte fotosort neu",
  "checksum mismatch after copying": "Die Prüfsumme stimmt nach dem Kopieren nicht",
  "unsupported or damaged metadata": "Metadaten beschädigt oder nicht unterstützt",
  "fotosort is already running for this destination": "fotosort läuft bereits für dieses Ziel.",
  "please choose a folder instead of a whole drive": "Bitte wähle einen Ordner statt eines ganzen Laufwerks.",
  "the photo folder and the destination must not contain each other": "Fotoordner und Ziel dürfen nicht ineinander liegen.",
  "please enter a name": "Bitte gib einen Namen ein.",
  "cannot merge an event with itself": "Ein Event kann nicht mit sich selbst verbunden werden.",
  "cannot split here": "Hier kann nicht geteilt werden.",
  "please choose en or de": "Bitte wähle en oder de.",
  "invalid date": "Ungültiges Datum",
  "please select only files with a known time": "Bitte wähle nur Dateien mit bekannter Zeit.",
};

const germanCounts = {
  event: ["Event", "Events"],
  item: ["Element", "Elemente"],
  file: ["Datei", "Dateien"],
  subfolder: ["Unterordner", "Unterordner"],
  "photo or video file": ["Foto- oder Videodatei", "Foto- oder Videodateien"],
};

// Messages of the server that contain names.
const germanPatterns = [
  [/^saving failed, nothing was changed: (.*)$/s, "Speichern fehlgeschlagen, nichts wurde geändert: $1"],
  [/^damaged state file: (.*)$/s, "Beschädigte Statusdatei: $1"],
  [/^(.*) already belongs to the source (.*); choose another destination$/s, "$1 gehört bereits zur Quelle $2. Wähle ein anderes Ziel."],
  [/^(.*) is not a folder$/s, "$1 ist kein Ordner"],
  [/^(.*) leads into the photo folder$/s, "$1 führt in den Fotoordner"],
  [/^(.*) exists already$/s, "$1 existiert bereits"],
];

let language = "en";

function t(text, values = {}) {
  const s = language === "de" ? german[text] ?? text : text;
  return s.replace(/\{(\w+)\}/g, (all, name) => values[name] ?? all);
}

// Formatters are slow to create, so they are kept.
const locales = { de: "de-CH", en: "en-GB" };
const numberFormats = Object.fromEntries(["de", "en"].map((l) => [l, [0, 1].map((digits) => new Intl.NumberFormat(locales[l], { maximumFractionDigits: digits }))]));
const number = (n, digits = 0) => numberFormats[language][digits].format(n);

function count(n, word) {
  const [one, many] = language === "de" ? germanCounts[word] : [word, word + "s"];
  return `${number(n)} ${n === 1 ? one : many}`;
}

// message translates a text of the server, also after the name of a file.
function message(text) {
  if (language !== "de") return text;
  if (german[text]) return german[text];
  const known = Object.keys(german).find((k) => text.endsWith(": " + k));
  if (known) return text.slice(0, -known.length) + german[known];
  for (const [pattern, to] of germanPatterns) if (pattern.test(text)) return text.replace(pattern, to);
  return text;
}

const originals = new Map();
function translatePage() {
  document.documentElement.lang = language;
  for (const e of document.querySelectorAll("[data-t]")) {
    if (!originals.has(e)) originals.set(e, e.dataset.t.split(" ").map((a) => [a, a === "text" ? e.textContent : e.getAttribute(a)]));
    for (const [a, text] of originals.get(e)) {
      if (a === "text") e.textContent = t(text);
      else e.setAttribute(a, t(text));
    }
  }
  for (const b of document.querySelectorAll("#languages button")) b.setAttribute("aria-pressed", b.lang === language);
}

function setLanguage(l) {
  language = l;
  translatePage();
}
