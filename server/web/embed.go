// Package web embeds the zero-build static assets for the loopback Web Console.
package web

import "embed"

// Assets contains the embedded HTML, CSS, and ES module files served at 127.0.0.1.
//
//go:embed index.html favicon.svg style.css app.js js/*.js
var Assets embed.FS
