//go:build !production

package main

import "embed"

// Unit tests can run from a clean checkout without downloading FFmpeg.
const fallbackVersion = "0.0"

var bundled = fallbackVersion
var tools embed.FS
