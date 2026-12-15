package server

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"index/suffixarray"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/astrojerms/doct/internal/project"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/strictjson"
)

type grant struct {
	DocumentID string `json:"document_id"`
	Role       string `json:"role"`
}

type accessConfig struct {
	Users []struct {
		Name        string   `json:"name"`
		Role        string   `json:"role"`
		Token       string   `json:"token"`
		SourceWrite bool     `json:"source_write"`
		Documents   []string `json:"documents"`
	} `json:"users"`
	Agents []struct {
		Name   string  `json:"name"`
		Token  string  `json:"token"`
		Grants []grant `json:"grants"`
	} `json:"agents"`
}

func readAccessFor(path string, workspace *project.Project, publicNames ...string) (*access, error) {
	f, info, err := openPrivate(path, workspace)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if info.Size() <= 0 || info.Size() > maxRequest {
		return nil, errors.New("expected a nonempty access file of at most 1 MiB")
	}
	policy := policyFile{path: path, info: info, buf: make([]byte, info.Size())}
	defer clear(policy.buf)
	if !policy.read(f, workspace) {
		return nil, errors.New("cannot read access file or file changed")
	}
	policy.digest = sha256.Sum256(policy.buf)
	var config accessConfig
	// Decoding errors may include parts of the secret file.
	if strictjson.Decode(policy.buf, &config, nil) != nil || len(config.Users)+len(config.Agents) == 0 {
		return nil, errors.New("invalid access JSON: expected users or agents")
	}
	size := len(config.Users) + len(config.Agents)
	a := &access{
		policy:     policy,
		project:    workspace,
		principals: make(map[[sha256.Size]byte]*principal, size),
		logins:     make(map[string]*principal),
	}
	validID := review.ValidHandle
	if workspace == nil {
		a.document.credentials = []os.FileInfo{info}
	} else {
		validID = project.ValidID
	}
	names := make(map[string]bool, size)
	var labels []byte
	recordLabel := func(s string) {
		if len(s) >= 32 { // shorter than a valid token cannot contain one
			labels = append(labels, s...)
			labels = append(labels, 0)
		}
	}
	if workspace != nil {
		for _, name := range publicNames {
			recordLabel(name)
		}
		for _, doc := range workspace.Documents() {
			recordLabel(doc.Path)
			recordLabel(doc.DocumentID)
		}
	}
	add := func(actor session.Actor, token string, grants map[string]string) error {
		if workspace != nil && len(actor.Name) > session.MaxActorBytes {
			return errors.New("workspace access names cannot exceed 4096 bytes")
		}
		if !session.ValidToken(token) {
			return errors.New("expected a random access token of 32–1024 visible ASCII bytes")
		}
		key := sha256.Sum256([]byte(token))
		name := strings.Map(foldName, actor.Name)
		if a.principals[key] != nil || names[name] {
			return errors.New("access names and tokens must be unique")
		}
		names[name] = true
		recordLabel(actor.Name)
		a.principals[key] = &principal{access: a, actor: &actor, instance: rand.Text(), grants: grants}
		return nil
	}
	for _, u := range config.Users {
		actor := session.Actor{Name: u.Name, Role: u.Role, SourceWrite: u.SourceWrite}
		if !session.ValidActor(actor) {
			return nil, errors.New("invalid user name or role; source_write requires a human editor")
		}
		var grants map[string]string
		if workspace != nil {
			if len(u.Documents) == 0 {
				return nil, errors.New("each workspace user requires a nonempty documents list")
			}
			grants = make(map[string]string, len(u.Documents))
			for _, id := range u.Documents {
				if !project.ValidID(id) || grants[id] != "" {
					return nil, errors.New("expected distinct valid document IDs in user documents")
				}
				recordLabel(id)
				grants[id] = u.Role
			}
		} else if u.Documents != nil {
			return nil, errors.New("user documents require workspace mode")
		}
		if err := add(actor, u.Token, grants); err != nil {
			return nil, err
		}
	}
	for _, agent := range config.Agents {
		if !review.ValidHandle(agent.Name) || len(agent.Grants) == 0 {
			return nil, errors.New("expected a valid agent handle and at least one document grant")
		}
		grants := make(map[string]string, len(agent.Grants))
		for _, g := range agent.Grants {
			if !validID(g.DocumentID) || grants[g.DocumentID] != "" {
				return nil, errors.New("expected distinct document IDs in agent grants")
			}
			recordLabel(g.DocumentID)
			if !session.ValidAgentRole(g.Role) {
				return nil, errors.New("expected agent role reader, commenter or proposer")
			}
			grants[g.DocumentID] = g.Role
		}
		if err := add(session.Actor{Name: agent.Name, Agent: true}, agent.Token, grants); err != nil {
			return nil, err
		}
	}
	// Don't reflect even another account's secret embedded in a public
	// label. Search one index rather than scanning every label per token.
	if len(labels) != 0 {
		index := suffixarray.New(labels)
		exposed := errors.New("access tokens cannot appear in names, document IDs or workspace paths")
		for _, u := range config.Users {
			if len(index.Lookup([]byte(u.Token), 1)) != 0 {
				return nil, exposed
			}
		}
		for _, agent := range config.Agents {
			if len(index.Lookup([]byte(agent.Token), 1)) != 0 {
				return nil, exposed
			}
		}
	}
	return a, nil
}

// Map each Unicode simple case-folding class to its smallest rune.
func foldName(r rune) rune {
	for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
		if next < r {
			return next
		}
	}
	return r
}

// Reopen without following links, verify privacy and compare the contents as
// well as the metadata. Even an atomic replacement with identical bytes or a
// same-size edit with a restored timestamp invalidates the original policy.
type policyFile struct {
	path   string
	info   os.FileInfo
	digest [sha256.Size]byte
	buf    []byte // reused under access.mu, cleared after each read
}

func (p *policyFile) matches(info os.FileInfo) bool {
	return os.SameFile(info, p.info) && info.Mode() == p.info.Mode() &&
		info.Size() == p.info.Size() && info.ModTime().Equal(p.info.ModTime())
}

func (p *policyFile) read(f *os.File, workspace *project.Project) bool {
	if _, err := io.ReadFull(f, p.buf); err != nil {
		return false
	}
	// Catch a rename during the read, while our descriptor still refers to
	// the old file. Do not accept a link to that file either.
	if workspace != nil {
		current, info, err := openPrivate(p.path, workspace)
		if err != nil {
			return false
		}
		current.Close()
		return p.matches(info)
	}
	info, err := os.Lstat(p.path)
	return err == nil && p.matches(info)
}

func (p *policyFile) unchanged(workspace *project.Project) bool {
	f, info, err := openPrivate(p.path, workspace)
	if err != nil {
		return false
	}
	defer f.Close()
	defer clear(p.buf)
	return p.matches(info) && p.read(f, workspace) && sha256.Sum256(p.buf) == p.digest
}

// Editors and explicit acceptance can replace the source by rename. Bind its
// directory and regular filename, not the inode, and reject redirection to a
// credential. The review ID is independently checked against loaded data.
type servedDocument struct {
	path, dir   string
	directory   os.FileInfo
	credentials []os.FileInfo
}

func (d *servedDocument) bind(path string) error {
	d.path = path
	d.dir, _ = filepath.Split(path) // preserve symlink/.. components
	if d.dir == "" {
		d.dir = "."
	}
	var err error
	d.directory, err = os.Stat(d.dir)
	if err != nil || !d.available() {
		return errors.New("cannot bind shared document")
	}
	return nil
}

func (d *servedDocument) available() bool {
	dir, err := os.Stat(d.dir)
	if err != nil || !os.SameFile(dir, d.directory) {
		return false
	}
	doc, err := os.Lstat(d.path)
	if err != nil || !doc.Mode().IsRegular() {
		return false
	}
	for _, info := range d.credentials {
		if os.SameFile(doc, info) {
			return false
		}
	}
	return true
}
