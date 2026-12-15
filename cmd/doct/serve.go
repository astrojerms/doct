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

var errServeUsage = errors.New("usage: doct serve PATH [--asset RELATIVE ...] [--addr HOST:PORT] [--access FILE --cert CERT --key KEY]")

func serve(target string, args []string, workspace bool, stdout io.Writer) error {
	usage, start := errServeUsage, server.Serve
	if workspace {
		usage = errors.New("usage: doct workspace ROOT serve [--addr HOST:PORT] [--access FILE --cert CERT --key KEY]")
		start = server.ServeWorkspace
	}
	if target == "" || strings.HasPrefix(target, "-") || !utf8.ValidString(target) || session.Remote(target) {
		return usage
	}
	var config server.Config
	flags := map[string]*string{
		"--addr": &config.Addr, "--access": &config.Access,
		"--cert": &config.Cert, "--key": &config.Key,
	}
	for len(args) > 0 {
		flag, value, inline := strings.Cut(args[0], "=")
		value, args = pathValue(value, inline, args[1:])
		if value == "" || !utf8.ValidString(value) {
			return usage
		}
		if flag == "--asset" && !workspace {
			config.Assets = append(config.Assets, value)
			continue
		}
		dst := flags[flag]
		if dst == nil || *dst != "" {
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
	err := start(ctx, target, config, func(baseURL string) {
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
