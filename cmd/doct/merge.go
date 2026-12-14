package main

import (
	"errors"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

func mergeCommand(args []string, _ io.Writer) error {
	if len(args) != 4 {
		return errors.New("usage: doct merge BASE OURS THEIRS")
	}
	for _, path := range args[1:] {
		if path == "" || strings.HasPrefix(path, "-") || !utf8.ValidString(path) || session.Remote(path) {
			return errors.New("doct merge requires three local sidecar paths: BASE OURS THEIRS")
		}
	}
	return review.Merge(args[1], args[2], args[3])
}
