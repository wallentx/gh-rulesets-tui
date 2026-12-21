package tui

import (
	"strings"

	"golang.org/x/sys/windows"
)

func parseEditor(command string) ([]string, error) {
	// CommandLineToArgvW treats leading whitespace as an empty executable.
	return windows.DecomposeCommandLine(strings.TrimSpace(command))
}
