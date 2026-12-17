/*
 * pos4win-loader.js: host this small file with your application. It loads
 * the client from the pos4win tray on this computer, so a tray update also
 * updates the client.
 *
 *   <script src="/js/pos4win-loader.js"></script>
 *   const pos = await pos4win.connect();
 *
 * The port defaults to 19100; set data-port on this script tag to change it.
 */
(function (root) {
  'use strict';

  var tag = document.currentScript;
  var port = Number(tag && tag.getAttribute('data-port')) || 19100;
  var loading = null;

  function fail(message, code) {
    var e = new Error(message);
    e.name = 'Pos4winError';
    e.code = code;
    return e;
  }

  // accessState asks the browser whether this page may reach programs on
  // this computer (Local Network Access): granted, denied, prompt or
  // unknown when the browser does not say.
  function accessState() {
    var perms = root.navigator && root.navigator.permissions;
    if (!perms || !perms.query) return Promise.resolve('unknown');
    return perms.query({ name: 'loopback-network' })
      .catch(function () { return perms.query({ name: 'local-network-access' }); })
      .then(function (s) { return s.state; }, function () { return 'unknown'; });
  }

  // loadError tells a tray that is not running apart from a browser that
  // blocks the page from reaching it.
  function loadError() {
    // Pages on this computer need no permission to reach it.
    var host = root.location && root.location.hostname;
    if (host === 'localhost' || host === '127.0.0.1' || host === '[::1]') {
      return Promise.resolve(fail('pos4win is not running on this computer', 'not-running'));
    }
    return accessState().then(function (state) {
      if (state === 'denied') {
        return fail('the browser blocks this site from reaching pos4win; allow access to ' +
          'apps on this device in the site settings, left of the address', 'blocked');
      }
      if (state === 'prompt') {
        return fail('the browser has not allowed this site to reach pos4win; choose Allow ' +
          'when it asks to access apps on this device', 'blocked');
      }
      return fail('pos4win is not running on this computer', 'not-running');
    });
  }

  function load() {
    if (loading) return loading;
    loading = new Promise(function (resolve, reject) {
      var s = document.createElement('script');
      s.src = 'http://localhost:' + port + '/pos4win.js?t=' + Date.now();
      s.onload = function () {
        if (root.pos4winClient) resolve(root.pos4winClient);
        else reject(new Error('pos4win did not load'));
      };
      s.onerror = function () {
        loading = null; // try again on the next call
        loadError().then(reject);
      };
      document.head.appendChild(s);
    });
    return loading;
  }

  var loader = Object.freeze({
    loader: true,
    // connect loads the client from the tray, then connects.
    connect: function (options) {
      return load().then(function (client) {
        return client.connect(Object.assign({ port: port }, options));
      });
    },
    // load loads the client without connecting; it rejects with code
    // not-running or blocked when it cannot reach the tray.
    load: load,
    toBase64: function (img) {
      return load().then(function (client) { return client.toBase64(img); });
    }
  });
  root.pos4win = loader;
})(window);
