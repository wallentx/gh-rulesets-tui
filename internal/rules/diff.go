package rules

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"

	"github.com/aymanbagabas/go-udiff"
)

// Equal compares writable policies using the same ordering rules as Diff.
func Equal(before, after json.RawMessage) bool {
	return bytes.Equal(before, after) || canonical(before) == canonical(after)
}

// Diff compares two writable policies with three context lines per change.
// A nil before value shows the full draft as additions.
func Diff(before, after json.RawMessage) []string {
	left, right := canonical(before), canonical(after)
	if left == right {
		return nil
	}
	diff, err := udiff.ToUnifiedDiff("", "", left, udiff.Lines(left, right), 3)
	if err != nil {
		// A review must never hide changes if line matching fails.
		var lines []string
		for line := range strings.Lines(left) {
			lines = append(lines, "- "+strings.TrimSuffix(line, "\n"))
		}
		for line := range strings.Lines(right) {
			lines = append(lines, "+ "+strings.TrimSuffix(line, "\n"))
		}
		return lines
	}
	var lines []string
	for i, hunk := range diff.Hunks {
		if i > 0 {
			lines = append(lines, "  ⋯")
		}
		for _, line := range hunk.Lines {
			prefix := "  "
			switch line.Kind {
			case udiff.Delete:
				prefix = "- "
			case udiff.Insert:
				prefix = "+ "
			}
			lines = append(lines, prefix+strings.TrimSuffix(line.Content, "\n"))
		}
	}
	return lines
}

func canonical(data json.RawMessage) string {
	if len(data) == 0 {
		return ""
	}
	policy, err := decode(data)
	if err != nil {
		return string(data) + "\n"
	}
	// Rule and bypass order do not affect enforcement. Leave nested parameter
	// arrays untouched, as their order may have meaning.
	for _, key := range []string{"rules", "bypass_actors"} {
		items, ok := policy[key].([]any)
		if !ok || len(items) < 2 {
			continue
		}
		encoded := make([]json.RawMessage, len(items))
		for i, item := range items {
			encoded[i], _ = json.Marshal(item)
		}
		slices.SortFunc(encoded, func(a, b json.RawMessage) int { return bytes.Compare(a, b) })
		policy[key] = encoded
	}
	formatted, _ := json.MarshalIndent(policy, "", "  ")
	return string(formatted) + "\n"
}
