# Serial ports

For scales, pole displays, scanners and other devices on a COM port,
including USB devices that show up as a COM port.

## List ports

```js
const ports = await pos.serial.list(); // ['COM1', 'COM3']
```

## Open and close

```js
await pos.serial.open('COM3', {
  baudRate: 9600, dataBits: 8, stopBits: 1, parity: 'none', flowControl: 'none',
  encoding: 'CP437'
});
// ...
await pos.serial.close('COM3');
```

Every option has the default shown, except `encoding`. A port belongs to the
connection that opened it: another page cannot use it, and it closes when
the connection closes. Opening a port that is in use fails.

| Option | Values |
|--------|--------|
| `baudRate` | 9600 by default |
| `dataBits` | 5 to 8 |
| `stopBits` | 1, 1.5 or 2 |
| `parity` | `none`, `odd`, `even`, `mark`, `space` |
| `flowControl` | `none`, `rtscts`, `xonxoff` |
| `encoding` | the code page for text, see below |

## Send data

```js
await pos.serial.write('COM3', 'W\r');                               // text
await pos.serial.write('COM3', new Uint8Array([0x1B, 0x40]));        // bytes
```

Text is converted with the port's `encoding`, such as `CP437`, `CP850`,
`Cp1252`, `ISO-8859-15` or `UTF-8`. Without one, text whose characters all
fit in a byte (`\x00` to `\xFF`) is sent as those bytes, other text as
UTF-8. Characters the code page does not have are sent as `?`.

Writes to a port go out in the order you made them.

## Receive data

```js
pos.on('serial', e => {
  if (e.error) console.error(e.port, e.error);   // the port is closed
  else console.log(e.port, e.text, e.base64);    // text and the raw bytes
});
```

Every read from the port is an event, as it arrives. A device's message can
arrive in more than one event, so collect the data until the end of the
message.

## Example: a scale

Many scales answer a command with a message between STX (`\x02`) and CR
(`\r`). For an Optima scale set to "command request" mode, `R` reads the
weight:

```js
let buffer = '';
pos.on('serial', e => {
  if (e.port !== 'COM3' || e.error) return;
  buffer += e.text;
  let end;
  while ((end = buffer.indexOf('\r')) >= 0) {
    const message = buffer.slice(0, end);
    buffer = buffer.slice(end + 1);
    const start = message.lastIndexOf('\x02');
    showWeight(message.slice(start + 1).trim());   // e.g. '  1.250kg'
  }
});

await pos.serial.open('COM3', { baudRate: 9600 });
await pos.serial.write('COM3', 'R\n');
```

Other commands of that scale: `T` tare, `Z` zero, `P` print, `C` kg/lb, `G`
gross weight. Check the manual of your scale for its commands and settings.

## Example: a pole display

```js
await pos.serial.open('COM4', { baudRate: 9600, encoding: 'CP437' });
await pos.serial.write('COM4', '\x0C' + 'Total'.padEnd(20) + '€ 12,50'.padStart(20));
```

`\x0C` clears most displays; the commands differ per display.

## Troubleshooting

- `the port is not open`: open it first, on this connection.
- Access denied when opening: another program, or another page, has the
  port open.
- Garbled data: the baud rate, parity or data bits do not match the device.
