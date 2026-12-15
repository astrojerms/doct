package main

import "testing"

func TestPresentationMCPRejectAmbiguousLaunch(t *testing.T) {
	const id = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	for _, args := range [][]string{
		{"mcp", "plan.md", "--as", "bot", "--review"},
		{"mcp", "plan.md", "--as", "bot", "--review="},
		{"mcp", "plan.md", "--as", "bot", "--review=" + id, "--review", id},
		{"mcp", "plan.md", "--review", id},
		{"mcp", "plan.md", "--as", "bot", "--review", id, "--json"},
		{"threads", "plan.md", "--review", id},
	} {
		c := newCommand(args[0])
		if err := c.parse(args[1:]); err == nil {
			t.Fatalf("accepted %q", args)
		}
	}
}
