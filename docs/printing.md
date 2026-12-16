# Printing

```js
await pos.print(printer, images, options);
```

Every print goes through the printer's Windows driver, so it works on any
printer that has one: office printers, receipt printers and label printers.
Each image is printed on its own page. pos4win does not print PDF or HTML:
render those to an image in the page first, for example to a canvas. To
send printer commands yourself, use [raw printing](#raw-printing).

## Images

`images` is one image or an array of them, each:

- a base64 PNG, JPEG, GIF or BMP: `'iVBORw0KGgo...'`
- a `data:` URL: `canvas.toDataURL()` or `'data:image/png;base64,...'`
- a canvas element
- a `Blob` or `File`, for example from `fetch(url).then(r => r.blob())` or a
  file input

```js
const logo = await fetch('/img/logo.png').then(r => r.blob());
await pos.print('Office printer', [page1Canvas, page2Canvas, logo]);
```

Transparent pixels print as paper. Use black on white for thermal printers;
grey prints dithered or not at all, depending on the driver.

## Size

Without a size the image is scaled to fit the printable area of the page,
keeping its proportions.

| Option | |
|--------|---|
| `units` | `in` (default) or `mm` |
| `width` | the printed width; the height follows from the image |
| `height` | the printed height; the width follows |
| `width` and `height` | fit inside that box, keeping the proportions |
| `fit: false` | print at the image's own size, see `dpi` |
| `dpi` | the resolution of the image when `fit` is false, 96 by default |

### Receipts

A receipt printer with 80 mm paper prints 72 mm wide, which is 576 dots at
203 dpi; 58 mm paper prints 48 mm, 384 dots. Draw the receipt that many
pixels wide and as long as it needs to be, then:

```js
await pos.print('Receipt', canvas, { width: 72, units: 'mm' });
```

Set the paper in the driver to the roll ("Roll paper 80 x 297 mm" or
similar) and, if the driver offers it, to cut after each page. To open the
cash drawer, see [below](#opening-the-cash-drawer).

### Labels

Make the image the shape of the label and give both sides, for example a
2.25 x 1.25 inch label:

```js
await pos.print('Label printer', labelCanvas, { width: 2.25, height: 1.25 });
```

Draw barcodes at the printer's own resolution (`density` from
`printers.list()`), with whole dots per bar, so they are not resampled and
stay scannable.

## Orientation

```js
await pos.print('Office printer', wideCanvas, { orientation: 'landscape' });
```

`portrait` is the default.

## Margins

```js
await pos.print('Office printer', canvas, { margins: 0.5 });                       // all sides
await pos.print('Office printer', canvas, { margins: { top: 10, left: 5 }, units: 'mm' });
```

Margins are measured from the edge of the paper. A printer cannot print in
its own unprintable border, whatever the margins.

## Copies and job name

```js
await pos.print('Receipt', canvas, { copies: 2, jobName: 'Order 1234' });
```

The job name is what the Windows print queue shows.

## Order and errors

`print` resolves when the job is in the Windows print queue, not when the
paper comes out; use [printer status](printer-status.md) to follow it.
Prints from one connection reach the queue in the order you called `print`,
even without waiting for each one, so this keeps the order:

```js
await Promise.all(orders.map(o => pos.print('Receipt', render(o))));
```

`print` rejects with a message, for example `printer not found`,
`images[0]: decoding image: ...`, or that the page sent too many jobs (120
per minute by default).

## Raw printing

```js
await pos.printRaw(printer, data, { jobName });
```

`printRaw` sends bytes to the printer exactly as given, as one job, past the
driver: printer commands in the printer's own language (ESC/POS, ZPL, EPL
and so on). pos4win does not interpret, convert or encode anything, so the
bytes must be what the printer expects.

`data` is one of:

- a `Uint8Array` or an `ArrayBuffer`;
- an array of numbers 0-255: `[0x1B, 0x40]`;
- a string whose characters are all `\x00` to `\xFF`, one byte each:
  `'\x1B\x40'`. Other characters are refused; convert text to the printer's
  code page yourself.

```js
// ESC/POS: initialize, print a line in the printer's font, feed and cut.
await pos.printRaw('Receipt', '\x1B\x40' + 'Thank you!\n' + '\n\n\n' + '\x1D\x56\x00');

// ZPL label
await pos.printRaw('Zebra', '^XA^FO50,50^ADN,36,20^FDHello^FS^XZ');
```

The printer's Windows queue still applies, so `printers.watch()` reports
the job like any other. A few printers with newer (v4) drivers do not
accept raw jobs; pos4win then tries the pass-through those drivers offer,
and if that fails too, `printRaw` rejects with the spooler's error. A
"Generic / Text Only" queue on the same port accepts raw jobs from any
printer.

Prints and raw prints from one connection reach the queue in the order you
made them, so a receipt and the drawer kick after it do not swap.

## Opening the cash drawer

A cash drawer plugs into the receipt printer, which opens it on a command.
Send that command with `printRaw`:

```js
await pos.printRaw('Receipt', '\x1B\x70\x00\x19\xFA'); // ESC p 0: pulse pin 2
await pos.printRaw('Receipt', '\x1B\x70\x01\x19\xFA'); // ESC p 1: pulse pin 5, the second drawer
```

That is the ESC/POS command most receipt printers understand (Epson, Bixolon
and many others). Star printers in Star mode use `'\x07'` (BEL). Check your
printer's manual when the drawer does not open.

A typical sale:

```js
await pos.print('Receipt', receiptCanvas, { width: 72, units: 'mm' });
await pos.printRaw('Receipt', '\x1B\x70\x00\x19\xFA');
```

Most drivers also have a setting to open the drawer with every job, which
works without `printRaw`.
