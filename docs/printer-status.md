# Printer status

## Printer details

```js
const printers = await pos.printers.list();
for (const p of printers) {
  console.log(p.name, p.driver, p.density, p.default, p.trays, p.sizes);
}
```

| Field | |
|-------|---|
| `name` | the name to print to |
| `driver` | the driver name |
| `default` | whether it is the Windows default printer |
| `density` | the highest resolution in dpi |
| `connection` | the port, such as `USB001` or `IP_192.168.1.20` |
| `trays` | the paper sources |
| `sizes` | the paper sizes, each `{name, in: {width, height}, mm: {width, height}}` |

To pick a printer, filter the list in your page:

```js
const receipt = printers.find(p => /tm-t|receipt/i.test(p.driver + ' ' + p.name));
```

## Watching

```js
pos.on('printer', e => {
  console.log(e.printer, e.eventType, e.severity, e.statusText);
});
await pos.printers.watch();
```

`watch()` sends the current state of every printer right away, then an
event whenever a printer or one of its jobs changes. It is checked every two
seconds. `printers.unwatch()` stops it; closing the connection does too.

To ask once instead:

```js
const states = await pos.printers.status('Receipt'); // [{eventType, statusText, severity, ...}]
```

## Events

```js
{
  printer: 'EPSON TM-T20III Receipt',
  eventType: 'PRINTER',      // or 'JOB'
  statusText: 'PAPER_OUT',
  severity: 'WARN',          // INFO, WARN, ERROR or FATAL
  statusCode: 16,            // the Windows status bits
  jobId: 12,                 // JOB events only
  jobName: 'Order 1234'      // JOB events only
}
```

A printer can be in more than one state at once, which gives one event per
state.

## Printer states

`eventType: 'PRINTER'`, from the Windows printer status:

| severity | statusText |
|----------|------------|
| `FATAL` | `ERROR`, `PAPER_JAM`, `OFFLINE`, `NOT_AVAILABLE`, `NO_TONER`, `PAGE_PUNT`, `OUT_OF_MEMORY`, `UNMAPPED` |
| `WARN` | `PAUSED`, `PAPER_OUT`, `PAPER_PROBLEM`, `PENDING_DELETION`, `OUTPUT_BIN_FULL`, `TONER_LOW`, `USER_INTERVENTION`, `DOOR_OPEN`, `SERVER_UNKNOWN` |
| `INFO` | `OK`, `MANUAL_FEED`, `IO_ACTIVE`, `BUSY`, `PRINTING`, `WAITING`, `PROCESSING`, `INITIALIZING`, `WARMING_UP`, `POWER_SAVE` |

## Job states

`eventType: 'JOB'`, for each job in the queue:

| severity | statusText |
|----------|------------|
| `ERROR` | `ERROR`, `OFFLINE` |
| `WARN` | `PAPEROUT`, `USER_INTERVENTION`, `RESTART` |
| `INFO` | `SCHEDULED`, `SPOOLING`, `PRINTING`, `PAUSED`, `COMPLETE`, `DELETING`, `DELETED`, `RETAINED`, `RENDERING_LOCALLY` |
| `FATAL` | `UNMAPPED` |

What a printer reports depends on its driver and connection. Many USB
receipt printers only report `OFFLINE` when they are switched off, and
nothing for paper out unless the manufacturer's status software is
installed.

## Cancelling jobs

```js
await pos.printers.cancel('Receipt', 12); // one job, by jobId from an event
await pos.printers.cancel('Receipt');     // every job in the queue
```

## Example: warn the cashier

```js
pos.on('printer', e => {
  if (e.printer !== receiptPrinter) return;
  if (e.severity === 'INFO') hideWarning();
  else showWarning(e.statusText.replace(/_/g, ' ').toLowerCase());
});
await pos.printers.watch();
```
