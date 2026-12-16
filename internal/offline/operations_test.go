//go:build linux || darwin

package offline

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func planWrite(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func planFixture(t *testing.T, source string) (work, hub string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	team := filepath.Join(root, "team")
	if err := os.Mkdir(team, 0700); err != nil {
		t.Fatal(err)
	}
	hub = filepath.Join(team, "plan.md")
	planWrite(t, hub, source)
	planWrite(t, hub+".doct.json", `{"version":1,"document_id":"plan-review","threads":[]}`)
	r, err := Checkout(hub, filepath.Join(root, "away"))
	if err != nil {
		t.Fatal(err)
	}
	return r.Work, hub
}

func wantPreview(t *testing.T, work, hub, state, deferral string) Result {
	t.Helper()
	r, err := Preview(work, hub)
	if err != nil || r.State != state || r.Deferral != deferral || r.Plan == "" {
		t.Fatalf("preview: %+v, %v; want %s, %s", r, err, state, deferral)
	}
	return r
}

func TestPlanPerTargetChoices(t *testing.T) {
	work, hub := planFixture(t, "old\nseparator\nold\n")
	planWrite(t, work, "mine\nseparator\nmine\n")
	planWrite(t, hub, "team\nseparator\nteam\n")
	p := wantPreview(t, work, hub, "conflicts", "none")
	if len(p.Conflicts) != 2 {
		t.Fatalf("wanted two targets: %+v", p.Conflicts)
	}
	a, b := p.Conflicts[0].ID, p.Conflicts[1].ID
	if a == b || a == "" || b == "" {
		t.Fatalf("indistinguishable decisions: %+v", p.Conflicts)
	}
	for range 2 {
		if _, err := Defer(work, hub, p.Plan); err != nil {
			t.Fatal(err)
		}
	}
	for _, bad := range []map[string]string{
		nil, {a: "hub"}, {a: "work", b: "other"}, {a: "work", "unknown": "hub"},
		{a: "work", b: "hub", "extra": "work"},
	} {
		if r, err := Apply(work, hub, p.Plan, bad); err == nil || r.State != "" {
			t.Fatalf("accepted %v: %+v, %v", bad, r, err)
		}
	}
	next := wantPreview(t, work, hub, "conflicts", "current")
	if next.Plan != p.Plan || len(next.Conflicts) != 2 || next.Conflicts[0].ID != a || next.Conflicts[1].ID != b {
		t.Fatal("deferring or rejecting a choice changed the inspected decisions")
	}
	if _, err := Apply(work, hub, p.Plan, map[string]string{b: "work", a: "hub"}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{work, hub} {
		if got, err := os.ReadFile(path); err != nil || string(got) != "team\nseparator\nmine\n" {
			t.Fatalf("%s: %q, %v", path, got, err)
		}
	}
	wantPreview(t, work, hub, "unchanged", "none")
}

func TestPlanBindsBothPairs(t *testing.T) {
	work, hub := planFixture(t, "old\n")
	planWrite(t, work, "mine\n")
	planWrite(t, hub, "team\n")
	p := wantPreview(t, work, hub, "conflicts", "none")
	if _, err := Defer(work, hub, p.Plan); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{work, hub, work + ".doct.json", hub + ".doct.json"} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		planWrite(t, path+".new", string(data))
		if err := os.Rename(path+".new", path); err != nil {
			t.Fatal(err)
		}
		choices := map[string]string{p.Conflicts[0].ID: "hub"}
		if r, err := Defer(work, hub, p.Plan); !errors.Is(err, ErrStalePlan) || r.Plan != "" {
			t.Fatalf("deferred across replacement of %s: %+v, %v", path, r, err)
		}
		if r, err := Apply(work, hub, p.Plan, choices); !errors.Is(err, ErrStalePlan) || len(r.Conflicts) > 0 {
			t.Fatalf("stale apply at %s: %+v, %v", path, r, err)
		}
		p = wantPreview(t, work, hub, "conflicts", "stale")
		if _, err := Apply(work, hub, p.Plan, choices); err == nil {
			t.Fatalf("accepted foreign decision for replacement of %s", path)
		}
	}
}

func TestPlanRevertedDeferral(t *testing.T) {
	work, hub := planFixture(t, "old\n")
	planWrite(t, work, "mine\n")
	planWrite(t, hub, "team\n")
	p := wantPreview(t, work, hub, "conflicts", "none")
	if _, err := Defer(work, hub, p.Plan); err != nil {
		t.Fatal(err)
	}
	planWrite(t, work, "old\n")
	planWrite(t, hub, "old\n")
	clean := wantPreview(t, work, hub, "unchanged", "stale")
	if _, err := Defer(work, hub, clean.Plan); err == nil {
		t.Fatal("deferred a clean plan")
	}
	if _, err := Apply(work, hub, clean.Plan, map[string]string{p.Conflicts[0].ID: "hub"}); err == nil {
		t.Fatal("applied a choice to an unchanged plan")
	}
	wantPreview(t, work, hub, "unchanged", "stale")
	if r, err := Apply(work, hub, clean.Plan, nil); err != nil || r.State != "unchanged" {
		t.Fatalf("clear stale reminder: %+v, %v", r, err)
	}
	if got := wantPreview(t, work, hub, "unchanged", "none"); got.Plan != clean.Plan {
		t.Fatal("clearing the reminder replaced an endpoint or changed the common state")
	}
}
