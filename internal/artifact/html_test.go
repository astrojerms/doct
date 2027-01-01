package artifact

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/document"
)

func TestHTMLArtifactKeepsOriginalEvidenceAcrossRevisions(t *testing.T) {
	const figure = `<figure data-doct-artifact="panel"><figcaption>Écran</figcaption></figure>`
	const original = "\ufeff<h1>Écrans</h1>\r\n" + figure
	target := Target{Kind: "artifact", Artifact: Ref{Kind: "html-figure", Key: "id:panel"}}
	initial := Build("report.HTML", []byte(original), nil)
	placed(t, initial, target, figure)
	rev := document.Snapshot{Markdown: initial.source}.Revision()
	selected, err := initial.Select(target, rev)
	if err != nil || selected.Start != strings.Index(original, figure) || selected.Quote != figure {
		t.Fatalf("whole UTF-8 selection = %+v, %v", selected, err)
	}
	if err := initial.ValidateOriginal(target, selected); err != nil {
		t.Fatal(err)
	}
	wrongStart := selected
	wrongStart.Start--
	if err := initial.ValidateOriginal(target, wrongStart); err == nil {
		t.Fatal("original evidence was accepted at a different offset")
	}

	const changed = `<figure data-doct-artifact=panel><figcaption>Renamed · β</figcaption></figure>`
	moved := Build("report.htm", []byte(`<figure id=panel><figcaption>Écran</figcaption></figure>`+changed), nil)
	placed(t, moved, target, changed)
	if err := moved.ValidateOriginal(target, selected); err != nil {
		t.Fatalf("valid original quote rejected after editing and moving: %v", err)
	}

	for _, tc := range []struct{ name, source, state string }{
		{"removed", `<figure id=panel><figcaption>Écran</figcaption></figure>`, "detached"},
		{"renamed", strings.ReplaceAll(figure, "panel", "other"), "detached"},
		{"case changed", strings.ReplaceAll(figure, "panel", "Panel"), "detached"},
		{"type changed", `<table data-doct-artifact=panel><tr><td>Écran</td></tr></table>`, "detached"},
		{"duplicate figures", figure + changed, "ambiguous"},
		{"duplicate different types", figure + `<pre data-doct-artifact=panel>β</pre>`, "ambiguous"},
		{"duplicate unclosed", figure + `<figure data-doct-artifact=panel>Écran`, "ambiguous"},
		{"duplicate unsupported claimant", figure + `<div data-doct-artifact=panel>β</div>`, "ambiguous"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			next := Build("report.html", []byte(tc.source), nil)
			lost(t, next, target, tc.state)
			if err := next.ValidateOriginal(target, selected); err != nil {
				t.Fatalf("placement state erased valid original evidence: %v", err)
			}
			forged := anchor.Anchor{Revision: document.Snapshot{Markdown: next.source}.Revision(), Quote: figure}
			if err := next.ValidateOriginal(target, forged); err == nil {
				t.Fatal("original choice was accepted despite unavailability in its own revision")
			}
		})
	}
}

func TestHTMLArtifactEvidenceRequiresMatchingWholeElement(t *testing.T) {
	const valid = `<pre data-doct-artifact='code'><code>café</code></pre>`
	target := Target{Kind: "artifact", Artifact: Ref{Kind: "html-code", Key: "id:code"}}
	a := anchor.Anchor{Revision: document.Snapshot{Markdown: []byte(valid)}.Revision(), Quote: valid}
	if err := target.ValidateAnchor(a); err != nil {
		t.Fatal(err)
	}
	for _, quote := range []string{
		`<code>café</code>`,
		`<pre id=code>café</pre>`,
		`<pre data-doct-artifact=wrong>café</pre>`,
		`<figure data-doct-artifact=code>café</figure>`,
		`<pre data-doct-artifact=code>café`,
		`<pre data-doct-artifact=code>café</pre bogus>`,
		`<pre data-doct-artifact=code><div data-doct-artifact=code>café</div></pre>`,
		"\ufeff" + valid,
		valid + "\n",
	} {
		a.Quote = quote
		if target.ValidateAnchor(a) == nil {
			t.Errorf("accepted %q as evidence for %s", quote, target)
		}
	}
	const wire = `{"kind":"artifact","artifact":{"kind":"html-code","key":"id:code"}}`
	var decoded Target
	if err := json.Unmarshal([]byte(wire), &decoded); err != nil || decoded != target {
		t.Fatalf("wire target = %+v, %v", decoded, err)
	}
	for _, bad := range []string{
		strings.Replace(wire, "id:code", hash([]byte(valid)), 1),
		strings.Replace(wire, "id:code", "id:9wrong", 1),
		strings.Replace(wire, `"kind":"artifact"`, `"kind":"node","element":"code"`, 1),
		strings.Replace(wire, `"kind":"artifact"`, `"kind":"artifact","element":"code"`, 1),
	} {
		if err := json.Unmarshal([]byte(bad), &decoded); err == nil {
			t.Errorf("accepted invalid HTML target %s", bad)
		}
	}
}

func TestHTMLArtifactInventoryVerificationAndOverflow(t *testing.T) {
	const source = `<table data-doct-artifact=matrix><tr><td>β</td></tr></table>`
	idx := Build("report.html", []byte(source), nil)
	if len(idx.Entries()) != 1 || idx.Entries()[0].Target.IsZero() {
		t.Fatalf("missing selectable HTML table: %+v", idx.Entries())
	}
	if from, err := FromEntries("report.html", idx.source, idx.Entries()); err != nil {
		t.Fatal(err)
	} else {
		placed(t, from, idx.Entries()[0].Target, source)
	}
	bad := idx.Entries()[0]
	bad.End--
	if _, err := FromEntries("report.html", idx.source, []Entry{bad}); err == nil {
		t.Fatal("verified an inventory with a substituted HTML range")
	}
	if _, err := FromLegacyEntries("report.html", idx.source, idx.Entries()); err == nil {
		t.Fatal("legacy inventory accepted an HTML target")
	}
	if legacy, err := FromLegacyEntries("report.html", idx.source, nil); err != nil || len(legacy.Entries()) != 0 {
		t.Fatalf("legacy empty HTML inventory was rejected: %v", err)
	}

	var many strings.Builder
	many.WriteString(source)
	for i := range MaxArtifacts {
		fmt.Fprintf(&many, `<pre data-doct-artifact=extra_%d></pre>`, i)
	}
	lost(t, Build("report.html", []byte(many.String()+source), nil), idx.Entries()[0].Target, "detached")
}
