package offline

import (
	"errors"
	"fmt"
	"os"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/revision"
)

// A pair is valid only under the directory lock. The root always comes from
// the user's explicit path, never from stored checkout or recovery evidence.
type pair struct {
	Path, Name, ParentID, DocumentID, Revision string
	Root                                       *boundfs.Root
	Source, Review                             boundfs.File
	work                                       bool
}

// Plans bind even change time. A persistent stage needs a different identity:
// publishing it can change its name and ctime, but not access or bytes.
type pairIdentity struct {
	Path, ParentID, DocumentID, Source, Review string
	SourceGroup, ReviewGroup                   uint32
}

func (p *pair) identity() pairIdentity {
	return pairIdentity{p.Path, p.ParentID, p.DocumentID, p.Source.Fingerprint(), p.Review.Fingerprint(),
		p.Source.AccessGroup(), p.Review.AccessGroup()}
}

type fileIdentity struct {
	ObjectID string `json:"object_id"`
	Digest   string `json:"digest"`
	Mode     uint32 `json:"mode"`
	Group    uint32 `json:"group,omitempty"`
}

func fileID(f boundfs.File) fileIdentity {
	return identify(f, (document.Snapshot{Markdown: f.Data}).Revision())
}

func identify(f boundfs.File, digest string) fileIdentity {
	return fileIdentity{f.ObjectID(), digest, uint32(f.Info.Mode()), f.AccessGroup()}
}

func openPair(path string, work bool) (*pair, error) {
	dir, name, abs, err := revision.MarkdownPath(path)
	if err != nil {
		return nil, err
	}
	root, err := boundfs.Open(dir)
	if err != nil {
		return nil, fmt.Errorf("open the original local Markdown directory without links: %w", err)
	}
	return &pair{Path: abs, Name: name, Root: root, work: work}, nil
}

func withHub(path string, fn func(*pair) error) error {
	hub, err := openPair(path, false)
	if err != nil {
		return err
	}
	defer hub.Root.Close()
	unlock, err := hub.Root.Lock(".")
	if err != nil {
		return err
	}
	defer unlock()
	if err := hub.load(false); err != nil {
		return err
	}
	if err := fn(hub); err != nil {
		return err
	}
	return hub.finalCheck()
}

func withPairs(workPath, hubPath string, recovery bool, fn func(work, hub *pair) error) error {
	work, err := openPair(workPath, true)
	if err != nil {
		return fmt.Errorf("checkout: %w", err)
	}
	defer work.Root.Close()
	hub, err := openPair(hubPath, false)
	if err != nil {
		return fmt.Errorf("hub: %w", err)
	}
	defer hub.Root.Close()
	unlock, err := boundfs.LockPair(work.Root, hub.Root)
	if err != nil {
		return fmt.Errorf("lock checkout and hub: %w", err)
	}
	defer unlock()
	if err := work.load(recovery); err != nil {
		return fmt.Errorf("checkout: %w", err)
	}
	if err := hub.load(recovery); err != nil {
		return fmt.Errorf("hub: %w", err)
	}
	if work.Name != hub.Name || work.DocumentID != hub.DocumentID {
		return errors.New("select the original checkout Markdown and matching initialized hub review")
	}
	if err := fn(work, hub); err != nil {
		return err
	}
	if err := work.finalCheck(); err != nil {
		return err
	}
	return hub.finalCheck()
}

func (p *pair) directory() (os.FileInfo, error) {
	dir, id, err := p.Root.OpenDir(".")
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	if err := boundfs.CheckWritableDir(dir); err != nil {
		return nil, fmt.Errorf("restore read, write and search access to the original directory: %w", err)
	}
	info, err := dir.Stat()
	if err != nil {
		return nil, err
	}
	if p.work {
		if info.Mode() != os.ModeDir|0700 || boundfs.CheckOwner(info) != nil {
			return nil, errors.New("use a private checkout directory owned by you (chmod 700)")
		}
	} else if p.Root.Absent(checkoutIDPath) != nil || p.Root.Absent(stateDir) != nil {
		return nil, errors.New("a checkout cannot serve as the original hub")
	}
	if p.ParentID != "" && id != p.ParentID {
		return nil, errors.New("Markdown directory identity changed")
	}
	p.ParentID = id
	return info, nil
}

func (p *pair) load(recovery bool) error {
	dir, err := p.directory()
	if err != nil {
		return err
	}
	if !recovery {
		if err := p.uninterrupted(); err != nil {
			return err
		}
	}
	p.Source, err = p.Root.Read(p.Name, review.MaxSharedBytes)
	if err != nil {
		return fmt.Errorf("open a regular Markdown file without links (16 MiB maximum): %w", err)
	}
	if !utf8.Valid(p.Source.Data) {
		return errors.New("Markdown is not valid UTF-8")
	}
	p.Review, err = p.Root.Read(review.ReviewPath(p.Name, "", false), review.MaxSharedBytes)
	if errors.Is(err, os.ErrNotExist) {
		return errors.New("missing adjacent review; restore the original pair, move a project review back first, or run doct init PATH for a new hub")
	}
	if err != nil {
		return fmt.Errorf("open a regular adjacent review without links (16 MiB maximum): %w", err)
	}
	if err := p.access(dir); err != nil {
		return err
	}
	file, err := review.DecodeShared(p.Review.Data)
	if err != nil || file.ValidateSource(p.Name, p.Source.Data) != nil {
		return errors.New("invalid adjacent review or source evidence; restore the original review")
	}
	p.DocumentID = file.DocumentID
	p.Revision = (document.Snapshot{Markdown: p.Source.Data}).Revision()
	return nil
}

func (p *pair) access(dir os.FileInfo) error {
	// Write access to the file and parent does not imply rename authority
	// in a sticky directory. A non-owner can replace only their own files.
	requireFileOwner := dir.Mode()&os.ModeSticky != 0 && boundfs.CheckOwner(dir) != nil
	for _, f := range []*boundfs.File{&p.Source, &p.Review} {
		mode := f.Info.Mode()
		owner := boundfs.CheckOwner(f.Info) == nil
		if p.work && (mode != 0600 || !owner) {
			return errors.New("verify the working Markdown and review are yours and private; restore chmod 600 on both after editor replacements")
		}
		if requireFileOwner && !owner {
			return errors.New("sync in a sticky directory requires ownership of the directory or of both Markdown and adjacent review")
		}
		// A teammate may write through the group today, but will own the
		// replacement. Owner permissions must suffice after that rename.
		if mode != mode.Perm() || mode&0600 != 0600 || f.CheckWritable() != nil {
			return errors.New("both Markdown and adjacent review need ordinary read and write permissions for you and for the file owner")
		}
	}
	return nil
}

// During publication the transaction checks its own exact interlocks rather
// than requiring absence. Check both names and bytes before each replacement.
func (p *pair) check() error {
	if err := p.Review.Check(); err != nil {
		return fmt.Errorf("adjacent review changed; preview again: %w", err)
	}
	if err := p.Source.Check(); err != nil {
		return fmt.Errorf("Markdown changed; preview again: %w", err)
	}
	dir, err := p.directory()
	if err != nil {
		return err
	}
	return p.access(dir)
}

func (p *pair) uninterrupted() error {
	err := review.CheckPending(p.Root, p.Name)
	if errors.Is(err, review.ErrSyncPending) {
		return fmt.Errorf("%w: %w", ErrPending, err)
	}
	return err
}

func (p *pair) finalCheck() error {
	if err := p.check(); err != nil {
		return err
	}
	return p.uninterrupted()
}
