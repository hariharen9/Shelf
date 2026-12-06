//go:build darwin

package main

import (
	"fmt"
	"os/exec"
	"strings"
)

func readSystemClipboard() (string, []string, func(), error) {
	out, err := exec.Command("pbpaste").Output()
	if err != nil {
		return "", nil, nil, err
	}
	text := string(out)
	if strings.TrimSpace(text) == "" {
		return "", nil, nil, fmt.Errorf("clipboard is empty")
	}
	return "text", []string{text}, nil, nil
}
