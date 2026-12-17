/*
 * pos4win.js: the client of the pos4win tray, served by the tray itself at
 * http://localhost:19100/pos4win.js. Load it with pos4win-loader.js, which
 * your application hosts, so the client always matches the tray.
 *
 *   const pos = await pos4win.connect();
 *   const printers = await pos.printers.list();
 *   await pos.print('Receipt', canvas, { width: 72, units: 'mm' });
 *
 * See docs/API.md.
 */
(function (root) {
  'use strict';

  var script = typeof document !== 'undefined' && document.currentScript;
  var DEFAULT_PORT = 19100;

  function PosError(message, code) {
    var e = new Error(message);
    e.name = 'Pos4winError';
    e.code = code;
    return e;
  }

  // toBase64 turns an image into the base64 the tray expects: a base64
  // string, a data: URL, a canvas, or a Blob/File.
  function toBase64(img) {
    if (typeof img === 'string') {
      var comma = img.indexOf(',');
      return Promise.resolve(img.lastIndexOf('data:', 0) === 0 ? img.slice(comma + 1) : img);
    }
    if (img && typeof img.toDataURL === 'function') {
      return toBase64(img.toDataURL('image/png'));
    }
    if (typeof Blob !== 'undefined' && img instanceof Blob) {
      return new Promise(function (resolve, reject) {
        var r = new FileReader();
        r.onload = function () { resolve(toBase64(r.result)); };
        r.onerror = function () { reject(r.error); };
        r.readAsDataURL(img);
      });
    }
    return Promise.reject(PosError('an image must be base64, a data: URL, a canvas or a Blob'));
  }

  function Connection(ws) {
    var nextId = 1;
    var pending = {};
    var listeners = {};

    function emit(event, payload) {
      (listeners[event] || []).slice().forEach(function (cb) {
        try { cb(payload); } catch (e) { setTimeout(function () { throw e; }); }
      });
    }

    ws.onmessage = function (ev) {
      var m;
      try { m = JSON.parse(ev.data); } catch (e) { return; }
      if (m.id != null && pending[m.id]) {
        var p = pending[m.id];
        delete pending[m.id];
        if (m.error) p.reject(PosError(m.error.message, m.error.code));
        else p.resolve(m.result);
      } else if (m.method) {
        emit(m.method, m.params);
      }
    };
    ws.onclose = function (ev) {
      Object.keys(pending).forEach(function (id) {
        pending[id].reject(PosError(ev.reason || 'connection to pos4win closed'));
      });
      pending = {};
      emit('close', { code: ev.code, reason: ev.reason });
    };

    function call(method, params) {
      if (ws.readyState !== 1) return Promise.reject(PosError('not connected to pos4win'));
      var id = nextId++;
      return new Promise(function (resolve, reject) {
        pending[id] = { resolve: resolve, reject: reject };
        ws.send(JSON.stringify({ jsonrpc: '2.0', id: id, method: method, params: params }));
      });
    }

    // on subscribes to 'printer', 'serial' or 'close'; it returns a function
    // that unsubscribes.
    this.on = function (event, cb) {
      (listeners[event] = listeners[event] || []).push(cb);
      return function () {
        listeners[event] = (listeners[event] || []).filter(function (f) { return f !== cb; });
      };
    };
    this.close = function () { ws.close(1000); };
    this.version = function () { return call('version'); };

    // print prints one image per page through the printer driver.
    this.print = function (printer, images, options) {
      var list = Array.isArray(images) ? images : [images];
      return Promise.all(list.map(toBase64)).then(function (b64) {
        var params = { printer: printer, images: b64 };
        for (var k in options || {}) params[k] = options[k];
        return call('print', params);
      });
    };

    // printRaw sends bytes to the printer exactly as given, past the driver:
    // a Uint8Array, an ArrayBuffer, an array of numbers, or a string of
    // characters \x00-\xFF (one byte each, no text encoding).
    this.printRaw = function (printer, data, options) {
      var b64;
      try { b64 = rawToBase64(data); } catch (e) { return Promise.reject(e); }
      return call('printRaw', { printer: printer, base64: b64, jobName: (options || {}).jobName });
    };

    this.printers = {
      list: function () { return call('printers.list'); },
      status: function (printer) { return call('printers.status', { printer: printer }); },
      watch: function () { return call('printers.watch'); },
      unwatch: function () { return call('printers.unwatch'); },
      cancel: function (printer, jobId) { return call('printers.cancel', { printer: printer, jobId: jobId }); }
    };

    this.serial = {
      list: function () { return call('serial.list'); },
      open: function (port, options) { return call('serial.open', { port: port, options: options }); },
      // write sends text (encoded with the port's encoding) or bytes.
      write: function (port, data) {
        var params = { port: port };
        if (typeof data === 'string') params.text = data;
        else {
          try { params.base64 = bytesToBase64(data); } catch (e) { return Promise.reject(e); }
        }
        return call('serial.write', params);
      },
      close: function (port) { return call('serial.close', { port: port }); }
    };
    Object.freeze(this.printers);
    Object.freeze(this.serial);
  }

  function bytesToBase64(data) {
    var b = data instanceof ArrayBuffer ? new Uint8Array(data) : data;
    if (!b || typeof b.length !== 'number') throw PosError('data must be bytes');
    var s = '';
    for (var i = 0; i < b.length; i++) {
      var n = b[i];
      if (typeof n !== 'number' || n < 0 || n > 255 || n % 1) throw PosError('data[' + i + '] is not a byte');
      s += String.fromCharCode(n);
    }
    return btoa(s);
  }

  function rawToBase64(data) {
    if (typeof data === 'string') {
      if (/[^\x00-\xff]/.test(data)) {
        throw PosError('a raw string may only hold characters \\x00-\\xFF; encode text to bytes first');
      }
      return btoa(data);
    }
    return bytesToBase64(data);
  }

  // connect opens a connection to the tray on this computer.
  function connect(options) {
    options = options || {};
    var port = options.port || (script && script.src && Number(new URL(script.src).port)) || DEFAULT_PORT;
    return new Promise(function (resolve, reject) {
      var ws;
      try {
        ws = new WebSocket('ws://localhost:' + port + '/');
      } catch (e) {
        reject(PosError('cannot connect to pos4win: ' + e.message));
        return;
      }
      var conn;
      ws.onopen = function () {
        conn = new Connection(ws);
        // The first call shows whether the tray accepts this page.
        conn.version().then(function () { resolve(conn); }, function (e) { ws.close(); reject(e); });
      };
      ws.onerror = function () {
        if (!conn) reject(PosError('pos4win is not running on this computer', 'not-running'));
      };
    });
  }

  var client = Object.freeze({ connect: connect, toBase64: toBase64 });
  root.pos4winClient = client;
  // Loaded by pos4win-loader.js, the loader stays window.pos4win and
  // hands calls to this client.
  if (!(root.pos4win && root.pos4win.loader)) root.pos4win = client;
})(typeof self !== 'undefined' ? self : this);
