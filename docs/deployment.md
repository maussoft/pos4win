# Deployment

## Install

`pos4win-<version>-amd64.msi` installs `pos4win.exe` into
`%LOCALAPPDATA%\Programs\pos4win` for the current user, adds it to the
Start menu and starts it at every sign-in. It needs no admin rights. A newer
MSI replaces the older version and keeps the settings and pairing.

Unattended, run as the user who will use the terminal:

```bat
msiexec /i pos4win-1.2.0-amd64.msi /qn
```

A silent install does not start pos4win; it starts at the next sign-in, or
run `"%LOCALAPPDATA%\Programs\pos4win\pos4win.exe"` once.

Without installing, run the portable `pos4win-<version>-amd64.exe` (or
`-arm64.exe` for Windows on ARM) from any folder. "Start when I sign in" in
its menu makes it start at sign-in.

The files are signed by Maussoft B.V., and every release has a `SHA256SUMS`
file to check them against.

## Start at sign-in

The installer starts pos4win at sign-in through the user's `Run` key.
"Start when I sign in" in the tray menu switches that off and on again, as
does `autostart` in the settings.

## Pairing ahead of time

To pair a terminal with your site before anyone uses it, put the site in
`paired-sites.json` in the data folder, with the time it was paired:

```json
{"https://pos.shop.example": "2026-01-01T00:00:00Z"}
```

## Settings

`%APPDATA%\pos4win\pos4win.json`, optional; each field has a default.
Restart pos4win after changing it.

```json
{
  "port": 19100,
  "maxPinnedOrigins": 1,
  "allowInsecureOrigins": false,
  "jobsPerMinute": 120,
  "maxMessageBytes": 67108864,
  "autostart": true
}
```

| Setting | |
|---------|---|
| `port` | the localhost port. Also set `data-port` on the loader |
| `maxPinnedOrigins` | how many sites are paired; 0 lets every secure site connect |
| `allowInsecureOrigins` | also accept plain `http://` sites from other hosts |
| `jobsPerMinute` | print jobs per site per minute |
| `maxMessageBytes` | the largest message, so the largest print job |
| `autostart` | start at sign-in |

## Command line

```text
pos4win [--autostart] [--port N] [--data-dir DIR] [--virtual-printer NAME]...
```

| Flag | |
|------|---|
| `--port N` | listen on this port instead of the one in the settings |
| `--data-dir DIR` | keep settings, pairing and logs in this folder |
| `--virtual-printer NAME` | add a printer that saves each page as a PNG file in `virtual-printers\NAME` in the data folder; repeat for more |
| `--autostart` | how Windows starts it at sign-in; it quits quietly when it is already running or when starting at sign-in is switched off |

A virtual printer is for trying an application without a printer:

```bat
pos4win --virtual-printer "Receipt Printer"
```

## One per user

pos4win runs once per signed-in user. On a computer where several users are
signed in at the same time, such as a terminal server, only the first one
gets the port; give the others their own `port` in their settings and the
matching `data-port` on the loader.

## Updates

"Check for updates..." in the tray menu checks GitHub for a newer release,
checks its hash and signature, and installs it. pos4win makes no other
network connections.

## Uninstall

In Windows Settings, Apps, uninstall "pos4win", or:

```bat
msiexec /x pos4win-1.2.0-amd64.msi /qn
```

The data folder `%APPDATA%\pos4win` is kept; delete it to remove the
settings, pairing and logs too.

## Files

| File | |
|------|---|
| `%APPDATA%\pos4win\pos4win.json` | settings |
| `%APPDATA%\pos4win\paired-sites.json` | paired sites |
| `%APPDATA%\pos4win\pos4win.log` | log |
| `%APPDATA%\pos4win\print-audit.log` | every print job: time, site, printer, size and result |
