package main

import (
	"bytes"
	"os"
	"testing"
)

func TestPortableRejectsAmbiguousOptions(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("p.md", []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"pack"}, {"unpack"}, {"pack", "p.md"}, {"pack", "p.md", "-o"}, {"pack", "p.md", "-o", "--with-discussions"},
		{"pack", "p.md", "-o", "a", "-o", "b"}, {"pack", "p.md", "-o", "a", "--asset="}, {"pack", "p.md", "-o", "a", "--asset", "--with-discussions"},
		{"pack", "p.md", "-o", "a", "--with-discussions=false"}, {"pack", "p.md", "-o", "a", "--with-discussions", "--with-discussions"},
		{"pack", "p.md", "-o", "bad\xff"}, {"pack", "p.md", "-o", "a", "--json"}, {"unpack", "p.md", "-o", "a", "--asset", "b"}, {"unpack", "p.md", "-o", "a", "--with-discussions"},
	} {
		var out bytes.Buffer
		if err := portableCommand(args, &out); err == nil || out.Len() != 0 {
			t.Errorf("%q produced %q, %v", args, out.String(), err)
		}
	}
	if files, err := os.ReadDir("."); err != nil || len(files) != 1 || files[0].Name() != "p.md" {
		t.Fatalf("invalid invocation left output: %v (%v)", files, err)
	}
}
