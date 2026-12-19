//go:build linux || darwin

package revision

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/portable"
	"github.com/astrojerms/doct/internal/review"
	"golang.org/x/sys/unix"
)

const roundSource = "# Plan\n\nAlpha beta gamma.\n"

// roundFile creates a review with one open comment and one pending proposal.
func roundFile(t *testing.T) Options {
	t.Helper()
	opts := actionFile(t, roundSource)
	src := []byte(roundSource)
	a, err := anchor.Select(src, sourceRevision(src), "beta", nil)
	if err != nil {
		t.Fatal(err)
	}
	f := review.NewFile()
	th, err := f.Add(a, "Jo", "why beta?")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := th.Suggest(a, "Lee", "delta"); err != nil {
		t.Fatal(err)
	}
	roundSave(t, opts, f)
	return opts
}

func roundReview(t *testing.T, opts Options) review.File {
	t.Helper()
	data, err := os.ReadFile(opts.Path + ".doct.json")
	if err != nil {
		t.Fatal(err)
	}
	f, err := review.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func roundSave(t *testing.T, opts Options, f review.File) {
	t.Helper()
	data, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	actionReplace(t, opts.Path+".doct.json", data)
}

func roundReply(t *testing.T, opts Options, body string) string {
	t.Helper()
	f := roundReview(t, opts)
	th := &f.Threads[0]
	if err := th.Reply("Agent", body); err != nil {
		t.Fatal(err)
	}
	roundSave(t, opts, f)
	return th.Messages[len(th.Messages)-1].ID
}

func inspect(t *testing.T, opts Options, handle string) Round {
	t.Helper()
	r, err := InspectRound(RoundOptions{Options: opts, Handle: handle})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func mark(t *testing.T, opts Options, handle string) Marked {
	t.Helper()
	m, err := MarkReviewed(RoundOptions{Options: opts, Handle: handle}, inspect(t, opts, handle).Guard)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func ids(changes []RecordChange) []string {
	out := []string{}
	for _, c := range changes {
		out = append(out, c.ID)
	}
	return out
}

func passFile(t *testing.T, opts Options, handle string) string {
	t.Helper()
	b, err := observeSource(opts, true, func(l *live) (binding, error) { return l.binding, nil })
	if err != nil {
		t.Fatal(err)
	}
	dir, err := passDirectory()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, passKey(b, handle))
}

func TestRoundPassesPerReviewer(t *testing.T) {
	opts := roundFile(t)
	first := inspect(t, opts, "Jo")
	if first.Baseline.State != "missing" || first.Comparison != nil || len(first.New) != 0 || len(first.Changed) != 0 {
		t.Fatalf("first round = %+v", first.Baseline)
	}
	if len(first.Work) != 1 || first.Guard == "" || string(first.Current.Markdown) != roundSource || first.PassFile != "" || first.HistoryDirectory != "" {
		t.Fatalf("first round lost current work or document: %+v", first)
	}
	dir, _ := passDirectory()
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("reading a round created pass storage: %v", err)
	}
	actionHistory(t, opts)

	jo := mark(t, opts, "Jo")
	if !jo.Checkpointed || jo.Entry.Kind != "checkpoint" {
		t.Fatalf("first mark = %+v", jo)
	}
	again := inspect(t, opts, "Jo")
	m, err := MarkReviewed(RoundOptions{Options: opts, Handle: "Jo"}, again.Guard)
	if err != nil || m.Checkpointed || m.Entry.ID != jo.Entry.ID {
		t.Fatalf("unchanged mark = %+v, %v; want reuse of %s", m, err, jo.Entry.ID)
	}
	if _, err := MarkReviewed(RoundOptions{Options: opts, Handle: "Jo"}, again.Guard); !errors.Is(err, ErrStaleGuard) {
		t.Fatalf("repeated guard: %v", err)
	}
	actionHistory(t, opts, "checkpoint")
	if info, err := os.Stat(dir); err != nil || info.Mode() != os.ModeDir|0700 {
		t.Fatalf("pass directory: %v %v", info, err)
	}
	if info, err := os.Lstat(passFile(t, opts, "Jo")); err != nil || info.Mode() != 0600 {
		t.Fatalf("pass file: %v %v", info, err)
	}

	actionReplace(t, opts.Path, []byte("# Plan\n\nAlpha beta gamma delta.\n"))
	reply := roundReply(t, opts, "done")
	lee := mark(t, opts, "Lee")
	if !lee.Checkpointed || lee.Entry.ID == jo.Entry.ID {
		t.Fatalf("Lee's mark = %+v", lee)
	}
	const final = "# Plan\n\nAlpha gamma delta.\n"
	actionReplace(t, opts.Path, []byte(final))

	r := inspect(t, opts, "Jo")
	if r.Baseline.State != "available" || r.Baseline.Entry != jo.Entry.ID || r.Baseline.Revision != jo.Entry.Revision {
		t.Fatalf("Jo's baseline = %+v", r.Baseline)
	}
	if c := r.Comparison; c == nil || c.Before.Revision != jo.Entry.Revision || c.After.Revision != r.Revision || string(c.Before.Markdown) != roundSource || len(c.Hunks) == 0 {
		t.Fatalf("Jo's comparison = %+v", r.Comparison)
	}
	if !slices.Equal(ids(r.New), []string{reply}) || len(r.Changed) != 0 || r.New[0].Kind != "message" {
		t.Fatalf("Jo's records = %+v %+v", r.New, r.Changed)
	}
	r = inspect(t, opts, "Lee")
	if r.Baseline.Entry != lee.Entry.ID || r.Comparison.Before.Revision != lee.Entry.Revision || len(r.New) != 0 {
		t.Fatalf("Lee's round = %+v %+v", r.Baseline, r.New)
	}
	if r := inspect(t, opts, "jo"); r.Baseline.State != "missing" {
		t.Fatalf("handle matched case-insensitively: %+v", r.Baseline)
	}
	for _, handle := range []string{"", " Jo", "J o", "Jo\n", strings.Repeat("a", maxHandle+1)} {
		if _, err := InspectRound(RoundOptions{Options: opts, Handle: handle}); err == nil {
			t.Fatalf("accepted handle %q", handle)
		}
	}
}

func TestRoundPassBoundToHandle(t *testing.T) {
	opts := roundFile(t)
	mark(t, opts, "Jo")
	actionReplace(t, opts.Path, []byte("# Revised plan\n"))
	mark(t, opts, "jo")
	other, err := os.ReadFile(passFile(t, opts, "jo"))
	if err != nil {
		t.Fatal(err)
	}
	path := passFile(t, opts, "Jo")
	actionReplace(t, path, other)
	r := inspect(t, opts, "Jo")
	if r.Baseline.State != "unavailable" || r.Baseline.Entry != "" || r.Comparison != nil {
		t.Fatalf("used another reviewer's pass: %+v", r.Baseline)
	}
	if _, err := MarkReviewed(RoundOptions{Options: opts, Handle: "Jo"}, r.Guard); !errors.Is(err, ErrPassUnusable) {
		t.Fatalf("mark over swapped pass: %v", err)
	}
	if after, err := os.ReadFile(path); err != nil || !slices.Equal(after, other) {
		t.Fatalf("swapped pass was not preserved: %v", err)
	}
}

func TestRoundVisibleRecords(t *testing.T) {
	opts := roundFile(t)
	first := inspect(t, opts, "Jo")
	roundReply(t, opts, "a new answer")
	next := inspect(t, opts, "Jo")
	if first.VisibleRecords != 3 || next.VisibleRecords != 4 || first.Guard == next.Guard {
		t.Fatalf("records before and after reply: %d, %d", first.VisibleRecords, next.VisibleRecords)
	}
}

func TestRoundStaleGuard(t *testing.T) {
	opts := roundFile(t)
	mark(t, opts, "Jo")
	other := inspect(t, opts, "Lee").Guard
	for name, change := range map[string]func(){
		"reply": func() { roundReply(t, opts, "answer") },
		"reject": func() {
			f := roundReview(t, opts)
			if err := f.Threads[0].Suggestions[0].Reject(); err != nil {
				t.Fatal(err)
			}
			roundSave(t, opts, f)
		},
		"rewrite review": func() { roundSave(t, opts, roundReview(t, opts)) },
		"external save":  func() { actionReplace(t, opts.Path, []byte(roundSource)) },
		"competing mark": func() { mark(t, opts, "Jo") },
	} {
		t.Run(name, func(t *testing.T) {
			guard := inspect(t, opts, "Jo").Guard
			change()
			before := actionHistory(t, opts, "checkpoint")
			pass, _ := os.ReadFile(passFile(t, opts, "Jo"))
			for _, g := range []string{guard, "", other} {
				if _, err := MarkReviewed(RoundOptions{Options: opts, Handle: "Jo"}, g); !errors.Is(err, ErrStaleGuard) {
					t.Fatalf("mark with %q: %v", g, err)
				}
			}
			if after, _ := os.ReadFile(passFile(t, opts, "Jo")); string(after) != string(pass) || len(actionHistory(t, opts, "checkpoint").Entries) != len(before.Entries) {
				t.Fatal("refused mark wrote")
			}
		})
	}
}

func TestRoundInterruptedMark(t *testing.T) {
	opts := roundFile(t)
	first := mark(t, opts, "Jo")
	actionReplace(t, opts.Path, []byte("# Plan\n\nChanged.\n"))
	guard := inspect(t, opts, "Jo").Guard
	beforePassReplace = func() error { return errors.New("killed") }
	_, err := MarkReviewed(RoundOptions{Options: opts, Handle: "Jo"}, guard)
	beforePassReplace = nil
	if !errors.Is(err, ErrMarkInterrupted) {
		t.Fatalf("interrupted mark: %v", err)
	}
	h := actionHistory(t, opts, "checkpoint", "checkpoint")
	r := inspect(t, opts, "Jo")
	if r.Baseline.Entry != first.Entry.ID || r.Guard == guard {
		t.Fatalf("interrupted mark changed the pass or reused its guard: %+v", r.Baseline)
	}
	// A crashed writer's temporary file is ignored and then replaced.
	temp := passFile(t, opts, "Jo") + ".new"
	actionWrite(t, temp, []byte("partial"))
	if r := inspect(t, opts, "Jo"); r.Baseline.Entry != first.Entry.ID {
		t.Fatalf("read a temporary pass: %+v", r.Baseline)
	}
	m := mark(t, opts, "Jo")
	if m.Checkpointed || m.Entry.ID != h.Entries[1].ID {
		t.Fatalf("retry = %+v, want reuse of %s", m, h.Entries[1].ID)
	}
	if _, err := os.Stat(temp); !os.IsNotExist(err) {
		t.Fatalf("stale temporary file remains: %v", err)
	}
}

func TestRoundReplaceWithRestrictiveUmask(t *testing.T) {
	opts := roundFile(t)
	first := mark(t, opts, "Jo")
	roundReply(t, opts, "new reply")
	before := inspect(t, opts, "Jo")
	mask := unix.Umask(0277)
	defer unix.Umask(mask)
	m, err := MarkReviewed(RoundOptions{Options: opts, Handle: "Jo"}, before.Guard)
	if err != nil || m.Checkpointed || m.Entry.ID != first.Entry.ID {
		t.Fatalf("mark over matching checkpoint: %+v, %v", m, err)
	}
	after := inspect(t, opts, "Jo")
	if after.Baseline.State != "available" || after.Guard == before.Guard || len(after.New) != 0 {
		t.Fatalf("replacement not usable: %+v", after.Baseline)
	}
	info, err := os.Stat(after.PassFile)
	if err != nil || info.Mode() != 0600 {
		t.Fatalf("replacement permissions: %v, %v", info, err)
	}
}

func TestRoundUnsafeStagedModeKeepsPriorPass(t *testing.T) {
	opts := roundFile(t)
	mark(t, opts, "Jo")
	roundReply(t, opts, "not reviewed")
	before := inspect(t, opts, "Jo")
	err := withLive(opts, func(l *live) error {
		prior, err := readPass(l.binding, "Jo")
		if err != nil {
			return err
		}
		next := prior.record
		next.Records = RecordFingerprints(l.Review.Threads)
		return writePass(l.binding, "Jo", prior, next, func() error {
			return os.Chmod(before.PassFile+".new", 0400)
		})
	})
	if err == nil || errors.Is(err, ErrMarkUncertain) {
		t.Fatalf("unsafe permissions at publication: %v", err)
	}
	if after := inspect(t, opts, "Jo"); after.Guard != before.Guard || len(after.New) != 1 {
		t.Fatal("an unsafe staged replacement displaced the prior pass")
	}
}

func TestRoundDirectorySyncFailure(t *testing.T) {
	for _, name := range []string{"new checkpoint", "reused checkpoint"} {
		t.Run(name, func(t *testing.T) {
			opts := roundFile(t)
			mark(t, opts, "Jo")
			actionReplace(t, opts.Path, []byte("# Revised plan\n"))
			if name == "reused checkpoint" {
				actionCheckpoint(t, opts)
			}
			before := inspect(t, opts, "Jo")
			syncDir := syncPassDirectory
			t.Cleanup(func() { syncPassDirectory = syncDir })
			syncPassDirectory = func(*os.File) error { return unix.EIO }
			_, err := MarkReviewed(RoundOptions{Options: opts, Handle: "Jo"}, before.Guard)
			if !errors.Is(err, ErrMarkUncertain) || errors.Is(err, ErrMarkInterrupted) || !errors.Is(err, unix.EIO) {
				t.Errorf("sync failure after rename: %v", err)
			}
			after := inspect(t, opts, "Jo")
			h := actionHistory(t, opts, "checkpoint", "checkpoint")
			if after.Baseline.Entry != h.Entries[1].ID || after.Guard == before.Guard {
				t.Fatalf("new pass not visible after rename: %+v", after.Baseline)
			}
		})
	}
}

func TestRoundUnusablePass(t *testing.T) {
	opts := roundFile(t)
	mark(t, opts, "Jo")
	path := passFile(t, opts, "Jo")
	good, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	restore := func() {
		os.Remove(path)
		actionWrite(t, path, good)
	}
	for name, damage := range map[string]func(){
		"corrupt": func() {
			bad := slices.Clone(good)
			bad[10] ^= 1
			actionWrite(t, path, bad)
		},
		"oversized": func() { actionWrite(t, path, make([]byte, maxPassBytes+1)) },
		"readable":  func() { os.Chmod(path, 0644) },
		"link": func() {
			actionWrite(t, path+".target", good)
			os.Remove(path)
			os.Symlink(path+".target", path)
		},
		"foreign": func() {
			f, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var r passRecord
			if err := json.Unmarshal(f[:len(f)-32], &r); err != nil {
				t.Fatal(err)
			}
			r.Binding.DocumentID = "other"
			data, err := encodePass(r, filepath.Base(path))
			if err != nil {
				t.Fatal(err)
			}
			actionWrite(t, path, data)
		},
	} {
		t.Run(name, func(t *testing.T) {
			defer restore()
			damage()
			r := inspect(t, opts, "Jo")
			if r.Baseline.State != "unavailable" || r.PassFile != path || strings.Contains(r.Baseline.Reason, path) || r.Comparison != nil || len(r.Work) != 1 {
				t.Fatalf("damaged pass round = %+v", r.Baseline)
			}
			if _, err := MarkReviewed(RoundOptions{Options: opts, Handle: "Jo"}, r.Guard); !errors.Is(err, ErrPassUnusable) {
				t.Fatalf("replaced unusable pass: %v", err)
			}
		})
	}
	if r := inspect(t, opts, "Jo"); r.Baseline.State != "available" {
		t.Fatalf("restored pass = %+v", r.Baseline)
	}

	// Without its history the pass names a gone entry; never substitute one.
	h := actionHistory(t, opts, "checkpoint")
	if err := os.Rename(h.Directory, h.Directory+".aside"); err != nil {
		t.Fatal(err)
	}
	r := inspect(t, opts, "Jo")
	if r.Baseline.State != "unavailable" || r.Baseline.Entry != h.Entries[0].ID || r.Comparison != nil || !strings.Contains(r.Baseline.Reason, "no longer") {
		t.Fatalf("gone entry round = %+v", r.Baseline)
	}
	if m := mark(t, opts, "Jo"); !m.Checkpointed || m.Entry.ID == h.Entries[0].ID {
		t.Fatalf("re-mark after lost history = %+v", m)
	}
}

// A file without a review has no visible records; rounds never create one.
func TestRoundWithoutReview(t *testing.T) {
	opts := actionFile(t, roundSource)
	sidecar := opts.Path + ".doct.json"
	if err := os.Remove(sidecar); err != nil {
		t.Fatal(err)
	}
	r := inspect(t, opts, "Jo")
	if r.Baseline.State != "missing" || r.DocumentID != "" || len(r.Work) != 0 || r.Work == nil || r.Guard == "" {
		t.Fatalf("round without review = %+v", r)
	}
	m := mark(t, opts, "Jo")
	if !m.Checkpointed {
		t.Fatalf("mark without review = %+v", m)
	}
	if _, err := os.Stat(sidecar); !os.IsNotExist(err) {
		t.Fatalf("round created a review: %v", err)
	}
	actionReplace(t, opts.Path, []byte("# Plan\n\nChanged.\n"))
	r = inspect(t, opts, "Jo")
	if r.Baseline.State != "available" || r.Baseline.Entry != m.Entry.ID || r.Comparison == nil || len(r.New) != 0 {
		t.Fatalf("second round without review = %+v", r.Baseline)
	}
	// The locations of plaintext retained before initialization stay findable.
	history, pass := r.HistoryDirectory, r.PassFile
	if _, err := os.Stat(filepath.Join(history, "index")); err != nil || pass != passFile(t, opts, "Jo") {
		t.Fatalf("locations = %q %q: %v", history, pass, err)
	}
	// A review appearing after inspection makes the guard stale, and its new
	// binding has no pass.
	actionWrite(t, sidecar, []byte(`{"version":1,"document_id":"doc","threads":[]}`))
	if _, err := MarkReviewed(RoundOptions{Options: opts, Handle: "Jo"}, r.Guard); !errors.Is(err, ErrStaleGuard) {
		t.Fatalf("marked after a review appeared: %v", err)
	}
	if r := inspect(t, opts, "Jo"); r.Baseline.State != "missing" || r.DocumentID != "doc" || r.PassFile != "" || r.HistoryDirectory != "" {
		t.Fatalf("new review reused the earlier pass: %+v", r)
	}
	if _, err := os.Stat(pass); err != nil {
		t.Fatalf("earlier pass not retained privately: %v", err)
	}
}

func TestRoundCopyHasNoPass(t *testing.T) {
	opts := roundFile(t)
	mark(t, opts, "Jo")
	dir := filepath.Join(filepath.Dir(opts.Path), "copy")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	copied := Options{Path: filepath.Join(dir, "design.md")}
	for _, suffix := range []string{"", ".doct.json"} {
		data, err := os.ReadFile(opts.Path + suffix)
		if err != nil {
			t.Fatal(err)
		}
		actionWrite(t, copied.Path+suffix, data)
	}
	if r := inspect(t, copied, "Jo"); r.Baseline.State != "missing" {
		t.Fatalf("copy used the original pass: %+v", r.Baseline)
	}
	// An editor's save by rename at the same binding keeps the pass.
	actionReplace(t, opts.Path, []byte(roundSource))
	if r := inspect(t, opts, "Jo"); r.Baseline.State != "available" {
		t.Fatalf("rename save lost the pass: %+v", r.Baseline)
	}
}

func TestRoundImages(t *testing.T) {
	opts := actionFile(t, "![Map][map]\n\n[map]: map.svg\n")
	image := filepath.Join(filepath.Dir(opts.Path), "map.svg")
	mediaFile(t, image, mediaDrawing)
	granted := Options{Path: opts.Path, Assets: []string{"map.svg"}}
	launch := inspect(t, granted, "Jo")
	m, err := MarkReviewed(RoundOptions{Options: granted, Handle: "Jo"}, launch.Guard)
	if err != nil || len(m.Entry.Images) != 1 {
		t.Fatalf("mark with image = %+v, %v", m, err)
	}
	mediaFile(t, image, strings.Replace(mediaDrawing, `width="20"`, `width="25"`, 1))
	r := inspect(t, granted, "Jo")
	if c := r.Comparison; c == nil || c.Before.Revision != c.After.Revision || len(c.Hunks) != 0 || len(c.ImageChanges) != 1 || c.ImageChanges[0].Change != "changed" {
		t.Fatalf("image-only round = %+v", r.Comparison)
	}
	if c := inspect(t, opts, "Jo").Comparison; c == nil || c.ImageChanges[0].Change != "unavailable" {
		t.Fatalf("ungranted image round = %+v", c)
	}
	if _, err := InspectRound(RoundOptions{Options: granted, Handle: "Jo", Images: launch.Current.Assets}); err == nil {
		t.Fatal("accepted both grant names and launch snapshots")
	}
}

func TestRoundLaunchImages(t *testing.T) {
	opts := roundFile(t)
	actionReplace(t, opts.Path, []byte(roundSource+"\n![Map](map.svg) ![Other](other.svg)\n"))
	dir := filepath.Dir(opts.Path)
	for _, name := range []string{"map.svg", "other.svg", "unused.svg"} {
		mediaFile(t, filepath.Join(dir, name), mediaDrawing)
	}
	// The pass has evidence for other.svg, but the terminal does not.
	before := mark(t, Options{Path: opts.Path, Assets: []string{"map.svg", "other.svg"}}, "Jo")
	drawing := strings.Replace(mediaDrawing, `width="20"`, `width="25"`, 1)
	image := filepath.Join(dir, "map.svg")
	actionReplace(t, image, []byte(drawing))
	names := []string{"unused.svg", "map.svg"}
	images, err := portable.Images(opts.Path, names)
	if err != nil {
		t.Fatal(err)
	}
	terminal := RoundOptions{Options: opts, Handle: "Jo", Images: images}
	disk := Options{Path: opts.Path, Assets: names}
	launch := inspect(t, disk, "Jo")
	want := []Image{mediaEvidence("map.svg", drawing)}
	stale := func(t *testing.T) {
		t.Helper()
		r, err := InspectRound(terminal)
		if err != nil || r.Guard != launch.Guard || r.Baseline.Entry != before.Entry.ID || len(r.Work) != 1 {
			t.Fatalf("lost launch observation: baseline %+v, work %+v, error %v", r.Baseline, r.Work, err)
		}
		if !slices.Equal(r.Current.Images, want) || len(r.Current.Assets) != 1 || r.Current.Assets["map.svg"] != images["map.svg"] {
			t.Fatalf("expected only launch map evidence, got %+v", r.Current.Images)
		}
		if c := r.Comparison; c == nil || len(c.ImageChanges) != 2 || c.ImageChanges[0].Change != "changed" || c.ImageChanges[1].Change != "unavailable" {
			t.Fatalf("wrong launch image comparison: %+v", c)
		}
		if _, err := MarkReviewed(terminal, r.Guard); !errors.Is(err, ErrStaleGuard) {
			t.Fatalf("stale mark: %v", err)
		}
		actionHistory(t, opts, "checkpoint")
	}
	actionReplace(t, image, []byte(mediaDrawing))
	t.Run("replaced", stale)
	if err := os.Remove(image); err != nil {
		t.Fatal(err)
	}
	t.Run("removed", stale)
	actionWrite(t, image, []byte(drawing))
	unused := filepath.Join(dir, "unused.svg")
	actionReplace(t, unused, []byte(drawing))
	t.Run("unreferenced grant changed", stale)
	actionReplace(t, unused, []byte(mediaDrawing))
	// A refused mark didn't move the pass. All grants match again, so the
	// same guard can mark, retaining only images the source references.
	m, err := MarkReviewed(terminal, launch.Guard)
	if err != nil || !m.Checkpointed || !slices.Equal(m.Entry.Images, want) {
		t.Fatalf("mark with matching images: %+v, %v", m, err)
	}
	if r := inspect(t, disk, "Jo"); r.Baseline.Entry != m.Entry.ID {
		t.Fatalf("wrong baseline after mark: %+v", r.Baseline)
	}
}

func TestRoundRechecksImageGrants(t *testing.T) {
	opts := actionFile(t, "![A](a.svg) ![B](b.svg)\n")
	opts.Assets = []string{"a.svg", "b.svg"}
	for _, name := range opts.Assets {
		mediaFile(t, filepath.Join(filepath.Dir(opts.Path), name), mediaDrawing)
	}
	_, err := observe(opts, func(l *live) (Round, error) {
		obs, err := observeRound(l, RoundOptions{Options: opts, Handle: "Jo"}, false)
		if err != nil {
			t.Fatal(err)
		}
		// A non-cooperating writer replaces the first grant while the
		// inspected round is still being assembled.
		changed := strings.Replace(mediaDrawing, `width="20"`, `width="25"`, 1)
		actionReplace(t, filepath.Join(filepath.Dir(opts.Path), "a.svg"), []byte(changed))
		return obs.round(opts.Path)
	})
	if err == nil {
		t.Fatal("returned a round with obsolete image evidence")
	}
}

func roundLedger(t *testing.T, opts Options) *ledger {
	t.Helper()
	l, err := observe(opts, func(l *live) (*ledger, error) { return openLedger(l.binding) })
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// seedHistory fills an existing ledger with checkpoints of the current file:
// payloads with their real stamps and one checksummed index, as publication
// leaves them, without one synced publication per entry.
func seedHistory(t *testing.T, opts Options, count int) {
	t.Helper()
	l := roundLedger(t, opts)
	data, err := os.ReadFile(opts.Path)
	if err != nil {
		t.Fatal(err)
	}
	idx := l.index
	for len(idx.Records) < count {
		r := observation(reserveIDs()[0], "checkpoint", "", snapshot{Markdown: data})
		path := filepath.Join(l.directory, r.ID)
		actionWrite(t, path, data)
		var st unix.Stat_t
		if err := unix.Lstat(path, &st); err != nil {
			t.Fatal(err)
		}
		r.Stamp = stamp(&st)
		idx.Records = append(idx.Records, r)
	}
	encoded, err := idx.encode()
	if err != nil {
		t.Fatal(err)
	}
	actionReplace(t, filepath.Join(l.directory, "index"), encoded)
}

func TestRoundHistoryFull(t *testing.T) {
	opts := roundFile(t)
	first := mark(t, opts, "Jo")
	seedHistory(t, opts, maxEntries)
	h := actionHistory(t, opts, slices.Repeat([]string{"checkpoint"}, maxEntries)...)
	pass, err := os.ReadFile(passFile(t, opts, "Jo"))
	if err != nil {
		t.Fatal(err)
	}
	actionReplace(t, opts.Path, []byte("# Plan\n\nChanged.\n"))
	_, err = MarkReviewed(RoundOptions{Options: opts, Handle: "Jo"}, inspect(t, opts, "Jo").Guard)
	if !errors.Is(err, ErrHistoryFull) {
		t.Fatalf("mark beyond history limit: %v", err)
	}
	if after, _ := os.ReadFile(passFile(t, opts, "Jo")); string(after) != string(pass) {
		t.Fatal("refused mark replaced the pass")
	}
	if r := inspect(t, opts, "Jo"); r.Baseline.State != "available" || r.Baseline.Entry != first.Entry.ID {
		t.Fatalf("previous pass no longer applies: %+v", r.Baseline)
	}
	if after := actionHistory(t, opts, slices.Repeat([]string{"checkpoint"}, maxEntries)...); after.Entries[0].ID != h.Entries[0].ID {
		t.Fatal("refused mark pruned history")
	}
}

// A writer killed while staging a checkpoint leaves unpublished files. A mark
// that needs a new checkpoint refuses without touching them or the pass.
func TestRoundIncompleteStaging(t *testing.T) {
	opts := roundFile(t)
	first := mark(t, opts, "Jo")
	l := roundLedger(t, opts)
	staged := map[string]string{l.index.Next[0]: "partial payload", "preparing": "partial index"}
	for name, data := range staged {
		actionWrite(t, filepath.Join(l.directory, name), []byte(data))
	}
	intact := func() {
		t.Helper()
		for name, data := range staged {
			if got, err := os.ReadFile(filepath.Join(l.directory, name)); err != nil || string(got) != data {
				t.Fatalf("staging %s changed: %q %v", name, got, err)
			}
		}
	}
	pass, err := os.ReadFile(passFile(t, opts, "Jo"))
	if err != nil {
		t.Fatal(err)
	}
	actionReplace(t, opts.Path, []byte("# Plan\n\nChanged.\n"))
	r := inspect(t, opts, "Jo")
	if r.Baseline.State != "available" || r.Baseline.Entry != first.Entry.ID {
		t.Fatalf("round with incomplete staging = %+v", r.Baseline)
	}
	if _, err := MarkReviewed(RoundOptions{Options: opts, Handle: "Jo"}, r.Guard); !errors.Is(err, ErrHistoryBlocked) {
		t.Fatalf("mark over incomplete staging: %v", err)
	}
	intact()
	if after, _ := os.ReadFile(passFile(t, opts, "Jo")); string(after) != string(pass) {
		t.Fatal("blocked mark replaced the pass")
	}
	if h := actionHistory(t, opts, "checkpoint"); !h.IncompleteStaging || h.Recovery == "" {
		t.Fatalf("history hides the incomplete staging: %+v", h)
	}
	// An already committed matching entry needs no new checkpoint.
	actionReplace(t, opts.Path, []byte(roundSource))
	if m := mark(t, opts, "Jo"); m.Checkpointed || m.Entry.ID != first.Entry.ID {
		t.Fatalf("reusable mark = %+v", m)
	}
	intact()
}

func roundThread(id string, messages ...string) review.Thread {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	t := review.Thread{ID: id, Author: "Jo", CreatedAt: at, Status: "open", OriginalQuote: "beta", Messages: []review.Message{}}
	for _, m := range messages {
		t.Messages = append(t.Messages, review.Message{ID: m, Author: "Jo", CreatedAt: at, Body: "body " + m})
	}
	return t
}

func TestRoundThreadIDBudget(t *testing.T) {
	opts := roundFile(t)
	f := roundReview(t, opts)
	th := &f.Threads[0]
	th.ID = strings.Repeat("a", 16<<10)
	roundSave(t, opts, f)
	mark(t, opts, "Jo")
	before := inspect(t, opts, "Jo")
	for i := range 1024 {
		m := th.Messages[0]
		m.ID = "reply" + strconv.Itoa(i)
		th.Messages = append(th.Messages, m)
	}
	// The new replies alone fit exactly. One changed record pushes the
	// combined output over the limit, even though the sidecar is small.
	th.Messages[0].Body = "edited"
	roundSave(t, opts, f)
	o := RoundOptions{Options: opts, Handle: "Jo"}
	r, err := InspectRound(o)
	if err == nil || !strings.Contains(err.Error(), "thread ID") || r.Guard != "" || len(r.New)+len(r.Changed) != 0 {
		t.Fatalf("over-budget inspection returned %d new, %d changed, error %v", len(r.New), len(r.Changed), err)
	}
	if _, err := MarkReviewed(o, before.Guard); !errors.Is(err, ErrStaleGuard) {
		t.Fatalf("old guard: %v", err)
	}
	// A guard issued before the output limit was enforced is still bound
	// to this exact observation. Even that guard must not replace the pass.
	obs, err := observe(opts, func(l *live) (*roundObservation, error) {
		return observeRound(l, o, true)
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := MarkReviewed(o, obs.guard); err == nil || !strings.Contains(err.Error(), "thread ID") {
		t.Fatalf("over-budget mark: %v", err)
	}
	th.Messages = th.Messages[:len(th.Messages)-1]
	roundSave(t, opts, f)
	r = inspect(t, opts, "Jo")
	if len(r.New) != 1023 || len(r.Changed) != 1 || r.New[0].ThreadID != th.ID || r.Changed[0].ID != th.Messages[0].ID {
		t.Fatal("lost visible discussion at the exact output limit")
	}
	// Without a verified entry there is no list to print. Keep the usual
	// recovery path and charge only actual changes after a fresh mark.
	if err := os.Rename(r.HistoryDirectory, r.HistoryDirectory+".aside"); err != nil {
		t.Fatal(err)
	}
	roundReply(t, opts, "another reply")
	if r := inspect(t, opts, "Jo"); r.Baseline.State != "unavailable" || len(r.Work) != 1 {
		t.Fatal("an unavailable baseline blocked current work")
	}
	mark(t, opts, "Jo")
	if r := inspect(t, opts, "Jo"); r.Baseline.State != "available" || len(r.New)+len(r.Changed) != 0 {
		t.Fatal("a fresh pass charged unchanged records to the output budget")
	}
}

func TestRoundProposalStates(t *testing.T) {
	th := roundThread("A", "a1")
	th.Suggestions = []review.Suggestion{{ID: "legacy", Status: "pending"}}
	pass := RecordFingerprints([]review.Thread{th})
	th.Suggestions[0].Status = "accepted"
	th.Suggestions = append(th.Suggestions, review.Suggestion{ID: "later", Status: "pending"})
	added, changed, err := pass.Classify([]review.Thread{th})
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 1 || added[0].ID != "later" || added[0].Status != "pending" || added[0].Result != "" || added[0].AppliedRevision != "" {
		t.Errorf("new proposal: %+v", added)
	}
	if len(changed) != 1 || changed[0].ID != "legacy" || changed[0].Status != "accepted" || changed[0].Result != "unknown" || changed[0].AppliedRevision != "" {
		t.Errorf("legacy acceptance: %+v", changed)
	}
}

func TestRoundClassifyRecords(t *testing.T) {
	a := roundThread("A", "a1")
	a.Suggestions = []review.Suggestion{
		{ID: "s1", Author: "Lee", Status: "accepted", AppliedRevision: "sha256:" + strings.Repeat("1", 64)},
		{ID: "s2", Author: "Lee", Status: "pending"},
	}
	threads := []review.Thread{a, roundThread("B", "b1"), roundThread("C", "c1", "c2")}
	threads[2].Deleted = true
	pass := RecordFingerprints(threads)
	if pass.Len() != 6 {
		t.Fatalf("fingerprinted %d visible records", pass.Len())
	}
	check := func(name string, threads []review.Thread, added, changed []string) {
		t.Helper()
		n, c, err := pass.Classify(threads)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(ids(n), added) || !slices.Equal(ids(c), changed) {
			t.Fatalf("%s: new %v changed %v, want %v %v", name, ids(n), ids(c), added, changed)
		}
	}
	check("unchanged", threads, []string{}, []string{})

	next := slices.Clone(threads)
	next[0].Messages = append(slices.Clone(next[0].Messages),
		review.Message{ID: "a2", Author: "Agent", Body: "fixed"},
		review.Message{ID: "a3", Author: "Agent", Body: "addressed", Address: &review.Address{MessageID: "a1"}})
	check("reply beside an old decision", next, []string{"a2", "a3"}, []string{})
	n, _, err := pass.Classify(next)
	if err != nil {
		t.Fatal(err)
	}
	if n[1].Kind != "address" || n[1].ThreadID != "A" {
		t.Fatalf("address evidence = %+v", n[1])
	}

	next[0].Messages[0].Body = "edited"
	next[0].Suggestions = slices.Clone(next[0].Suggestions)
	next[0].Suggestions[1].Status = "rejected"
	check("edit and rejection", next, []string{"a2", "a3"}, []string{"a1", "s2"})

	// Records withdrawn or hidden since the pass are neither listed nor
	// counted, and restoring them unchanged (threads itself) lists nothing.
	// C was hidden when the pass was marked, so restoring it is new.
	removed := slices.Clone(threads)
	removed[0].Messages = slices.Clone(removed[0].Messages)
	removed[0].Messages[0].Deleted = true
	removed[1].Deleted = true
	removed[2].Deleted = false
	check("withdrawn, hidden and restored", removed, []string{"C", "c1", "c2"}, []string{})
	resolved := slices.Clone(threads)
	resolved[1].Status = "resolved"
	check("resolved", resolved, []string{}, []string{"B"})
	if n, c, err := (Fingerprints{}).Classify(nil); err != nil || n == nil || c == nil {
		t.Fatal("empty classification must be empty lists")
	}

	data, err := json.Marshal(pass)
	if err != nil {
		t.Fatal(err)
	}
	var back Fingerprints
	if err := json.Unmarshal(data, &back); err != nil || !slices.Equal(back.list, pass.list) {
		t.Fatalf("round trip: %v", err)
	}
	if strings.Contains(string(data), "body") || strings.Contains(string(data), "Lee") {
		t.Fatal("fingerprints disclose records")
	}
	reversed := slices.Clone(pass.list)
	slices.Reverse(reversed)
	for _, bad := range [][]string{nil, reversed, {pass.list[0], pass.list[0]}, {strings.ToUpper(pass.list[0])}, {pass.list[0][:64]}} {
		if bad != nil {
			if _, err := json.Marshal(Fingerprints{list: bad}); err == nil {
				t.Fatal("encoded fingerprints that cannot be restored")
			}
		}
		data, _ := json.Marshal(bad)
		if json.Unmarshal(data, &back) == nil {
			t.Fatalf("accepted invalid fingerprints %v", bad)
		}
	}
}

// Reading rounds, checkpoints and ordinary saves never create or move a pass.
func TestRoundNoImplicitPass(t *testing.T) {
	opts := roundFile(t)
	inspect(t, opts, "Jo")
	actionCheckpoint(t, opts)
	if _, err := Compare(opts, "current", "current"); err != nil {
		t.Fatal(err)
	}
	if r := inspect(t, opts, "Jo"); r.Baseline.State != "missing" {
		t.Fatalf("implicit pass: %+v", r.Baseline)
	}
	m := mark(t, opts, "Jo")
	if m.Checkpointed {
		t.Fatal("mark ignored a matching checkpoint")
	}
	e, err := OpenEditor(opts)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Save([]byte("# Plan\n\nSaved.\n")); err != nil {
		t.Fatal(err)
	}
	if r := inspect(t, opts, "Jo"); r.Baseline.Entry != m.Entry.ID {
		t.Fatalf("save advanced the pass: %+v", r.Baseline)
	}
	// Rounds exist only for trusted local files, never session URLs.
	url := RoundOptions{Options: Options{Path: "https://example.test/s/design.md"}, Handle: "Jo"}
	if _, err := InspectRound(url); err == nil {
		t.Fatal("inspected a round over a URL")
	}
	if _, err := MarkReviewed(url, m.Entry.ID); err == nil {
		t.Fatal("marked a pass over a URL")
	}
}
