package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/server"
	"github.com/astrojerms/doct/internal/session"
)

func serve(args []string, stdout io.Writer) error {
	usage := errors.New("usage: doct serve PATH [--addr 127.0.0.1:7331]")
	if len(args) == 0 || args[0] == "" || strings.HasPrefix(args[0], "-") || !utf8.ValidString(args[0]) || session.Remote(args[0]) {
		return usage
	}
	var addr string
	if len(args) > 1 {
		switch {
		case len(args) == 3 && args[1] == "--addr":
			addr = args[2]
		case len(args) == 2 && strings.HasPrefix(args[1], "--addr="):
			addr = strings.TrimPrefix(args[1], "--addr=")
		}
		if addr == "" || !utf8.ValidString(addr) {
			return usage
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var writeErr error
	err := server.Serve(ctx, args[0], addr, func(baseURL string) {
		_, writeErr = fmt.Fprintln(stdout, baseURL)
		if writeErr != nil {
			stop()
		}
	})
	if writeErr != nil {
		return writeErr
	}
	return err
}
