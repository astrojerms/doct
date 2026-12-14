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

	"github.com/astrojerms/doct/internal/preferences"
	"github.com/astrojerms/doct/internal/server"
	"github.com/astrojerms/doct/internal/session"
)

func serve(args []string, stdout io.Writer) error {
	usage := errors.New("usage: doct serve PATH [--addr HOST:PORT] [--access FILE --cert CERT --key KEY]")
	if len(args) == 0 || args[0] == "" || strings.HasPrefix(args[0], "-") || !utf8.ValidString(args[0]) || session.Remote(args[0]) {
		return usage
	}
	var config server.Config
	flags := map[string]*string{
		"--addr": &config.Addr, "--access": &config.Access,
		"--cert": &config.Cert, "--key": &config.Key,
	}
	for i := 1; i < len(args); i++ {
		flag, value, inline := strings.Cut(args[i], "=")
		dst := flags[flag]
		if dst == nil || *dst != "" {
			return usage
		}
		if !inline {
			i++
			if i == len(args) || strings.HasPrefix(args[i], "-") {
				return usage
			}
			value = args[i]
		}
		if value == "" || !utf8.ValidString(value) {
			return usage
		}
		*dst = value
	}

	if config.Addr == "" {
		settings, err := preferences.Load()
		if err != nil {
			return err
		}
		if settings.Addr != nil {
			config.Addr = *settings.Addr
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var writeErr error
	err := server.Serve(ctx, args[0], config, func(baseURL string) {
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
