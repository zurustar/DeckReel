//go:build production

package main

import "embed"

//go:embed work/bin/version.txt
var bundled string

//go:embed work/bin/*.exe
var tools embed.FS
