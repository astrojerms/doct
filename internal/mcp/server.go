// Package mcp exposes a fixed review or scoped workspace over MCP stdio.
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

	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/portable"
	"github.com/astrojerms/doct/internal/presentation"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/workspace"
)

const maxLine = 8 << 20

type server struct {
	workspace *workspace.Client
	lease     *presentation.Lease
	path      string
	access    review.Access
	directory os.FileInfo
	images    asset.Set
	token     string
	instance  string
	grant     string
	tools     []tool
	legacy    phase
	nextCall  time.Time
}

// Run serves newline-delimited JSON-RPC until EOF. Calls run serially. Neither
// client metadata nor tool arguments select the file, identity or permissions.
func Run(ctx context.Context, path, identity, role string, in io.Reader, out io.Writer, assets ...string) error {
	return new(server).run(ctx, path, identity, role, in, out, assets)
}

func (s *server) run(ctx context.Context, path, identity, role string, in io.Reader, out io.Writer, assets []string) error {
	if !review.ValidHandle(identity) {
		return errors.New("mcp requires a valid --as handle")
	}
	if role == "" {
		// An empty review.Access role would grant trusted path controls.
		role = "reader"
	}
	s.access = review.Access{Name: identity, Role: role}
	if session.Remote(path) {
		if len(assets) != 0 {
			return errors.New("remote mcp cannot grant local images")
		}
		scheme, _, _ := strings.Cut(path, "://")
		if !strings.EqualFold(scheme, "https") {
			return errors.New("remote mcp requires HTTPS")
		}
		if !session.ValidAgentRole(role) {
			return errors.New("remote mcp requires role reader, commenter or proposer")
		}
		s.path, s.access.Agent = path, true
		s.token = os.Getenv("DOCT_TOKEN")
		if s.token == "" {
			return errors.New("remote mcp requires DOCT_ORIGIN and DOCT_TOKEN for an HTTPS agent")
		}
		if _, err := s.refresh(ctx); err != nil {
			return err
		}
	} else {
		tools, err := toolsFor(role)
		if err != nil {
			return err
		}
		s.tools, s.access.SourceWrite = tools, role == "editor"
		if s.lease != nil {
			if len(assets) != 0 {
				if err := s.lease.BindImages(assets...); err != nil {
					return err
				}
			}
			s.path, s.access.DocumentID = s.lease.Path, s.lease.DocumentID
			s.access.Active = func() bool { return ctx.Err() == nil }
			s.addPresentationTools()
		} else if err := s.bind(path); err != nil {
			return err
		} else if len(assets) != 0 {
			// Check the original path, not the resolved label: image grants
			// must not follow symlinks even in the document's parent path.
			s.images, err = portable.Images(path, assets)
			if err != nil {
				return err
			}
			if err := s.checkFile(); err != nil {
				return err
			}
		}
	}
	return s.serve(ctx, in, out)
}

func (s *server) serve(ctx context.Context, in io.Reader, out io.Writer) error {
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

// Check every discovery and invocation against the live grant. Bind on the
// first successful read; never retain review contents or switch instances.
func (s *server) refresh(ctx context.Context) (*session.View, error) {
	if err := s.throttle(ctx); err != nil {
		return nil, err
	}
	if os.Getenv("DOCT_TOKEN") != s.token {
		return nil, session.ErrAccess
	}
	v, err := session.Read(ctx, s.path)
	if err != nil {
		return nil, err
	}
	if err := s.bindAgent(&v); err != nil {
		return nil, err
	}
	return &v, nil
}

// The session client has authenticated the snapshot. It may still be a valid
// human login, another agent or another review at the same trusted origin.
func (s *server) bindAgent(v *session.View) error {
	if v.Actor == nil || !v.Actor.Agent || v.Actor.Name != s.access.Name || v.Instance == "" || v.DocumentID == "" {
		return errors.New("remote mcp requires a matching --as agent on an initialized review")
	}
	if s.instance == "" {
		s.instance, s.access.DocumentID = v.Instance, v.DocumentID
	} else if s.instance != v.Instance || s.access.DocumentID != v.DocumentID {
		return session.ErrAccess
	}
	if s.grant != v.Actor.Role {
		s.grant = v.Actor.Role
		s.tools = agentTools(s.access, s.grant)
	}
	return nil
}

func localPath(path string) bool {
	u, err := url.Parse(path)
	return path != "" && !strings.Contains(path, "://") && !strings.HasPrefix(filepath.ToSlash(path), "//") &&
		(err != nil || u.Scheme == "" || filepath.VolumeName(path) != "")
}

func (s *server) bind(path string) error {
	if !localPath(path) {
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
	var err error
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
func (s *server) throttle(ctx context.Context) error {
	if delay := time.Until(s.nextCall); delay > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
	s.nextCall = time.Now().Add(time.Second / 100)
	return nil
}
