//go:build linux

package main

import (
	"bufio"
	"fmt"
	"net/url"
	"os/exec"
	"strings"
)

func readSystemClipboard() (string, []string, func(), error) {
	if paths := clipFiles(); len(paths) > 0 {
		return "file", paths, nil, nil
	}
	if text, ok := clipText(); ok {
		return "text", []string{text}, nil, nil
	}
	return "", nil, nil, fmt.Errorf("clipboard is empty (install wl-clipboard or xclip)")
}

func clipText() (string, bool) {
	for _, cmd := range [][]string{
		{"wl-paste", "--no-newline", "--type", "text/plain"},
		{"xclip", "-o", "-selection", "clipboard", "-t", "text/plain"},
	} {
		if _, err := exec.LookPath(cmd[0]); err != nil {
			continue
		}
		out, err := exec.Command(cmd[0], cmd[1:]...).Output()
		if err == nil && strings.TrimSpace(string(out)) != "" {
			return string(out), true
		}
	}
	return "", false
}

func clipFiles() []string {
	for _, cmd := range [][]string{
		{"wl-paste", "--no-newline", "--type", "text/uri-list"},
		{"xclip", "-o", "-selection", "clipboard", "-t", "text/uri-list"},
	} {
		if _, err := exec.LookPath(cmd[0]); err != nil {
			continue
		}
		out, err := exec.Command(cmd[0], cmd[1:]...).Output()
		if err != nil {
			continue
		}
		if paths := parseClipURIList(string(out)); len(paths) > 0 {
			return paths
		}
	}
	return nil
}

func parseClipURIList(raw string) []string {
	var out []string
	sc := bufio.NewScanner(strings.NewReader(raw))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "file://") {
			if u, err := url.Parse(line); err == nil && u.Path != "" {
				out = append(out, u.Path)
			}
			continue
		}
		if strings.HasPrefix(line, "/") {
			out = append(out, line)
		}
	}
	return out
}
