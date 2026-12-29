// Package frontend embeds the files served by the DeckReel webview.
package frontend

import "embed"

//go:embed index.html app.js style.css
var Assets embed.FS
