// Package web embeds the zero-build static assets for the loopback Admin UI.
package web

import "embed"

// Assets contains the embedded HTML, CSS, and JavaScript files served at 127.0.0.1.
//
//go:embed index.html style.css app.js
var Assets embed.FS
