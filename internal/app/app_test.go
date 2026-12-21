package app

import (
	"bytes"
	"errors"
	"flag"
	"strings"
	"testing"
)

func TestRunFlags(t *testing.T) {
	for _, tc := range []struct {
		args     []string
		contains string
		fails    bool
	}{
		{[]string{"--version"}, "gh-rulesets-tui " + version, false},
		{[]string{"--help"}, "--enterprise", false},
		{[]string{"-R", "missing-owner"}, "owner/name", true},
		{[]string{"--enterprise", "org/slug"}, "slug", true},
		{[]string{"--org", "org", "--repo", "org/repo"}, "choose one", true},
		{[]string{"--demo", "unexpected"}, "unexpected argument", true},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			var out bytes.Buffer
			err := run(tc.args, &out)
			if err != nil && !errors.Is(err, flag.ErrHelp) {
				if !tc.fails || !strings.Contains(err.Error(), tc.contains) {
					t.Fatal(err)
				}
			} else if tc.fails || !strings.Contains(out.String(), tc.contains) {
				t.Fatal(out.String())
			}
		})
	}
}
