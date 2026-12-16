# Connecting from the browser

## Which pages may connect

pos4win only accepts:

- connections to `localhost`, `127.0.0.1` or `::1` from the computer itself;
- pages served over `https://`, or from the computer itself
  (`http://localhost`, `http://127.0.0.1`).

Plain `http://` sites from other hosts, `file://` pages and sandboxed
iframes are refused. To allow plain `http://` sites, set
`allowInsecureOrigins` in the [settings](deployment.md#settings).

## Pairing

The first site that connects is paired with the tray and remembered. Other
sites are refused after that, with this message from `connect()`:

> pos4win is paired with another site; reset pairing from the pos4win tray
> menu to use https://other.example

A POS terminal runs one web application, so this needs no setup, and a site
a cashier happens to visit cannot print. To move a terminal to another site,
choose "Reset pairing" in the tray menu: the next site that connects is
paired. `maxPinnedOrigins` in the [settings](deployment.md#settings) pairs
more than one site, or turns pairing off with 0.

Only the page's origin counts: `https://shop.example` and
`https://www.shop.example` are different sites. Pages served by the tray
itself, such as the [example page](getting-started.md#try-it-on-the-example-page),
connect without pairing.

## The browser's local network prompt

Chrome 147 and later, Edge and other Chromium browsers, and Firefox ask the
user before a public website may connect to programs on the computer (Local
Network Access):

> shop.example wants to access other apps and services on this device

Choose "Allow". The browser remembers it for that site. Dismissing the
prompt three times counts as blocking it; the site's permissions (the icon
left of the address) can undo that. Until it is allowed, `connect()` fails
with "pos4win is not running on this computer", so mention the prompt in
your error message:

```js
pos4win.connect().catch(e => {
  alert(e.message + "\nIf the browser asked to access apps on this device, choose Allow.");
});
```

On managed computers an administrator can allow the site for everyone, so
nobody sees the prompt:

- Chrome and Edge: the `LocalNetworkAccessAllowedForUrls` policy, for example
  `["https://shop.example"]`.
- Firefox: the `LocalNetworkAccess` policy.

## iframes

A page inside an iframe of another site needs the permission from the
embedding page:

```html
<iframe src="https://pos.shop.example" allow="loopback-network"></iframe>
```

Pairing uses the origin of the page that connects, which is the iframe's.

## Another port

pos4win listens on port 19100. If something else uses that port, set `port`
in the [settings](deployment.md#settings) and tell the loader:

```html
<script src="/js/pos4win-loader.js" data-port="19200"></script>
```

or `pos4win.connect({ port: 19200 })` when you load `pos4win.js` some other
way.

## Programs

Programs that are not browsers (they send no `Origin` header) may connect
too, without pairing: they already run as the user. See the wire protocol in
the [API reference](API.md#wire-protocol).
