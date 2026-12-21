package tui

import (
	"runtime"
	"slices"
	"testing"
)

func TestParseEditor(t *testing.T) {
	command := `'/opt/My Editor/edit' --wait --profile "work laptop"`
	want := []string{"/opt/My Editor/edit", "--wait", "--profile", "work laptop"}
	if runtime.GOOS == "windows" {
		command = `  "C:\Program Files\Editor\edit.exe" --wait --profile "C:\My Profiles\work"`
		want = []string{`C:\Program Files\Editor\edit.exe`, "--wait", "--profile", `C:\My Profiles\work`}
	}
	got, err := parseEditor(command)
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("parseEditor(%q) = %q, %v, want %q", command, got, err, want)
	}
}
