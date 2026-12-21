//go:build !windows

package tui

import "github.com/mattn/go-shellwords"

func parseEditor(command string) ([]string, error) {
	return shellwords.Parse(command)
}
