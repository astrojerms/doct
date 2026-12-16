package offline

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/revision"
)

const journalPath = stateDir + "/journal"

var errEvidence = errors.New("cannot verify interrupted sync; restore original files, private evidence and permissions before recovery")

// The journal contains receipts, not discussion data. Even an unpublished
// hub review stays on the hub, inside its private stage. The immutable part
// binds both interlocks; progress can change without replacing either one.
type journal struct {
	Operation                      operationRecord
	Armed, Prepared                bool
	HubSaved, WorkSaved            bool
	Interrupted                    bool
	DiscussionBase                 retained
	Complete                       bool
	FinalHub, FinalWork, FinalBase fileIdentity
}

type operationRecord struct {
	Version   int
	Seal      fileIdentity
	StateDir  string
	Hub, Work endpointRecord
	Base      fileIdentity
	Next      retained
}

type endpointRecord struct {
	Path, ParentID, DocumentID  string
	Source, Review              fileIdentity
	Outgoing, Markdown, Sidecar retained
	MarkdownBirth               int64 `json:",omitempty"`
	History                     revision.SyncHistory
}

// Keep the staged object identity as well as its digest. A later editor
// can save the proposed bytes without ever committing our rename.
type retained struct {
	Name, DirID string
	ID          fileIdentity
	file        *boundfs.File
}

func (r *retained) present() bool { return r.Name != "" }

func (j *journal) markerID(side string) (string, error) {
	h := sha256.New()
	fmt.Fprintf(h, "doct.sync.marker.v1:%s:", side)
	if err := json.NewEncoder(h).Encode(j.Operation); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (j *journal) encode() ([]byte, error) {
	b, err := json.Marshal(j)
	if err != nil || len(b)+checksumSize > maxHeader {
		return nil, errEvidence
	}
	sum := sha256.Sum256(b)
	return hex.AppendEncode(b, sum[:]), nil
}

func (j *journal) decode(b []byte) error {
	if len(b) < checksumSize || len(b) > maxHeader || json.Unmarshal(b[:len(b)-checksumSize], j) != nil {
		return errEvidence
	}
	encoded, err := j.encode()
	if err != nil || !bytes.Equal(b, encoded) || j.Operation.Version != 1 {
		return errEvidence
	}
	return nil
}

func (t *publication) saveJournal() error {
	b, err := t.j.encode()
	if err != nil {
		return err
	}
	stage, err := t.work.Root.Stage(journalPath, b, 0600)
	if err != nil {
		return err
	}
	defer stage.Discard()
	f, err := stage.PublishChecked(t.record, t.check)
	if f.Info != nil {
		t.record = &f
	}
	return err
}

// Stages are all directly under the selected endpoint, including the
// candidate state. Never follow a directory or destination from the journal.
func (r *retained) directory(root *boundfs.Root) (string, error) {
	dir := path.Dir(r.Name)
	if !strings.HasPrefix(dir, ".doct-") || strings.Contains(dir, "/") || r.Name != dir+"/data" {
		return "", errEvidence
	}
	d, id, err := root.OpenDir(dir)
	if err != nil {
		return "", err
	}
	defer d.Close()
	info, err := d.Stat()
	if err != nil || info.Mode() != os.ModeDir|0700 || boundfs.CheckOwner(info) != nil || boundfs.CheckWritableDir(d) != nil {
		return "", errEvidence
	}
	return id, nil
}

func (r *retained) stage(p *pair, data []byte, mode os.FileMode) error {
	stage, err := p.Root.Stage(p.Name, data, mode)
	if err != nil {
		return err
	}
	return r.keep(p, stage, mode)
}

func (r *retained) replacement(p *pair, dst boundfs.File, data []byte) error {
	stage, err := dst.StageReplacement(data)
	if err != nil {
		return err
	}
	return r.keep(p, stage, dst.Info.Mode())
}

func (r *retained) keep(p *pair, stage *boundfs.Stage, mode os.FileMode) error {
	defer stage.Discard()
	var next retained
	f, err := stage.Keep(func(name string) error {
		if stage.Info.Mode() != mode || boundfs.CheckOwner(stage.Info) != nil {
			return errEvidence
		}
		next.Name = name
		id, err := next.directory(p.Root)
		if err != nil {
			return err
		}
		next.DirID = id
		return nil
	})
	if err != nil {
		return err
	}
	next.ID = fileID(f)
	next.file = &f
	*r = next
	return nil
}

// An empty, still-bound directory is what a successful rename leaves
// behind. Missing stages are allowed only after recording completion.
func (r *retained) open(root *boundfs.Root, cleanup bool) error {
	if !r.present() {
		return nil
	}
	id, err := r.directory(root)
	if cleanup && errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || id != r.DirID {
		return errEvidence
	}
	if root.Absent(r.Name) == nil {
		return root.CheckEntries(path.Dir(r.Name))
	}
	f, err := root.Read(r.Name, maxState)
	if err != nil || boundfs.CheckOwner(f.Info) != nil || fileID(f) != r.ID {
		return errEvidence
	}
	r.file = &f
	return root.CheckEntries(path.Dir(r.Name), "data")
}

func (r *retained) remove(root *boundfs.Root) error {
	if !r.present() {
		return nil
	}
	id, err := r.directory(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || id != r.DirID {
		return errEvidence
	}
	if r.file != nil {
		if err := r.file.Remove(); err != nil {
			return err
		}
	}
	return root.RemoveEmptyDir(path.Dir(r.Name))
}

// Each stage has its own binding. A failed removal must not strand
// independently removable plaintext, especially before a journal exists.
func (t *publication) stages(fn func(*retained, *boundfs.Root) error) error {
	var errs []error
	visit := func(r *retained, root *boundfs.Root) {
		if err := fn(r, root); err != nil {
			errs = append(errs, err)
		}
	}
	for _, e := range t.ends() {
		visit(&e.Outgoing, e.p.Root)
		visit(&e.Markdown, e.p.Root)
		visit(&e.Sidecar, e.p.Root)
	}
	visit(&t.j.Operation.Next, t.work.Root)
	visit(&t.j.DiscussionBase, t.work.Root)
	return errors.Join(errs...)
}
