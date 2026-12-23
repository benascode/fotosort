<p align="center">
  <img src=".github/assets/banner.svg" alt="fotosort - reads the capture dates of photos and videos, asks for the events in the browser and copies everything into one folder per event" width="100%">
</p>

<p align="center">
  <a href="https://github.com/benascode/fotosort/actions/workflows/ci.yml"><img src="https://github.com/benascode/fotosort/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="License: MIT"></a>
  <a href="https://github.com/benascode/fotosort/releases/latest"><img src="https://img.shields.io/github/v/release/benascode/fotosort?sort=semver" alt="Latest release"></a>
  <a href="https://go.dev/"><img src="https://img.shields.io/badge/go-1.27-00ADD8?logo=go&logoColor=white" alt="Go 1.27"></a>
  <a href="https://github.com/benascode/fotosort/releases/latest"><img src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-475569" alt="macOS, Windows, Linux"></a>
</p>

# fotosort

Sorts a folder full of photos and videos into one folder per event. fotosort
reads the capture dates, proposes events from the oldest to the newest and
asks for their names in the browser. Then it copies everything into a tidy
structure. It is a single program for macOS, Windows and Linux.

```text
Photos-sorted/
  Anna's Birthday/
    2014-01-23_14-35-12.jpg
    2014-01-23_14-35-40.mov
  Italy/          all events with this name, also from other years
  _Misc/2014/     skipped events
  _No date/       files without a usable date
```

## Contents

- [Features](#features)
- [How it works](#how-it-works)
- [Requirements](#requirements)
- [Installation](#installation)
- [Quick start](#quick-start)
- [Configuration](#configuration)
- [Usage](#usage)
- [Operations](#operations)
- [Security](#security)
- [Design notes](#design-notes)
- [Limitations](#limitations)
- [Development](#development)
- [License](#license)

## Features

- Copies only. The originals are never changed, and the checksum of every copy
  is compared.
- Reads JPEG, HEIC, AVIF, PNG, TIFF, WebP and the common RAW formats, and MOV,
  MP4, AVI, MKV and AVCHD videos.
- Joins the days of a trip into one event. Events can be merged, or split at
  any photo.
- Keeps Live Photos, RAW and JPEG pairs and sidecars (`.xmp`, `.aae`, `.thm`)
  together.
- Skips identical duplicates and lists them.
- Corrects dates, wrong camera clocks and time zones for any selection.
- Page and command line in English and German, both with a help. The page follows
  the light or dark mode of the system.
- Works offline. Only the installation needs the internet.
- Can be interrupted and continued at any time, also with new photos.
- Reads Apple Photos libraries without changing them.

## How it works

1. **Read.** The date comes from the metadata, otherwise from file names such
   as `IMG-20140123-WA0001.jpg`. The date of the file itself is only a
   suggestion, because copying and downloading change it.
2. **Group.** Every day is an event. Consecutive days are joined if all of them
   were spent more than 50 km from home, which is where photos were taken on
   most days of that year. Without positions, consecutive days with at least 10
   photos each are joined.
3. **Name.** The page shows the photos of each event and asks for its name.
   Events with the same name share one folder. Add the year to the name to keep
   them apart.
4. **Copy.** Files get their date and time as name. Nothing is ever
   overwritten: a second photo of the same second ends in `_2`.

## Requirements

- macOS, Windows or Linux, on Intel/AMD or ARM, and a current browser.
- As much free space as the photos take up. On a Mac, copies on the same APFS
  volume share their data with the originals and need almost none.
- Optional: [ffmpeg](https://ffmpeg.org) in the `PATH` on Windows and Linux,
  for previews of videos that the browser cannot play.

## Installation

fotosort is one file. These commands put the latest version into a folder that
is already in the `PATH`, so `fotosort` works in every terminal and folder.
`fotosort install` adds it to your applications, so it also starts with a click.
Run the commands again to update.

### macOS

```sh
new=$(mktemp -d) &&
  curl -fsSL https://github.com/benascode/fotosort/releases/latest/download/fotosort_darwin_arm64.tar.gz | tar -xz -C "$new" &&
  sudo mkdir -p /usr/local/bin &&
  sudo install -m 0755 "$new/fotosort" /usr/local/bin/fotosort &&
  fotosort install
```

This is for Macs with an Apple chip (M1 or newer). On an Intel Mac, use
`fotosort_darwin_amd64.tar.gz`.

### Windows

In PowerShell, without administrator rights:

```powershell
& {
  $ErrorActionPreference = 'Stop'
  $new = "$env:TEMP\fotosort"
  Invoke-WebRequest https://github.com/benascode/fotosort/releases/latest/download/fotosort_windows_amd64.zip -OutFile "$new.zip"
  Expand-Archive "$new.zip" $new -Force
  Copy-Item "$new\fotosort.exe" "$env:LOCALAPPDATA\Microsoft\WindowsApps"
  fotosort install
}
```

For an update, run `fotosort stop` first, because Windows cannot replace a
running program.

On Windows on ARM, use `fotosort_windows_arm64.zip`.

### Linux

```sh
new=$(mktemp -d) &&
  curl -fsSL https://github.com/benascode/fotosort/releases/latest/download/fotosort_linux_amd64.tar.gz | tar -xz -C "$new" &&
  sudo mkdir -p /usr/local/bin &&
  sudo install -m 0755 "$new/fotosort" /usr/local/bin/fotosort &&
  fotosort install
```

On ARM, use `fotosort_linux_arm64.tar.gz`.

### Without a terminal

Download the archive for your system from the
[latest release](https://github.com/benascode/fotosort/releases/latest),
unpack it and start `fotosort` with a double click. The programs are not signed
by Apple or Microsoft, so the system warns about files that were downloaded with
a browser:

- macOS: `xattr -d com.apple.quarantine fotosort` allows the start.
- Windows: choose *More info* and *Run anyway*.

### Uninstall

Run `fotosort stop` and `fotosort uninstall`, which removes it from the
applications, and then:

- macOS and Linux: `sudo rm /usr/local/bin/fotosort`
- Windows: `Remove-Item "$env:LOCALAPPDATA\Microsoft\WindowsApps\fotosort.exe"`

Your photos, the sorted copies and your input stay.

## Quick start

Start **fotosort** from the applications (macOS), the start menu (Windows) or the
application menu (Linux). The browser opens, and you choose the photo folder
there. To end it, close the page: fotosort finishes a running copy and ends by
itself after a minute. *Quit* ends it after the current file; start the copy
again later to continue it.

In a terminal, it runs until you choose *Quit* or press `Ctrl+C`:

```sh
fotosort
```

## Configuration

```text
fotosort [command]
fotosort [flags] [photo folder] [destination folder]
```

| Command | Meaning |
| --- | --- |
| `start` | Open the page in the browser, default |
| `stop` | End every fotosort that is running, like *Quit* |
| `install` | Add fotosort to the applications |
| `uninstall` | Remove it from the applications |
| `language [en\|de]` | Show or change the language of page and help |
| `version` | Print the version |
| `help` | Print all commands and flags |

| Flag of `start` | Meaning |
| --- | --- |
| `-port` | Port of the local page, default: any free port |
| `-no-browser` | Do not open the browser |
| `-background` | Give the terminal back; ends when the page is closed |

For example, `fotosort ~/Pictures/Photos` opens a folder directly, and
`fotosort .` the current one. Write `./stop` for a folder that is called like a
command. The destination defaults to
`<photo folder>-sorted`, next to the photo folder.

## Usage

fotosort starts in English. *EN* and *DE* at the top of the page, or
`fotosort language de` in the terminal, change the language of both. *Help* at the
top explains the page.

1. Type a name for each event and press Enter to get to the next one. *Skip*
   puts the photos into `_Misc`.
2. *Without date* lists files whose capture date is unknown. Select them and
   enter a date. Shift-click selects a range.
3. Selected photos of an event can get another date, or another time with
   *Shift time* if the camera clock was wrong.
4. *Review and copy* shows what will happen and starts the copy. Events that
   are still open are left out.

## Operations

- Continue: start fotosort again and choose the same folders. Your input is in
  the folder `.fotosort` of the destination.
- Add photos: put them into the photo folder and start again. Only new files
  are copied. Photos join the event that covers their day.
- Rename an event: in fotosort, or by renaming its folder. fotosort takes over
  the new name for all events in it.
- Copies of version 1.1 and older, which had a folder for every date, move to the
  new folders with the next copy.
- Move copies elsewhere in the destination: they stay there and are not copied
  again. Copies that were deleted are copied again.
- A new name, date or grouping that cannot be saved, for example because the disk
  is full, is taken back completely.
- Edited originals are copied again, the earlier copy stays.

## Security

- The page is only reachable from your own computer and needs the key in the
  address that fotosort prints.
- On macOS and Linux, photos that only you can read stay private when copied.
- Nothing is sent to the internet. Only the map link leads outside, and only if
  you click it: it passes the position to openstreetmap.org.
- `SHA256SUMS` in each release contains the checksums of the archives.

## Design notes

- **Time zones.** Many videos only store UTC. fotosort uses the offset of the
  photo or video closest in time that knows its own, within 36 hours, otherwise
  the time zone of the computer.
- **Scans.** A scanner stores when it scanned, not when the photo was taken.
  Scans are therefore listed under *Without date*, unless somebody has added
  the real date.
- **Duplicates.** Only files with identical content count.
- **Previews.** macOS creates them with its own tools. Elsewhere fotosort
  decodes the images itself and uses the previews embedded in RAW files.

## Limitations

- The real date of scans and of videos without any date has to be entered by
  hand. Old MPEG videos usually have none.
- Some cameras store local time in videos but declare it as UTC. *Shift time*
  corrects them.
- From an Apple Photos library, the originals are copied without the edits made
  in Photos. Originals that are only in iCloud are missing. macOS may require
  access for Terminal under *Privacy & Security*.

## Development

Requires Go 1.27.5 or newer ([`go/go.mod`](go/go.mod)).

```sh
cd go
go build ./cmd/fotosort
go test ./...
```

| Path | Content |
| --- | --- |
| `go/cmd/fotosort/` | entry point |
| `go/internal/cli/` | commands and flags |
| `go/internal/desktop/` | entry in the applications of the system |
| `go/internal/web/` | local server, page and its translations (`static/i18n.js`) |
| `go/internal/library/` | reading folders, events, copying |
| `go/internal/media/` | dates and positions from metadata and file names |
| `go/internal/preview/` | preview images |
| `go/internal/mediatest/` | sample files for the tests |

CI runs the linter, and the tests on all three systems. A pushed tag such as
`v1.2.3` builds all archives and creates the release.

## License

[MIT](LICENSE)
