package main

import (
	"bufio"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/presentation"
)

func TestDemoArgumentsBeforeRegistration(t *testing.T) {
	isolatePresentation(t)
	for _, flag := range []string{"-h", "--help"} {
		var out strings.Builder
		if err := demo([]string{flag}, &out); err != nil || !strings.Contains(out.String(), "doct demo [--json]") {
			t.Fatalf("demo %s: %v, %q", flag, err, out.String())
		}
	}
	// Fail an unexpected handoff instead of leaving a listener running.
	reader, writer := io.Pipe()
	reader.Close()
	defer writer.Close()
	for _, args := range [][]string{
		{""}, {"-"}, {"private.md"}, {"\xff"}, {"--json=false"}, {"--json", "--json"},
		{"--help", "--json"}, {"--json", "-h"}, {"--wait"}, {"--temporary"},
		{"--asset=private.svg"}, {"--addr", "127.0.0.1:0"}, {"--title", "private"},
	} {
		var out strings.Builder
		err := demo(args, io.MultiWriter(&out, writer))
		if err == nil || strings.Contains(err.Error(), "private") || out.Len() != 0 {
			t.Errorf("demo %q: expected rejection without disclosing inputs, got %v, %q", args, err, out.String())
		}
	}
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(config); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("help or invalid arguments touched the configuration directory: %v", err)
	}
}

func TestDemoFailedHandoffReleasesReviewWithoutChangingResume(t *testing.T) {
	isolatePresentation(t)
	// Capture everything before failing the readiness flush, including the
	// cleanup commands. The published sample must remain available by ID.
	reader, writer := io.Pipe()
	reader.Close()
	defer writer.Close()
	var out strings.Builder
	failedOutput := func() io.Writer { return bufio.NewWriterSize(io.MultiWriter(&out, writer), 64<<10) }
	if err := demo(nil, failedOutput()); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("expected a failed demo flush, got %v", err)
	}
	records, err := presentation.List()
	if err != nil || len(records) != 1 {
		t.Fatalf("expected one retained sample, got %+v, %v", records, err)
	}
	r := records[0]
	source, err := os.ReadFile(r.Path)
	if err != nil || !strings.HasPrefix(string(source), "# Try doct\n\nRetry failed jobs after 30 seconds.\n") || strings.Count(string(source), "30 seconds") != 1 {
		t.Fatalf("expected one unambiguous practice selection, got %q, %v", source, err)
	}
	if !strings.Contains(out.String(), "doct archive "+r.ReviewID+"\ndoct cleanup "+r.ReviewID+"\n") {
		t.Fatalf("missing sample-specific cleanup instructions: %q", out.String())
	}
	out.Reset()
	if err := present([]string{"resume", r.ReviewID}, nil, failedOutput()); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("failed demo handoff blocked resume: %v", err)
	}
	if !strings.Contains(out.String(), "Review: "+r.ReviewID+"\n") || strings.Contains(out.String(), "30 seconds") || strings.Contains(out.String(), "doct cleanup") {
		t.Fatalf("expected an ordinary resume, got %q", out.String())
	}
}
