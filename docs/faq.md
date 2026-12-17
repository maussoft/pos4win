# FAQ and troubleshooting

## What does it cost?

Nothing. pos4win is MIT licensed, needs no certificates and shows no
prompts.

## Which systems does it run on?

64-bit Windows 10 and 11, on x64 or ARM. Any current browser works: Chrome,
Edge, Firefox and other Chromium based browsers.

## "pos4win is not running on this computer"

- Check the printer icon in the notification area (it may be in the
  overflow, behind the arrow). Start pos4win from the Start menu if it is
  not there.
- Open http://localhost:19100/ in the same browser. If that page loads but
  your site cannot connect, the browser is blocking the site: allow it in
  the browser's local network prompt, see
  [Connecting from the browser](connecting.md#the-browsers-local-network-prompt).
  In Chrome and Edge the loader reports that itself, with code `blocked`.
- If the page does not load, check `pos4win.log` in `%APPDATA%\pos4win`.
  "address already in use" means another program has port 19100; change the
  [port](deployment.md#settings).
- Antivirus with web filtering can block `localhost`; allow
  `http://localhost:19100`.

## "pos4win is paired with another site"

The terminal is paired with another site. Choose "Reset pairing" in the
tray menu and reload your page. See [Pairing](connecting.md#pairing).

## "... is not a secure context (use https)"

The page is plain `http://` from another host. Serve it over `https://`,
or see [Which pages may connect](connecting.md#which-pages-may-connect).

## My printer is not listed

pos4win lists the printers Windows has. Check Settings, Bluetooth &
devices, Printers & scanners: the printer must be installed there, with a
driver. Printers added after a page connected show up the next time
`printers.list()` is called.

## The receipt is tiny, blurry or cut off

- Draw the image at the printer's resolution: for 80 mm paper 576 pixels
  wide, for 58 mm paper 384, and print it with `{width: 72, units: 'mm'}`
  or `{width: 48, units: 'mm'}`.
- Set the paper size in the printer's driver to the roll, not to A4 or
  Letter.
- Draw black on white without anti-aliased grey for sharp text and
  barcodes.

See [Printing](printing.md#receipts).

## Can it print PDF or HTML?

No. Render them to a canvas in the page first (for example with pdf.js or
html2canvas) and print the canvas.

## Can it send printer commands (ESC/POS, ZPL)?

Yes, with `printRaw`, which sends your bytes to the printer unchanged. See
[Raw printing](printing.md#raw-printing).

## How do I open the cash drawer?

Send the drawer command with `printRaw`:
`pos.printRaw('Receipt', '\x1B\x70\x00\x19\xFA')`. See
[Opening the cash drawer](printing.md#opening-the-cash-drawer).

## The raw job prints garbage or nothing

The printer does not understand the bytes: check that they are in its
language (ESC/POS, ZPL, ...) and that text is in its code page. If the
spooler refuses the job, add a "Generic / Text Only" printer on the same
port and print raw to that one.

## Can pages reach USB devices, files or the network through it?

No. pos4win only prints and talks to serial ports. USB devices that show up
as a COM port work as [serial ports](serial.md).

## How do I debug it?

- Try the same thing on the example page, http://localhost:19100/example.
  If it works there, the problem is in your page.
- The browser's developer tools show the WebSocket messages: Network, filter
  on WS, select the connection to `localhost:19100`, then Messages. They are
  JSON-RPC, described in the [API reference](API.md#wire-protocol).
- `pos4win.log` shows connections and refusals, `print-audit.log` every
  print job.
- Run with a [virtual printer](deployment.md#command-line) to see the pages
  as PNG files.

## Can I install a new version over an old one?

Yes, the MSI replaces the old version and keeps the settings and pairing.
