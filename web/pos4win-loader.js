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
        reject(new Error('pos4win is not running on this computer'));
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
    // load loads the client without connecting; it rejects when the tray
    // is not running.
    load: load,
    toBase64: function (img) {
      return load().then(function (client) { return client.toBase64(img); });
    }
  });
  root.pos4win = loader;
})(window);
