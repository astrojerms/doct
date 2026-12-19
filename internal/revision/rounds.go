package revision

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/markdown"
	"github.com/astrojerms/doct/internal/portable"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

var (
	ErrStaleGuard      = errors.New("review pass guard is stale: the source, images, discussion or pass changed since inspection; run doct round again and mark with the fresh guard")
	ErrHistoryFull     = errCapacity
	ErrMarkInterrupted = errors.New("mark did not complete: a new checkpoint was recorded but the pass was not replaced, so the previous pass still applies; run doct round again and mark with a fresh guard")
	ErrMarkUncertain   = errors.New("review pass durability is uncertain: the new pass may already be visible; run doct round again to inspect the pass before continuing")
	ErrImagesChanged   = errors.New("a launch image changed or is unavailable; reopen to inspect the current images")
	ErrPassUnusable    = errors.New("cannot replace an unusable review pass")
	ErrHistoryBlocked  = errors.New("mark not recorded: an interrupted revision history write blocks new checkpoints, and the previous pass still applies")
)

const (
	maxHandle   = 128
	maxPassRecs = review.MaxSharedRecords
)

// ValidRoundHandle accepts an exact, case-sensitive reviewer handle. It only
// selects a pass; it is never a credential.
func ValidRoundHandle(h string) bool {
	return len(h) <= maxHandle && review.ValidHandle(h)
}

// RoundOptions selects one reviewer's pass. Images holds a local terminal's
// immutable launch snapshots. Inspection uses them without opening paths;
// marking requires every explicit grant to still match on disk.
type RoundOptions struct {
	Options
	Handle string
	Images asset.Set
}

type Baseline struct {
	State    string `json:"state"` // missing, available or unavailable
	Reason   string `json:"reason,omitempty"`
	Entry    string `json:"entry,omitempty"`
	Revision string `json:"revision,omitempty"`
}

// RecordChange identifies a visible record without its body. A suggestion's
// current decision belongs here even when its thread has no remaining work.
type RecordChange struct {
	ID              string `json:"id"`
	Kind            string `json:"kind"` // thread, message, request, response, address, suggestion
	ThreadID        string `json:"thread_id"`
	Status          string `json:"status,omitempty"`
	Result          string `json:"result,omitempty"`
	AppliedRevision string `json:"applied_revision,omitempty"`
}

// Round describes one locked observation of the source, admitted images,
// review and pass. Comparison is set only for an available baseline.
type Round struct {
	Meta
	Handle     string              `json:"handle"`
	Baseline   Baseline            `json:"baseline"`
	Current    Side                `json:"current"`
	Comparison *Comparison         `json:"comparison,omitempty"`
	New        []RecordChange      `json:"new"`
	Changed    []RecordChange      `json:"changed"`
	Work       []session.WorkGroup `json:"work"`
	Guard      string              `json:"guard"`
	// VisibleRecords counts exactly the records covered by Guard for the local mark prompt.
	VisibleRecords int `json:"-"`
	// Local private locations for managing retained plaintext, set only
	// when they exist. Never send them to another client or a report.
	HistoryDirectory string `json:"history_directory,omitempty"`
	PassFile         string `json:"pass_file,omitempty"`
	location         binding
}

// SameLocation checks the history location of a cached observation without
// requiring the same source or sidecar inode after an editor save.
func (r *Round) SameLocation() bool {
	dir, _, abs, err := MarkdownPath(r.Path)
	if err != nil || abs != r.location.Path {
		return false
	}
	root, err := boundfs.Open(dir)
	if err != nil {
		return false
	}
	defer root.Close()
	parent, id, err := root.OpenDir(".")
	if err != nil {
		return false
	}
	parent.Close()
	return id == r.location.ParentID
}

type Marked struct {
	Meta
	Handle       string `json:"handle"`
	Entry        Entry  `json:"entry"`
	Checkpointed bool   `json:"checkpointed"`
}

func (o *RoundOptions) validate() error {
	if !ValidRoundHandle(o.Handle) {
		return fmt.Errorf("expected a reviewer handle of letters, digits, '_', '.' or '-' (at most %d bytes)", maxHandle)
	}
	if o.Images != nil && len(o.Assets) != 0 {
		return errors.New("choose either image grant names or launch image snapshots")
	}
	return nil
}

// Pass states read from private storage, before consulting history.
const (
	passMissing  = "missing"
	passPresent  = "present"
	passUnusable = "unusable"
)

type passState struct {
	state  string
	reason string
	record passRecord
	// identity covers the stored file itself, so even an identical
	// replacement invalidates a guard issued before it.
	identity string
	// file is the local path of an existing record, even an unusable one.
	file string
}

type passRecord struct {
	Version int          `json:"version"`
	Binding binding      `json:"binding"`
	Entry   string       `json:"entry"`
	Records Fingerprints `json:"records"`
}

func (r *passRecord) validate(b binding) error {
	if r.Version != 1 || r.Binding != b || !lowerHex(r.Entry, 32) || r.Records.list == nil {
		return errors.New("invalid pass")
	}
	return nil
}

// passKey is opaque: one file per binding and exact handle.
func passKey(b binding, handle string) string {
	key, _ := json.Marshal(struct {
		Kind    string  `json:"kind"`
		Binding binding `json:"binding"`
		Handle  string  `json:"handle"`
	}{"doct-round-pass-v1", b, handle})
	h := sha256.Sum256(key)
	return hex.EncodeToString(h[:])
}

type roundObservation struct {
	live     *live
	handle   string
	grants   grants // disk grants for CLI inspection and all marks
	launch   asset.Set
	prints   Fingerprints
	added    []RecordChange
	changed  []RecordChange
	deltaErr error
	pass     passState
	store    *ledger
	storeErr error
	guard    string
	revision string
}

func observeRound(l *live, o RoundOptions, marking bool) (*roundObservation, error) {
	obs := &roundObservation{live: l, handle: o.Handle, revision: sourceRevision(l.Source)}
	names := o.Assets
	if o.Images != nil {
		names = slices.Sorted(maps.Keys(o.Images))
	}
	var images []Image
	var err error
	if o.Images != nil && !marking {
		if !portable.ValidImageNames(l.Path, names) {
			return nil, errors.New("invalid launch image grants")
		}
		obs.launch = o.Images
		images = imageEvidence(names, o.Images)
	} else {
		obs.grants, err = loadGrants(l, names)
		if o.Images != nil {
			if err != nil || !slices.Equal(obs.grants.Images, imageEvidence(names, o.Images)) {
				return nil, errors.Join(ErrStaleGuard, ErrImagesChanged)
			}
		} else if err != nil {
			return nil, err
		}
		images = obs.grants.Images
	}
	obs.pass, err = readPass(l.binding, o.Handle)
	if err != nil {
		return nil, err
	}
	obs.store, obs.storeErr = openLedger(l.binding)
	var previous *Fingerprints
	if obs.pass.state == passPresent {
		previous = &obs.pass.record.Records
	}
	obs.added, obs.changed, obs.deltaErr = scanRecords(l.Review.Threads, &obs.prints, previous)
	obs.guard = obs.markGuard(images)
	return obs, nil
}

// historyDirectory names this binding's ledger only if it exists, including
// a damaged one that can't be opened.
func (o *roundObservation) historyDirectory() string {
	if o.storeErr == nil {
		if o.store.index.Home == "" {
			return ""
		}
		return o.store.directory
	}
	dir, err := ledgerPath(o.live.binding)
	if err != nil {
		return ""
	}
	if _, err := os.Lstat(dir); err != nil {
		return ""
	}
	return dir
}

// history identifies the committed entries, so a mark interrupted after
// publishing its checkpoint can't be retried with the same guard.
func (o *roundObservation) history() string {
	if o.storeErr != nil {
		return "unreadable"
	}
	h := sha256.New()
	_ = json.NewEncoder(h).Encode([3]any{o.store.interrupted, o.store.dirty, len(o.store.entries)})
	for _, e := range o.store.entries {
		h.Write([]byte(e.ID))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// The guard pins everything a mark records or relies on: the binding and
// handle, exact source file, every sidecar write, all admitted image digests,
// visible record states, committed history and the prior pass file. It is a
// precondition, not a secret or a credential.
func (o *roundObservation) markGuard(images []Image) string {
	h := sha256.New()
	h.Write([]byte("doct:round:v1\x00"))
	_ = json.NewEncoder(h).Encode(struct {
		Binding  binding
		Handle   string
		Source   string
		Revision string
		Review   string
		Images   []Image
		Records  string
		History  string
		Pass     string
	}{o.live.binding, o.handle, o.live.Identity, o.revision, o.reviewIdentity(), images, o.prints.digest(), o.history(), o.pass.identity})
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

// A review created after inspection makes the guard stale.
func (o *roundObservation) reviewIdentity() string {
	if o.live.NoReview {
		return "absent"
	}
	return o.live.sidecar.Fingerprint()
}

// InspectRound reads one reviewer's round without writing anything. Retry
// a source or review replacement once; recheck any grants read from disk.
func InspectRound(o RoundOptions) (Round, error) {
	if err := o.validate(); err != nil {
		return Round{}, err
	}
	for attempt := 0; ; attempt++ {
		computed := false
		r, err := observeSource(o.Options, true, func(l *live) (Round, error) {
			obs, err := observeRound(l, o, false)
			if err != nil {
				return Round{}, err
			}
			r, err := obs.round(o.Path)
			computed = err == nil
			return r, err
		})
		if err == nil || !computed || attempt > 0 {
			return r, err
		}
	}
}

func (o *roundObservation) round(path string) (Round, error) {
	l := o.live
	meta := l.meta(path)
	r := Round{
		Meta: meta, Handle: o.handle,
		New: []RecordChange{}, Changed: []RecordChange{}, Guard: o.guard,
		VisibleRecords: o.prints.Len(), location: l.binding,
	}
	if o.launch != nil {
		assets := markdown.ReferencedImages(l.Source, o.launch)
		r.Current = Side{
			Selector: "current", Revision: meta.Revision, Markdown: l.Source,
			Assets: assets, Images: imageEvidence(slices.Sorted(maps.Keys(assets)), assets),
		}
	} else {
		r.Current = o.grants.snapshot(l.Source).side("current", meta.Revision)
	}
	switch o.pass.state {
	case passMissing:
		r.Baseline.State = "missing"
	case passUnusable:
		r.Baseline = Baseline{State: "unavailable", Reason: o.pass.reason}
	default:
		r.Baseline = Baseline{State: "unavailable", Entry: o.pass.record.Entry}
		before, entry, reason, err := o.baseline()
		if err != nil {
			return Round{}, err
		}
		if reason != "" {
			r.Baseline.Reason = reason
			break
		}
		c, err := comparison(meta, before.side(entry.ID, entry.Revision), r.Current, &l.Review)
		if err != nil {
			return Round{}, err
		}
		r.Baseline.State, r.Baseline.Revision, r.Comparison = "available", entry.Revision, &c
		r.New, r.Changed = o.added, o.changed
	}
	r.Work = session.Work(o.view(path, r.Current.Assets))
	r.PassFile, r.HistoryDirectory = o.pass.file, o.historyDirectory()
	// The grants were read one at a time. Recheck all of them before
	// returning, even those not referenced by the current Markdown.
	if err := o.grants.check(l); err != nil {
		return Round{}, err
	}
	return r, nil
}

// baseline returns the exact entry a pass names, or why it can't be used.
// Never substitute another entry, even one with the same revision.
func (o *roundObservation) baseline() (snapshot, Entry, string, error) {
	store := o.store
	if o.storeErr != nil {
		return snapshot{}, Entry{}, "the private revision history cannot be read", nil
	}
	id := o.pass.record.Entry
	if !slices.ContainsFunc(store.entries, func(e Entry) bool { return e.ID == id }) {
		return snapshot{}, Entry{}, "the pass entry is no longer in this file's revision history", nil
	}
	entry, s, err := store.get(id)
	if err != nil {
		return snapshot{}, Entry{}, "the pass entry in the private revision history cannot be verified", nil
	}
	// Only an available baseline needs a discussion comparison. A gone
	// entry stays inspectable and replaceable regardless of its old IDs.
	return s, entry, "", o.deltaErr
}

// view projects the observed review exactly as a direct local read would.
func (o *roundObservation) view(path string, assets asset.Set) session.View {
	l := o.live
	v := session.View{Path: filepath.Base(path), Revision: o.revision, DocumentID: l.DocumentID, Markdown: string(l.Source)}
	p := l.Review.Project(review.Access{})
	var index *artifact.Index
	v.Threads = make([]session.Thread, 0, len(l.Review.Threads))
	for i := range l.Review.Threads {
		t := &l.Review.Threads[i]
		if t.Hidden() {
			continue
		}
		if !t.Target.IsZero() && index == nil {
			index = artifact.Build(l.Path, l.Source, assets)
		}
		v.Threads = append(v.Threads, session.ProjectThread(p, t, l.Source, o.revision, index))
	}
	return v
}

// beforePassReplace lets tests interrupt a mark between checkpoint and pass.
var beforePassReplace func() error

// MarkReviewed records a durable pass for exactly the state InspectRound
// returned with guard. It reuses the most recent matching checkpoint or
// records a new one first; it never prunes history.
func MarkReviewed(o RoundOptions, guard string) (Marked, error) {
	if err := o.validate(); err != nil {
		return Marked{}, err
	}
	if guard == "" {
		return Marked{}, ErrStaleGuard
	}
	return observeSource(o.Options, true, func(l *live) (Marked, error) {
		obs, err := observeRound(l, o, true)
		if err != nil {
			return Marked{}, err
		}
		if guard != obs.guard {
			return Marked{}, ErrStaleGuard
		}
		if obs.pass.state == passUnusable {
			return Marked{}, fmt.Errorf("%w: %s %s", ErrPassUnusable, obs.pass.reason, obs.pass.file)
		}
		// Even a matching guard from an older client must not advance a
		// pass if this round cannot show the complete change list.
		if obs.deltaErr != nil {
			if _, _, _, err := obs.baseline(); err != nil {
				return Marked{}, err
			}
		}
		if obs.prints.Len() > maxPassRecs {
			return Marked{}, fmt.Errorf("a review pass is limited to %d discussion records", maxPassRecs)
		}
		if err := l.checkpoint(); err != nil {
			return Marked{}, err
		}
		if obs.storeErr != nil {
			return Marked{}, obs.storeErr
		}
		store := obs.store
		current := obs.grants.snapshot(l.Source)
		entry, found, err := store.match(current)
		if err != nil {
			return Marked{}, err
		}
		if !found {
			// Leave unknown staging and pending writes exactly as found for
			// history recovery. Never prune, overwrite or delete them here.
			if store.interrupted || store.dirty {
				if l.NoReview {
					return Marked{}, fmt.Errorf("%w; preserve wanted copies from the private history directory %s, move that whole directory aside privately, then run doct round again", ErrHistoryBlocked, store.directory)
				}
				return Marked{}, fmt.Errorf("%w; follow the recovery steps from doct history PATH for the private history directory %s, then run doct round again", ErrHistoryBlocked, store.directory)
			}
			entry, err = store.commit(nil, current, "", func(checkHistory func() error) (bool, error) {
				if err := checkHistory(); err != nil {
					return false, err
				}
				if err := obs.grants.check(l); err != nil {
					return false, err
				}
				err := l.checkpoint()
				return err == nil, err
			})
			if err != nil {
				return Marked{}, fmt.Errorf("mark not recorded; the previous pass still applies: %w", err)
			}
		}
		record := passRecord{Version: 1, Binding: l.binding, Entry: entry.ID, Records: obs.prints}
		err = nil
		if beforePassReplace != nil {
			err = beforePassReplace()
		}
		if err == nil {
			err = writePass(l.binding, o.Handle, obs.pass, record, func() error {
				if err := obs.grants.check(l); err != nil {
					return err
				}
				return l.checkpoint()
			})
		}
		if err != nil {
			if !found && !errors.Is(err, ErrMarkUncertain) {
				return Marked{}, errors.Join(ErrMarkInterrupted, err)
			}
			return Marked{}, err
		}
		return Marked{Meta: l.meta(o.Path), Handle: o.Handle, Entry: entry, Checkpointed: !found}, nil
	})
}

// match finds the most recent entry with the exact revision and admitted
// image evidence and verifies its stored payload before it is reused.
func (l *ledger) match(s snapshot) (Entry, bool, error) {
	revision := sourceRevision(s.Markdown)
	images := s.Media.Images
	if images == nil {
		images = []Image{}
	}
	for i := len(l.entries) - 1; i >= 0; i-- {
		e := l.entries[i]
		if e.Revision == revision && slices.Equal(e.Images, images) {
			if _, _, err := l.get(e.ID); err != nil {
				return Entry{}, false, err
			}
			return e, true, nil
		}
	}
	return Entry{}, false, nil
}

// Fingerprints holds one SHA-256 pair per visible discussion record, sorted:
// 64 hex digits identifying the record ID, then 64 for its ID and current
// state. It contains no bodies and cannot reconstruct a record.
type Fingerprints struct{ list []string }

const fingerprintLen = 4 * sha256.Size

// Visit visible records in review order: each visible thread, its
// non-withdrawn messages, then its proposals with their decisions.
func eachVisible(threads []review.Thread, fn func(RecordChange, any)) {
	for i := range threads {
		t := &threads[i]
		if t.Hidden() {
			continue
		}
		head := *t
		head.Messages, head.Suggestions = nil, nil
		fn(RecordChange{ID: t.ID, Kind: "thread", ThreadID: t.ID}, &head)
		for j := range t.Messages {
			m := &t.Messages[j]
			if !m.Deleted {
				fn(RecordChange{ID: m.ID, Kind: messageKind(m), ThreadID: t.ID}, m)
			}
		}
		for j := range t.Suggestions {
			s := &t.Suggestions[j]
			fn(RecordChange{
				ID: s.ID, Kind: "suggestion", ThreadID: t.ID,
				Status: s.Status, Result: s.DecisionResult(), AppliedRevision: s.AppliedRevision,
			}, s)
		}
	}
}

func messageKind(m *review.Message) string {
	switch {
	case m.Request != nil:
		return "request"
	case m.Response != nil:
		return "response"
	case m.Address != nil:
		return "address"
	}
	return "message"
}

func fingerprint(c RecordChange, state any) string {
	id := sha256.Sum256([]byte("doct:round:record:v1\x00" + c.ID))
	h := sha256.New()
	h.Write([]byte("doct:round:state:v1\x00"))
	_ = json.NewEncoder(h).Encode([3]any{c.ID, c.Kind, state})
	return hex.EncodeToString(id[:]) + hex.EncodeToString(h.Sum(nil))
}

// RecordFingerprints fingerprints the currently visible records.
func RecordFingerprints(threads []review.Thread) Fingerprints {
	var current Fingerprints
	scanRecords(threads, &current, nil)
	return current
}

func (f Fingerprints) Len() int { return len(f.list) }

func (f Fingerprints) digest() string {
	h := sha256.New()
	for _, s := range f.list {
		h.Write([]byte(s))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Classify lists current visible records that are new or changed since f,
// in review order. Removed records are neither listed nor counted.
func (f Fingerprints) Classify(threads []review.Thread) (added, changed []RecordChange, err error) {
	return scanRecords(threads, nil, &f)
}

// A local round needs both the current fingerprints for the mark guard
// and the changes from the previous pass. Hash each visible record once.
// Live clients keep and compare passes separately, requesting only one.
func scanRecords(threads []review.Thread, current, previous *Fingerprints) (added, changed []RecordChange, err error) {
	if current != nil {
		current.list = []string{}
	}
	added, changed = []RecordChange{}, []RecordChange{}
	remaining := review.MaxSharedBytes
	eachVisible(threads, func(c RecordChange, state any) {
		if err != nil && current == nil {
			return
		}
		fp := fingerprint(c, state)
		if current != nil {
			current.list = append(current.list, fp)
		}
		if previous == nil || err != nil {
			return
		}
		i, found := slices.BinarySearchFunc(previous.list, fp[:fingerprintLen/2], func(s, id string) int {
			return strings.Compare(s[:fingerprintLen/2], id)
		})
		if found && previous.list[i] == fp {
			return
		}
		// The sidecar stores a thread ID once. A round repeats it for
		// every listed record, so charge both lists before rendering.
		if len(c.ThreadID) > remaining {
			added, changed = nil, nil
			err = errors.New("thread IDs in new and changed records exceed 16 MiB; use doct summary TARGET for current work")
			return
		}
		remaining -= len(c.ThreadID)
		if found {
			changed = append(changed, c)
		} else {
			added = append(added, c)
		}
	})
	if current != nil {
		slices.Sort(current.list)
	}
	return added, changed, err
}

func (f Fingerprints) MarshalJSON() ([]byte, error) {
	if f.list == nil {
		return []byte("[]"), nil
	}
	if err := validateFingerprints(f.list); err != nil {
		return nil, err
	}
	return json.Marshal(f.list)
}

func (f *Fingerprints) UnmarshalJSON(data []byte) error {
	var list []string
	if err := json.Unmarshal(data, &list); err != nil {
		return err
	}
	if err := validateFingerprints(list); err != nil {
		return err
	}
	f.list = list
	return nil
}

func validateFingerprints(list []string) error {
	if list == nil || len(list) > maxPassRecs {
		return errors.New("invalid or oversized pass fingerprints")
	}
	for i, s := range list {
		if !lowerHex(s, fingerprintLen) || i > 0 && list[i-1][:fingerprintLen/2] >= s[:fingerprintLen/2] {
			return errors.New("invalid pass fingerprints")
		}
	}
	return nil
}
