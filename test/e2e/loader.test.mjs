// Test of web/pos4win-loader.js when it cannot load the client: it tells a
// tray that is not running apart from a browser that blocks the page.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';
import vm from 'node:vm';

const source = readFileSync(join(dirname(fileURLToPath(import.meta.url)), '..', '..', 'web', 'pos4win-loader.js'), 'utf8');

// loader runs the loader in a fake page on host, where the script load
// always fails and the permission query answers with query.
function loader(host, query) {
  const window = {
    location: { hostname: host },
    navigator: query ? { permissions: { query } } : {},
  };
  window.document = {
    currentScript: null,
    createElement: () => ({}),
    head: { appendChild: s => setTimeout(() => s.onerror(), 0) },
  };
  vm.runInNewContext(source, { window, document: window.document, Promise, Error, Object, Number, Date, setTimeout });
  return window.pos4win;
}

const state = s => async () => ({ state: s });

test('not running when access is granted', async () => {
  await assert.rejects(loader('shop.example', state('granted')).connect(), { code: 'not-running', message: /not running/ });
});

test('blocked when access is denied', async () => {
  await assert.rejects(loader('shop.example', state('denied')).connect(), { code: 'blocked', message: /blocks this site/ });
});

test('blocked when access is not answered', async () => {
  await assert.rejects(loader('shop.example', state('prompt')).load(), { code: 'blocked', message: /choose Allow/ });
});

test('older permission name', async () => {
  const query = async ({ name }) => {
    if (name !== 'local-network-access') throw new TypeError('unknown permission');
    return { state: 'denied' };
  };
  await assert.rejects(loader('shop.example', query).connect(), { code: 'blocked' });
});

test('not running when the browser does not say', async () => {
  const query = async () => { throw new TypeError('unknown permission'); };
  await assert.rejects(loader('shop.example', query).connect(), { code: 'not-running' });
  await assert.rejects(loader('shop.example', null).connect(), { code: 'not-running' });
});

test('not running for pages on this computer', async () => {
  await assert.rejects(loader('localhost', state('prompt')).connect(), { code: 'not-running' });
});
