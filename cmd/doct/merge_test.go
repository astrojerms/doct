package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestMergeCommandRejectsInvalidPathsAndFlags(t *testing.T) {
	for _, args := range [][]string{
		{"merge"}, {"merge", "base", "ours"}, {"merge", "base", "ours", "theirs", "--json"},
		{"merge", "", "ours", "theirs"}, {"merge", "base", "--help", "theirs"},
		{"merge", "base", "ours", "\xff"}, {"merge", "https://localhost:7331", "ours", "theirs"},
	} {
		var out bytes.Buffer
		err := mergeCommand(args, &out)
		if err == nil || !strings.Contains(err.Error(), "doct merge") || out.Len() != 0 {
			t.Fatalf("args %q: want usage error and empty stdout; got %v, %q", args, err, out.String())
		}
	}
}
