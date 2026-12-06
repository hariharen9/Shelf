//go:build !windows && !darwin && !linux

package main

import "fmt"

func readSystemClipboard() (string, []string, func(), error) {
	return "", nil, nil, fmt.Errorf("clipboard paste is not supported on this platform; pipe stdin with 'shelf note -' instead")
}
