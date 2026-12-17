# pos4win API

Pages use `pos4win.js`, which the tray serves at
`http://localhost:19100/pos4win.js`. Underneath it is JSON-RPC 2.0 over a
WebSocket on `ws://localhost:19100/`, described at the end for clients in
other languages. The API level is 1; `version()` reports it.

## JavaScript

```html
<script src="/js/pos4win-loader.js"></script>
<script>
  pos4win.connect().then(async pos => {
    pos.on('printer', e => console.log(e.printer, e.statusText));
    await pos.print('Receipt', document.querySelector('canvas'), { width: 72, units: 'mm' });
  }).catch(e => alert(e.message));
</script>
```

`pos4win-loader.js` is a small file you host with your application. Its
`pos4win.connect()` loads the client from the tray, so a tray update also
updates the client. Set `data-port` on its script tag for another port.

### `pos4win.connect({port}) → Promise<Connection>`

Rejects with code `not-running` ("pos4win is not running on this
computer"), with code `blocked` when the browser does not let the page reach
the tray (see [Connecting](connecting.md#the-browsers-local-network-prompt)),
or with the reason the tray refused the page (for example, it is paired with
another site).

### `pos4win.load()`

Only in the loader: loads the client from the tray without connecting, and
rejects with code `not-running` or `blocked` like `connect()`. Use it to
show early whether pos4win is there.

### `pos4win.toBase64(image)`

Converts an image as `print` accepts it (a data: URL, canvas or Blob) to
base64, as a promise.

### Connection

| Method | Result |
|--------|--------|
| `version()` | `{version, api}` |
| `print(printer, images, options)` | prints, one image per page |
| `printRaw(printer, data, {jobName})` | sends bytes to the printer unchanged |
| `printers.list()` | `[{name, driver, default, density, connection, trays, sizes}]` |
| `printers.status(printer)` | `[state]`, see the `printer` event |
| `printers.watch()` | sends a `printer` event now and whenever a state changes |
| `printers.unwatch()` | stops that |
| `printers.cancel(printer, jobId)` | cancels a job, or every job without `jobId` |
| `serial.list()` | `["COM1", ...]` |
| `serial.open(port, options)` | opens the port for this connection |
| `serial.write(port, data)` | sends a string (encoded) or a `Uint8Array` |
| `serial.close(port)` | closes it |
| `on(event, callback)` | subscribes; returns a function that unsubscribes |
| `close()` | closes the connection, and with it its ports |

Every method returns a promise. Errors are `Error` objects with a `code`.

### `print(printer, images, options)`

`images` is one image or an array: a base64 PNG, JPEG, GIF or BMP, a
`data:` URL, a canvas or a `Blob`. Each is printed on its own page through the
printer driver, so it works on any printer that has a Windows driver,
receipt and label printers included. Transparent pixels print as paper.

| Option | Default | |
|--------|---------|---|
| `copies` | 1 | |
| `jobName` | | the name in the print queue |
| `orientation` | `portrait` | or `landscape` |
| `units` | `in` | or `mm`, for the sizes below |
| `width`, `height` | | the printed size; give one to keep the aspect ratio |
| `margins` | 0 | a number, or `{top, right, bottom, left}` |
| `fit` | true | scale to the printable area when no size is given; false prints at `dpi` |
| `dpi` | 96 | the resolution of the image when `fit` is false |

For a 80 mm receipt printer, render the receipt on a canvas 576 pixels wide
(72 mm at 203 dpi) and print it with `{width: 72, units: 'mm'}`.

### `printRaw(printer, data, options)`

Sends `data` to the printer exactly as given, past the driver, as one job:
printer commands such as ESC/POS, ZPL or EPL, or the cash drawer kick.
pos4win does not look at the bytes. `data` is a `Uint8Array`, an
`ArrayBuffer`, an array of numbers 0-255, or a string whose characters are
all `\x00` to `\xFF` (one byte each). Other strings are refused: encode text
to the printer's code page yourself. The only option is `jobName`.

```js
await pos.printRaw('Receipt', '\x1B\x70\x00\x19\xFA'); // ESC/POS: open the cash drawer
```

### `serial.open(port, options)`

| Option | Default | |
|--------|---------|---|
| `baudRate` | 9600 | |
| `dataBits` | 8 | |
| `stopBits` | 1 | 1, 1.5 or 2 |
| `parity` | `none` | `odd`, `even`, `mark`, `space` |
| `flowControl` | `none` | `rtscts`, `xonxoff` |
| `encoding` | | the code page of text, such as `CP437` or `Cp1252`; without one, text whose characters all fit in a byte is sent as those bytes, other text as UTF-8 |

A port belongs to the connection that opened it and closes with it.

### Events

| Event | Payload |
|-------|---------|
| `printer` | `{printer, eventType, statusText, severity, statusCode, jobId, jobName}`; `eventType` is `PRINTER` or `JOB`, `severity` is `INFO`, `WARN`, `ERROR` or `FATAL` |
| `serial` | `{port, text, base64}` for every read, as it arrives, or `{port, error}` after which the port is closed |
| `close` | `{code, reason}` when the connection ends |

Serial data is not split into messages: a scale's reply can arrive in more
than one event, so collect it until your end marker.

## Wire protocol

JSON-RPC 2.0, one message per WebSocket text frame. A request:

```json
{"jsonrpc": "2.0", "id": 7, "method": "print",
 "params": {"printer": "Receipt", "images": ["iVBORw0..."], "width": 72, "units": "mm"}}
```

The answer is `{"jsonrpc": "2.0", "id": 7, "result": null}`, or an error
`{"jsonrpc": "2.0", "id": 7, "error": {"code": -32000, "message": "..."}}`.
Codes: -32700 invalid JSON, -32600 invalid request, -32601 unknown method,
-32602 invalid parameters, -32000 the call failed, -32001 the page is
refused.

| Method | Params |
|--------|--------|
| `version` | |
| `print` | `{printer, images, ...options}` |
| `printRaw` | `{printer, base64, jobName}` |
| `printers.list` | |
| `printers.status` | `{printer}` |
| `printers.watch`, `printers.unwatch` | |
| `printers.cancel` | `{printer, jobId}` |
| `serial.list` | |
| `serial.open` | `{port, options}` |
| `serial.write` | `{port, text}` or `{port, base64}` |
| `serial.close` | `{port}` |

Events are notifications: `{"jsonrpc": "2.0", "method": "printer", "params": {...}}`.

Calls run concurrently, except `print`, `printRaw` and `serial.write`, which
run one at a time per connection in the order they were sent.
