# pos4win

Lets web applications print and use serial ports on Windows point of sale
terminals. It lives in the notification area, and pages reach it with a
small JavaScript client over a WebSocket on localhost. Written in Go with
[Windigo](https://github.com/rodrigocfd/windigo).

It needs no certificates, no server and no setup: the first site that
connects is paired, and other sites are refused (see "Security").

![The menu of pos4win](screenshot.png)

## Features

- A printer icon in the notification area: grey while no site is paired,
  green when ready and amber for a moment while a job prints. The menu shows
  the paired site and the number of connections, and resets the pairing.
- Printing of images through the printer driver, one image per page, with
  size, margins, orientation and copies. Any printer with a Windows driver
  works, receipt and label printers included: draw the receipt on a canvas
  and print it.
- Raw printing on a separate method: bytes go to the printer unchanged, for
  printer commands (ESC/POS, ZPL) and opening the cash drawer.
- Printer details (driver, resolution, trays, paper sizes), status and job
  events, and cancelling jobs.
- Serial ports for scales, pole displays and scanners, with code pages.
- `pos4win.js`, the client, is served by the tray itself. Your application
  hosts a small loader, so updating the tray also updates the client.

## Using it

Host `web/pos4win-loader.js` with your application:

```html
<script src="/js/pos4win-loader.js"></script>
<script>
  pos4win.connect().then(async pos => {
    const canvas = document.querySelector('#receipt'); // 576 px wide
    await pos.print('Receipt', canvas, { width: 72, units: 'mm' });
  }).catch(e => alert(e.message)); // e.g. "pos4win is not running on this computer"
</script>
```

"Open example page" in the tray menu opens http://localhost:19100/example,
which tries every feature on a terminal. The documentation is in
[docs/](docs/README.md): getting started,
printing, printer status, serial ports, connecting from the browser,
deployment, the FAQ and the [API reference](docs/API.md). The status page is at
http://localhost:19100/.

## Install

Download `pos4win-<version>-amd64.msi` from the
[releases](https://github.com/maussoft/pos4win/releases) and run it. It
installs `pos4win.exe` in `%LOCALAPPDATA%\Programs\pos4win` and adds a
"pos4win" shortcut to the Start menu. It installs for the current user only,
so it does not need admin rights. Newer versions replace older ones. The
installer is signed by Maussoft B.V., see "Code signing" below.

After the install pos4win starts each time you sign in to Windows. "Start
when I sign in" in its menu switches that off.

To use it without installing, download `pos4win-<version>-amd64.exe`
instead and run it from anywhere. For Windows on ARM there is
`pos4win-<version>-arm64.exe`, a native build that is only available as a
portable exe. A portable copy does not start with Windows until you switch
that on in the menu, and Check for updates opens the download page instead
of installing.

Each release has a `SHA256SUMS` file. To check a download, compare its hash
with the one listed there, for example in PowerShell:

    Get-FileHash pos4win-<version>-amd64.exe

### Code signing

The installer and the exes are signed with a Certum code signing certificate
issued to Maussoft B.V. To check, right-click the file in Explorer, choose
Properties and open the "Digital Signatures" tab. SmartScreen may still warn
about a new release until enough people have downloaded it ("More info", "Run
anyway"). Do not run a file that is not signed by Maussoft B.V. The source
and the build script are in this repository, so you can also build the exe
yourself.

It runs on 64-bit Windows 10 and 11.

## Security

There are no prompts, no allow lists to maintain and no certificates. The
threat is a web page in the same browser that should not print or use the
serial ports. The layers:

- **This computer only.** pos4win listens on 127.0.0.1 and ::1 only and
  answers only requests whose Host is `localhost`, 127.0.0.1 or ::1, which
  stops DNS rebinding.
- **Secure pages only.** A browser page must come from `https://` or from
  the computer itself. Plain `http://` sites from elsewhere, `file://`
  pages and sandboxed iframes are refused.
- **Pairing on first use.** The first site that connects is paired and
  stored; other sites are then refused with a message that says how to
  change it. "Reset pairing" in the menu pairs the next site instead.
  `maxPinnedOrigins` in the settings allows more sites, or 0 turns pairing
  off.
- **Least privilege.** A serial port belongs to the connection that opened
  it. pos4win makes no network connections for pages and reads no files.
- **Limits.** At most 120 print jobs per minute per site and 64 MB per
  message.
- **Audit.** Every job is logged with its site, printer, size and result.

Programs that connect without a browser (no `Origin` header) are allowed:
they run as the user and could reach the printer directly. Chrome 147 and
later, and Firefox, ask the user once before a public site may connect to
localhost (Local Network Access). That prompt comes from the browser: answer
"Allow" once on the terminal, or allow the domain by browser policy.

## Data

Everything is in `%APPDATA%\pos4win`:

- `pos4win.json`: the settings, optional. Every field has a default:
  `port` (19100), `maxPinnedOrigins` (1), `allowInsecureOrigins` (false),
  `jobsPerMinute` (120), `maxMessageBytes` and `autostart` (true).
- `paired-sites.json`: the paired sites.
- `pos4win.log` and `print-audit.log`.

The only network access is the update check you start yourself.

## Build (on Linux)

Install the tools once:

    sudo apt install jq wixl msitools wine
    go install github.com/tc-hib/go-winres@latest

The icons, manifest and version info are compiled from `winres/` into
`cmd/pos4win/rsrc_windows_<arch>.syso`, which is not committed. `run.sh` and
`release.sh` generate it.

    go test ./...
    ./run.sh --virtual-printer "Receipt Printer"

`run.sh` builds `pos4win.exe` and runs it with Wine. Under Wine pos4win also
sees the printers of the Linux computer, through CUPS. A virtual printer
writes each page to a PNG file in `virtual-printers\` in the data folder.

`./run.sh --demo` starts it paired with a site that is made up, for screenshots.
It has a data folder of its own among the temporary files and listens on a free
port, so it can run next to the real one.

`./screenshot.sh` makes the picture in this readme, with `--demo` in Wine.

On Linux pos4win also runs without a user interface, with virtual printers
only, which is what the end-to-end tests use:

    go run ./cmd/pos4win --virtual-printer "Receipt Printer"
    cd test/e2e && npm install && npm test

The end-to-end tests run `pos4win.js` against the tray (Node 22 or later,
no packages).

The icon is `winres/icon.svg`. After changing it, run `go run ./tools/genicon`
(needs Inkscape) to render the PNG files next to it, also the grey and the
amber printer.

## Release

    ./release.sh          # 0.1.0 -> 0.1.1 (build, the default)
    ./release.sh minor    # 0.1.1 -> 0.2.0
    ./release.sh major    # 0.2.0 -> 1.0.0
    ./release.sh msi      # only build the MSI of the current version

`release.sh` needs a clean working tree. It raises the version in
`winres/winres.json`, runs the tests, builds
`dist/pos4win-<version>-amd64.msi`, the portable
`dist/pos4win-<version>-amd64.exe` and `dist/pos4win-<version>-arm64.exe` and
`dist/SHA256SUMS`, commits and pushes the version bump and creates the GitHub
release with those four files. The installer is defined in
`installer/pos4win.wxs`. `release.sh` signs the exes and the MSI with
[ssctl](https://github.com/mevdschee/simplysign-go) and the Certum
certificate in SimplySign; run `ssctl login` first.

## Layout

- `internal/api`: the JSON-RPC methods, sessions and events.
- `internal/server`: the localhost HTTP and WebSocket listener, the status
  page and the served client.
- `internal/security`: Host and origin checks, pairing and the rate limit.
- `internal/device`: printers. `printers_windows.go` is winspool and GDI,
  `printers_virtual.go` the file-backed printers.
- `internal/serial`: serial ports and code pages.
- `internal/service`: puts it together without a user interface.
- `internal/ui`: the tray icon and its menu. `internal/config`,
  `internal/update`: settings and the update check.
- `web/`: `pos4win.js`, `pos4win-loader.js` and the example page.
- `test/e2e`: the end-to-end test of the client.
