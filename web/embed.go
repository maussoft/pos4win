// Package web embeds the JavaScript client and the example page served by
// the tray.
package web

import "embed"

//go:embed pos4win.js pos4win-loader.js example.html example.js
var FS embed.FS
