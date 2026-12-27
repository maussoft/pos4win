#!/bin/bash
#
# go install github.com/tc-hib/go-winres@latest
# sudo apt install wine
#
# Cross compiles pos4win.exe for Windows and runs it with Wine:
#
#   ./run.sh
#   ./run.sh --demo     # a made up paired site, for screenshots
#
#   ./run.sh --virtual-printer "Receipt Printer"
#
# The icon appears in the system tray of the desktop, or in a small window
# of its own when the desktop has none. Wine keeps its own %APPDATA%: the
# settings, pairing and virtual printer jobs are stored in
# ~/.wine/drive_c/users/$USER/AppData/Roaming/pos4win. Wine shows the
# printers of this computer through CUPS; a virtual printer writes each job
# to a PNG file instead. Pages on this computer reach pos4win on
# ws://localhost:19100 as usual.
set -e
cd "$(dirname "$0")"

# Check the dependencies.
missing=
command -v go >/dev/null || missing="$missing go"
command -v wine >/dev/null || missing="$missing wine"
winres=$(command -v go-winres || echo ~/go/bin/go-winres)
[ -x "$winres" ] || missing="$missing go-winres"
if [ -n "$missing" ]; then
	echo "missing:$missing" >&2
	echo "install with: sudo apt install golang wine" >&2
	echo "              go install github.com/tc-hib/go-winres@latest" >&2
	exit 1
fi

# Build the exe with icons, manifest and version info.
"$winres" make --arch amd64 --out cmd/pos4win/rsrc
GOOS=windows GOARCH=amd64 go build -ldflags="-H windowsgui" -o pos4win.exe ./cmd/pos4win

# Run it.
exec wine pos4win.exe "$@"
