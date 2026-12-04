// Package web embeds Shelf's HTML UI pages.
package web

import _ "embed"

//go:embed index.html
var IndexHTML string

//go:embed login.html
var LoginHTML string

//go:embed icon.png
var IconPNG []byte
