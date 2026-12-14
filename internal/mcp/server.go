// Package mcp exposes one local review to a client over MCP stdio.
package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/astrojerms/doct/internal/review"
)

const maxLine = 8 << 20

type server struct {
	path      string
	access    review.Access
	directory os.FileInfo
	tools     []tool
	legacy    phase
	nextCall  time.Time
}

// Run serves newline-delimited JSON-RPC until EOF. Calls run serially. Neither
// client metadata nor tool arguments select the file, identity or permissions.
func Run(ctx context.Context, path, identity, role string, in io.Reader, out io.Writer) error {
	if !review.ValidHandle(identity) {
		return errors.New("mcp requires a valid --as handle")
	}
	if role == "" {
		// An empty review.Access role would grant trusted path controls.
		role = "reader"
	}
	tools, err := toolsFor(role)
	if err != nil {
		return err
	}
	s := server{access: review.Access{Name: identity, Role: role}, tools: tools}
	if err := s.bind(path); err != nil {
		return err
	}
	scanner := bufio.NewScanner(in)
	scanner.Buffer(nil, maxLine+1)
	enc := json.NewEncoder(out)
	for ctx.Err() == nil && scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return err
		}
		if reply := s.handle(ctx, scanner.Bytes()); reply != nil {
			if err := enc.Encode(reply); err != nil {
				return err
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	return ctx.Err()
}

func (s *server) bind(path string) error {
	u, err := url.Parse(path)
	if path == "" || strings.Contains(path, "://") || strings.HasPrefix(filepath.ToSlash(path), "//") ||
		(err == nil && u.Scheme != "" && filepath.VolumeName(path) == "") {
		return errors.New("mcp requires one local file path, not a URL")
	}
	// Pin the directory as opened by the OS, not the leaf: editors and
	// accept may replace the document by rename.
	dir, file := filepath.Split(path)
	if file == "" {
		return errors.New("mcp requires a regular file")
	}
	if dir == "" {
		dir = "."
	}
	s.directory, err = os.Stat(dir)
	if err != nil {
		return err
	}
	// On Unix, Getwd can preserve links in PWD. Resolve those and the
	// supplied path together: Join or Abs would clean away '..' too early.
	if filepath.Separator == '/' && !filepath.IsAbs(dir) {
		wd, err := os.Getwd()
		if err != nil {
			return err
		}
		dir = wd + "/" + dir
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return err
	}
	s.path = filepath.Join(dir, file)
	return s.checkFile()
}

// As with ordinary local doct operations, this assumes a trusted filesystem,
// not an adversary racing the OS checks and opens. Refuse redirection between calls.
func (s *server) checkFile() error {
	dir, err := os.Stat(filepath.Dir(s.path))
	if err != nil {
		return err
	}
	if !os.SameFile(dir, s.directory) {
		return errors.New("mcp review directory changed")
	}
	info, err := os.Lstat(s.path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("mcp document %q must be a regular file, not a link or special file", s.path)
	}
	return nil
}

// Cap invocation rate without dropping bursts or retrying mutations.
func (s *server) beforeCall(ctx context.Context) error {
	if delay := time.Until(s.nextCall); delay > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
	s.nextCall = time.Now().Add(time.Second / 100)
	return s.checkFile()
}
