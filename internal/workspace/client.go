// Package workspace binds CLI, terminal and tool operations to an explicit
// project or session root. Display labels are never used as file arguments.
package workspace

import (
	"context"
	"errors"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/astrojerms/doct/internal/catalog"
	"github.com/astrojerms/doct/internal/project"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

type Client struct {
	project *project.Project
	remote  *session.WorkspaceRemote
	allow   []string
	launch  review.Access

	// An event can pin the instance before any response establishes the
	// login. Even an open session needs a complete response before writes.
	mu          sync.Mutex
	instance    string
	actor       session.Actor
	actorPinned bool
	revoked     bool
}

// ValidRoot distinguishes local root arguments from session URLs and URL-like
// input. The project layer verifies the actual directory and configuration.
func ValidRoot(target string) bool {
	u, err := url.Parse(target)
	return target != "" && !strings.Contains(target, "://") && !strings.HasPrefix(filepath.ToSlash(target), "//") &&
		(err != nil || u.Scheme == "" || filepath.VolumeName(target) != "")
}

func Open(target string) (*Client, error) {
	if session.Remote(target) {
		remote, err := session.ConnectWorkspace(target)
		if err != nil {
			return nil, err
		}
		return &Client{remote: remote}, nil
	}
	if !ValidRoot(target) {
		return nil, errors.New("expected a local workspace root or session origin")
	}
	p, err := project.Open(target)
	if err != nil {
		return nil, err
	}
	return &Client{project: p}, nil
}

// OpenMCP takes only trusted launch settings. The initial list query verifies
// that the selected account actually has a readable review before serving.
func OpenMCP(target, identity, role string, allow []string) (*Client, error) {
	if len(identity) > catalog.MaxFieldBytes || !review.ValidHandle(identity) {
		return nil, errors.New("workspace mcp requires a valid --as handle")
	}
	if len(allow) == 0 || (catalog.Query{Op: "list", Allow: allow}).Validate() != nil {
		return nil, errors.New("workspace mcp requires --allow with distinct document IDs")
	}
	if role == "" {
		role = "reader"
	}
	access := review.Access{Name: identity, Role: role, Agent: session.Remote(target)}
	if access.Agent {
		if !session.ValidAgentRole(role) {
			return nil, errors.New("remote mcp requires role reader, commenter or proposer")
		}
	} else {
		if role != "reader" && role != "commenter" && role != "editor" {
			return nil, errors.New("local mcp requires role reader, commenter or editor")
		}
		access.SourceWrite = role == "editor"
	}
	c, err := Open(target)
	if err != nil {
		return nil, err
	}
	if c.Remote() && !c.remote.Protected() {
		return nil, errors.New("remote mcp requires DOCT_ORIGIN and DOCT_TOKEN for an HTTPS agent")
	}
	c.allow, c.launch = slices.Clone(allow), access
	return c, nil
}

func (c *Client) Remote() bool { return c.remote != nil }

// Close releases the workspace after all callers and watches have stopped.
func (c *Client) Close() error {
	if c.project != nil {
		return c.project.Close()
	}
	c.mu.Lock()
	c.revoked = true
	c.mu.Unlock()
	return nil
}

func (c *Client) permits(id string) bool {
	return c.allow == nil || slices.Contains(c.allow, id)
}

func (c *Client) active(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.revoked {
		return session.ErrAccess
	}
	return nil
}

// checkLive serializes the pin and revocation, not the requests. Check again
// on return so that a late success cannot undo another call's authorization
// failure. An unavailable document does not revoke the entire workspace.
// Events carry no actor (nil); an open login has a verified zero Actor.
func (c *Client) checkLive(ctx context.Context, err error, instance string, actor *session.Actor) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.revoked {
		return session.ErrAccess
	}
	if err != nil {
		if errors.Is(err, session.ErrDocumentUnavailable) {
			return catalog.ErrUnavailable
		}
		if errors.Is(err, session.ErrAccess) {
			c.revoked = true
		}
		return err
	}
	if instance == "" || c.instance != "" && c.instance != instance ||
		actor != nil && c.actorPinned && c.actor != *actor {
		c.revoked = true
		return session.ErrAccess
	}
	if c.instance == "" {
		c.instance = instance
	}
	if actor != nil && !c.actorPinned {
		c.actor, c.actorPinned = *actor, true
	}
	return nil
}

// An agent has no workspace-wide role. Check its grant on each document,
// clip the displayed capability to the launch ceiling and compare only the
// authenticated identity across documents. Human roles are login-wide.
func (c *Client) identity(a *session.Actor, aggregate bool) (session.Actor, error) {
	if a == nil {
		if c.remote.Protected() {
			return session.Actor{}, session.ErrAccess
		}
		return session.Actor{}, nil
	}
	if !c.remote.Protected() || len(a.Name) > catalog.MaxFieldBytes || c.launch.Agent && (!a.Agent || a.Name != c.launch.Name) {
		return session.Actor{}, session.ErrAccess
	}
	if aggregate && a.Agent {
		if !review.ValidHandle(a.Name) || a.Role != "" || a.SourceWrite {
			return session.Actor{}, session.ErrAccess
		}
	} else if !session.ValidActor(*a) {
		return session.Actor{}, session.ErrAccess
	}
	identity := *a
	if a.Agent {
		identity.Role = ""
		if !aggregate && c.launch.Agent && (c.launch.Role == "reader" || a.Role == "proposer") {
			a.Role = c.launch.Role
		}
	}
	return identity, nil
}
