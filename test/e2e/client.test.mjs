// End-to-end test of web/pos4win.js against a pos4win built from this
// repository, with a virtual printer. Needs Go and Node 22 or later.
import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import { spawn, execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync, readdirSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const repo = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const port = 19188;
const data = mkdtempSync(join(tmpdir(), 'pos4win-e2e-'));
const PNG = 'iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAAAAABX3VL4AAAADklEQVR4nGNg+M/A8B8ABQEB/11pNdkAAAAASUVORK5CYII=';
let tray, pos4win;

before(async () => {
  const bin = join(data, 'pos4win');
  execFileSync('go', ['build', '-o', bin, './cmd/pos4win'], { cwd: repo, stdio: 'inherit' });
  tray = spawn(bin, ['--port', String(port), '--data-dir', data, '--virtual-printer', 'Receipt Printer'], { stdio: 'ignore' });
  // Load the client the way a page does: from the tray.
  for (let i = 0; ; i++) {
    try {
      const src = await (await fetch(`http://localhost:${port}/pos4win.js`)).text();
      new Function(src).call(globalThis);
      pos4win = globalThis.pos4win;
      break;
    } catch (e) {
      if (i > 50) throw e;
      await new Promise(r => setTimeout(r, 100));
    }
  }
});

after(() => tray?.kill());

test('connect, list and print', async () => {
  const pos = await pos4win.connect({ port });
  const v = await pos.version();
  assert.equal(v.api, 1);
  const printers = await pos.printers.list();
  assert.deepEqual(printers.map(p => p.name), ['Receipt Printer']);

  await pos.print('Receipt Printer', [PNG, 'data:image/png;base64,' + PNG], { copies: 1, width: 72, units: 'mm' });
  const dir = join(data, 'virtual-printers', 'Receipt Printer');
  assert.equal(readdirSync(dir).length, 2);

  const before = readdirSync(dir).length;
  await pos.printRaw('Receipt Printer', '\x1B\x70\x00\x19\xFA');           // open the drawer
  await pos.printRaw('Receipt Printer', new Uint8Array([0x1B, 0x40, 0x0A]), { jobName: 'raw' });
  const files = readdirSync(dir).sort().slice(before);
  assert.deepEqual(readFileSync(join(dir, files[0])), Buffer.from([0x1B, 0x70, 0x00, 0x19, 0xFA]));
  assert.deepEqual(readFileSync(join(dir, files[1])), Buffer.from([0x1B, 0x40, 0x0A]));
  await assert.rejects(pos.printRaw('Receipt Printer', 'caf\u00e9 \u20ac'), /\\x00-\\xFF/);
  await assert.rejects(pos.printRaw('Receipt Printer', [256]), /not a byte/);

  await assert.rejects(pos.print('Nope', PNG), /printer not found/);
  await assert.rejects(pos.print('Receipt Printer', 'bm90IGFuIGltYWdl'), /decoding image/);
  await assert.rejects(pos.print('Receipt Printer', 42), /an image must be/);
  pos.close();
});

test('printer events', async () => {
  const pos = await pos4win.connect({ port });
  const event = new Promise(resolve => pos.on('printer', resolve));
  await pos.printers.watch();
  const e = await event;
  assert.equal(e.printer, 'Receipt Printer');
  assert.equal(e.statusText, 'OK');
  const closed = new Promise(resolve => pos.on('close', resolve));
  pos.close();
  await closed;
  await assert.rejects(pos.printers.list(), /not connected/);
});

test('not running', async () => {
  await assert.rejects(pos4win.connect({ port: port + 1 }), /not running/);
});
