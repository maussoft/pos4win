# Getting started

pos4win is a small program in the Windows notification area. Web pages on
the same computer talk to it over a WebSocket on `localhost`, to print and
to use serial ports. Pages use the JavaScript client `pos4win.js`, which the
tray serves itself.

## 1. Install the tray

Download `pos4win-<version>-amd64.msi` from the
[releases](https://github.com/maussoft/pos4win/releases) and run it. It
installs for the current user, needs no admin rights and starts pos4win now
and at every sign-in. A printer icon appears in the notification area.

To check that it runs, open http://localhost:19100/ in a browser on that
computer. You see the version and the number of connections.

## Try it on the example page

"Open example page" in the tray menu, or http://localhost:19100/example,
opens a page that uses every feature: it lists the printers, prints a
receipt drawn on a canvas or an image file with all print options, sends raw
ESC/POS, ZPL or EPL, opens the cash drawer, shows printer and job events,
cancels jobs, and opens, writes to and reads from serial ports. It is a
quick way to test a terminal. The page is served by the tray itself, so it
does not pair the tray with a site. Its source,
[`web/example.js`](../web/example.js), shows the API in use.

## 2. Add the loader to your page

Copy [`web/pos4win-loader.js`](../web/pos4win-loader.js) into your
application and include it:

```html
<script src="/js/pos4win-loader.js"></script>
```

That is the only file you host. When you connect, it loads `pos4win.js` from
the tray, so the client always matches the installed tray and a tray update
brings the matching client with it.

## 3. Connect

```js
pos4win.connect().then(pos => {
  alert('Connected to pos4win');
}).catch(e => alert(e.message));
```

`connect()` rejects with code `not-running` when the tray is not installed or
not running, with code `blocked` when the browser does not let the page
reach it, and with the reason when the tray refuses the page (see
[Connecting from the browser](connecting.md)). The first site that connects
is paired with the tray; that needs no setup.

To keep trying while the tray starts, retry yourself:

```js
async function connect(tries = 5) {
  for (let i = 1; ; i++) {
    try { return await pos4win.connect(); }
    catch (e) { if (i >= tries) throw e; await new Promise(r => setTimeout(r, 1000)); }
  }
}
```

## 4. Find a printer

```js
const printers = await pos.printers.list();
// [{name: 'EPSON TM-T20III Receipt', driver: '...', default: false, density: 203, ...}, ...]
const receipt = printers.find(p => /receipt/i.test(p.name));
const fallback = printers.find(p => p.default);
```

Use the exact `name` when printing.

## 5. Print

pos4win prints images through the printer driver, one image per page. Draw
what you want to print on a canvas, or use a PNG or JPEG you already have:

```js
const canvas = document.createElement('canvas');
canvas.width = 576; canvas.height = 200;            // 72 mm at 203 dpi
const g = canvas.getContext('2d');
g.fillStyle = '#fff'; g.fillRect(0, 0, canvas.width, canvas.height);
g.fillStyle = '#000'; g.font = 'bold 40px sans-serif';
g.fillText('Thank you!', 20, 80);

await pos.print(receipt.name, canvas, { width: 72, units: 'mm' });
```

## 6. All together

```js
pos4win.connect()
  .then(async pos => {
    const printers = await pos.printers.list();
    const printer = printers.find(p => /receipt/i.test(p.name)) || printers.find(p => p.default);
    await pos.print(printer.name, canvas, { width: 72, units: 'mm' });
    pos.close();
  })
  .catch(e => console.error(e));
```

## What next

- [Printing](printing.md) for page sizes, labels, margins and copies, raw
  printer commands and opening the cash drawer.
- [Printer status](printer-status.md) to show paper out or offline.
- [Serial ports](serial.md) for scales and pole displays.
- [API reference](API.md) for everything else.

To try it without a printer, start the tray with a virtual printer, which
saves every page as a PNG file (see [Deployment](deployment.md#command-line)).
