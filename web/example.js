// The pos4win example page: every feature of the API. Served by the tray at
// /example; it loads the client from the tray with <script src="/pos4win.js">.
(function () {
  'use strict';

  var pos = null;
  var printer = '';
  var $ = function (id) { return document.getElementById(id); };

  function write(el, text, cls) {
    var line = document.createElement('div');
    if (cls) line.className = cls;
    line.textContent = new Date().toLocaleTimeString() + '  ' + text;
    el.appendChild(line);
    el.scrollTop = el.scrollHeight;
  }
  function log(text, cls) { write($('log'), text, cls); }

  // run calls fn when connected and logs the result or error.
  function run(name, fn) {
    if (!pos) { log(name + ': connect first', 'err'); return Promise.resolve(); }
    return Promise.resolve().then(fn).then(function (result) {
      log(name + ': ' + (result === undefined || result === null ? 'ok' : JSON.stringify(result)), 'ok');
      return result;
    }, function (e) {
      log(name + ': ' + e.message + (e.code ? ' (' + e.code + ')' : ''), 'err');
    });
  }

  function needPrinter() {
    if (!printer) throw new Error('select a printer first');
    return printer;
  }

  // --- connection ---------------------------------------------------------

  function setState(connected, text) {
    $('state').textContent = text;
    $('state').className = 'badge ' + (connected ? 'ok' : 'bad');
    $('connect').disabled = connected;
    $('disconnect').disabled = !connected;
  }

  $('connect').onclick = function () {
    pos4win.connect().then(function (p) {
      pos = p;
      setState(true, 'connected');
      pos.on('close', function (e) {
        pos = null;
        setState(false, 'disconnected');
        log('connection closed' + (e.reason ? ': ' + e.reason : ''), 'err');
      });
      pos.on('printer', function (e) {
        write($('printerLog'), e.printer + '  ' + e.eventType + '  ' + e.severity + '  ' + e.statusText +
          (e.jobId ? '  job ' + e.jobId + ' ' + (e.jobName || '') : ''), e.severity === 'INFO' ? 'evt' : 'err');
      });
      pos.on('serial', function (e) {
        if (e.error) { write($('serialLog'), e.port + ' error: ' + e.error, 'err'); return; }
        write($('serialLog'), e.port + '  ' + JSON.stringify(e.text) + '  [' + hex(atob(e.base64)) + ']', 'evt');
      });
      return pos.version().then(function (v) {
        $('version').textContent = 'pos4win ' + v.version + ', API level ' + v.api;
        log('connected to pos4win ' + v.version, 'ok');
        listPrinters();
        listPorts();
      });
    }, function (e) {
      setState(false, 'not connected');
      log('connect: ' + e.message, 'err');
    });
  };
  $('disconnect').onclick = function () { if (pos) pos.close(); };

  // --- printers -----------------------------------------------------------

  function listPrinters() {
    return run('printers.list', function () {
      return pos.printers.list().then(function (list) {
        var body = $('printers');
        body.textContent = '';
        list.forEach(function (p) {
          var tr = document.createElement('tr');
          [p.name, p.driver, p.default ? 'yes' : '', p.density || '', p.connection,
            (p.trays || []).join(', '), (p.sizes || []).map(function (s) { return s.name; }).join(', ')
          ].forEach(function (v) {
            var td = document.createElement('td');
            td.textContent = v;
            tr.appendChild(td);
          });
          tr.onclick = function () { select(p.name); };
          tr.dataset.name = p.name;
          body.appendChild(tr);
        });
        if (!list.length) body.innerHTML = '<tr><td colspan="7" class="muted">No printers.</td></tr>';
        if (!printer && list.length) select((list.filter(function (p) { return p.default; })[0] || list[0]).name);
        else select(printer);
        return list.length + ' printers';
      });
    });
  }
  function select(name) {
    printer = name;
    $('printer').textContent = name || 'none';
    Array.prototype.forEach.call($('printers').rows, function (tr) {
      tr.className = tr.dataset.name === name ? 'selected' : '';
    });
  }
  $('list').onclick = listPrinters;

  // --- image printing -----------------------------------------------------

  var image = null; // a chosen file, else the canvas

  function drawReceipt() {
    var paper = $('paper').value.split(',');
    var c = $('canvas'), g = c.getContext('2d');
    var lines = $('lines').value.split('\n');
    var size = paper[0] === '384' ? 22 : 28;
    c.width = Number(paper[0]);
    c.height = 40 + lines.length * size * 1.35 + 110;
    g.fillStyle = '#fff';
    g.fillRect(0, 0, c.width, c.height);
    g.fillStyle = '#000';
    g.textBaseline = 'top';
    var y = 20;
    lines.forEach(function (line, i) {
      if (line === '--') {
        g.fillRect(0, y + size / 2, c.width, 2);
      } else {
        g.font = (i === 0 ? 'bold ' + Math.round(size * 1.4) : size) + 'px monospace';
        g.fillText(line, 8, y);
      }
      y += size * (i === 0 ? 1.8 : 1.35);
    });
    // A simple barcode-like pattern of whole dots, which prints sharp.
    for (var x = 8; x < c.width - 8; x += 6) {
      g.fillRect(x, y + 20, (x * 7) % 4 + 2, 70);
    }
  }
  ['paper', 'lines'].forEach(function (id) { $(id).oninput = function () { image = null; $('file').value = ''; drawReceipt(); }; });
  $('paper').onchange = function () {
    $('width').value = $('paper').value.split(',')[1];
    $('units').value = 'mm';
    image = null;
    drawReceipt();
  };
  $('file').onchange = function () {
    image = $('file').files[0] || null;
    if (image) log('printing ' + image.name + ' instead of the canvas');
  };

  function num(id) { var v = $(id).value; return v === '' ? undefined : Number(v); }

  $('print').onclick = function () {
    run('print', function () {
      return pos.print(needPrinter(), image || $('canvas'), {
        copies: num('copies'),
        jobName: $('jobName').value || undefined,
        orientation: $('orientation').value,
        units: $('units').value,
        width: num('width'),
        height: num('height'),
        margins: num('margins'),
        fit: $('fit').checked,
        dpi: num('dpi')
      });
    });
  };

  // --- raw printing -------------------------------------------------------

  var samples = {
    escpos: '\\x1B@\\x1Ba\\x01\\x1B!\\x30Coffee shop\\n\\x1B!\\x00\\x1Ba\\x00' +
      '2x Cappuccino       7.00\\n1x Croissant        2.50\\n' +
      '\\x1BE\\x01TOTAL               9.50\\n\\x1BE\\x00\\n\\n\\n\\n\\x1DV\\x00',
    zpl: '^XA\\n^FO50,50^A0N,40,40^FDpos4win^FS\\n^FO50,110^BY2^BCN,80,Y,N,N^FD12345678^FS\\n^XZ\\n',
    epl: '\\nN\\nA50,30,0,4,1,1,N,"pos4win"\\nB50,80,0,1,2,4,80,B,"12345678"\\nP1\\n'
  };
  Array.prototype.forEach.call(document.querySelectorAll('[data-raw]'), function (b) {
    b.onclick = function () { $('raw').value = samples[b.dataset.raw]; };
  });

  // unescape turns \xNN, \n, \r, \t and \\ into characters; the result is
  // one byte per character for printRaw.
  function unescape(s) {
    return s.replace(/\\(x[0-9a-fA-F]{2}|[nrt\\])/g, function (_, e) {
      return e[0] === 'x' ? String.fromCharCode(parseInt(e.slice(1), 16)) : { n: '\n', r: '\r', t: '\t', '\\': '\\' }[e];
    });
  }
  function hex(s) {
    return Array.prototype.map.call(s, function (c) { return ('0' + c.charCodeAt(0).toString(16)).slice(-2); }).join(' ');
  }

  $('sendRaw').onclick = function () {
    run('printRaw', function () {
      var bytes = unescape($('raw').value.replace(/\r?\n/g, ''));
      return pos.printRaw(needPrinter(), bytes, { jobName: $('rawJob').value || undefined });
    });
  };
  Array.prototype.forEach.call(document.querySelectorAll('[data-drawer]'), function (b) {
    b.onclick = function () {
      run('open drawer', function () {
        return pos.printRaw(needPrinter(), unescape(b.dataset.drawer), { jobName: 'cash drawer' });
      });
    };
  });

  // --- status -------------------------------------------------------------

  $('watch').onclick = function () { run('printers.watch', function () { return pos.printers.watch(); }); };
  $('unwatch').onclick = function () { run('printers.unwatch', function () { return pos.printers.unwatch(); }); };
  $('status').onclick = function () { run('printers.status', function () { return pos.printers.status(needPrinter()); }); };
  $('cancel').onclick = function () {
    run('printers.cancel', function () {
      if (!num('jobId')) throw new Error('enter a job id, from a JOB event');
      return pos.printers.cancel(needPrinter(), num('jobId'));
    });
  };
  $('cancelAll').onclick = function () {
    if (confirm('Cancel every job of ' + (printer || 'the printer') + '?')) {
      run('printers.cancel', function () { return pos.printers.cancel(needPrinter()); });
    }
  };

  // --- serial ports -------------------------------------------------------

  function listPorts() {
    return run('serial.list', function () {
      return pos.serial.list().then(function (ports) {
        var sel = $('port'), cur = sel.value;
        sel.textContent = '';
        ports.forEach(function (p) { sel.add(new Option(p, p, false, p === cur)); });
        return ports;
      });
    });
  }
  $('ports').onclick = listPorts;

  function port() {
    if (!$('port').value) throw new Error('no serial port selected');
    return $('port').value;
  }

  $('open').onclick = function () {
    run('serial.open', function () {
      return pos.serial.open(port(), {
        baudRate: Number($('baud').value),
        dataBits: Number($('dataBits').value),
        stopBits: Number($('stopBits').value),
        parity: $('parity').value,
        flowControl: $('flow').value,
        encoding: $('encoding').value || undefined
      });
    });
  };
  $('close').onclick = function () { run('serial.close', function () { return pos.serial.close(port()); }); };
  $('send').onclick = function () {
    run('serial.write', function () {
      var eol = unescape($('eol').value);
      if ($('hex').checked) {
        var digits = $('serialData').value.replace(/[^0-9a-fA-F]/g, '');
        if (digits.length % 2) throw new Error('hex needs two digits per byte');
        var bytes = (digits.match(/../g) || []).map(function (h) { return parseInt(h, 16); });
        for (var i = 0; i < eol.length; i++) bytes.push(eol.charCodeAt(i));
        return pos.serial.write(port(), new Uint8Array(bytes));
      }
      return pos.serial.write(port(), $('serialData').value + eol);
    });
  };

  drawReceipt();
  $('connect').onclick();
})();
