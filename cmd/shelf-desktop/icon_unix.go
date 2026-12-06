//go:build darwin || linux

package main

import _ "embed"

//go:embed icon64.png
var trayIconPNG []byte

func shelfIconPNG() []byte { return trayIconPNG }
