//go:build !windows

package main

import "fmt"

func readSystemClipboard() (string, []string, func(), error) {
	return "", nil, nil, fmt.Errorf("clipboard paste via CLI is currently supported on Windows; pipe stdin with 'shelf note -' instead")
}
