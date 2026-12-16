//go:build linux || darwin

package e2e

import "testing"

func TestReferenceTypedSelections(t *testing.T) {
	privatePreferences(t)
	const asset = "PrivateLayout.png"
	const statement = "A --> B --> C"
	d := newDraft(t, flowStart+statement+"\n```\n\n![PrivateLabel]("+asset+")\n")
	d.writeFixture(t, asset, planPNG(t, 8))
	text := d.json(t, "comment", path, "--quote", statement, "--body", "UnrelatedThread", "--json")
	view := decode[artifactListing](t, d.ok(t, "artifacts", path, "--asset", asset, "--json"))
	flow := choice(t, d.source, view.Artifacts, "flowchart", statement)
	var edges []artifactChoice
	for _, element := range flow.Elements {
		if element.Kind == "edge" && d.source[element.Start:element.End] == statement {
			edges = append(edges, element)
		}
	}
	if len(edges) != 2 {
		t.Fatalf("expected two edges on the same bytes: %+v", flow.Elements)
	}
	image := choice(t, d.source, view.Artifacts, "image", asset)
	for _, pair := range []struct {
		name          string
		first, second artifactChoice
	}{
		{"edge", edges[0], edges[1]},
		{"region", regionChoice(t, image, 0), regionChoice(t, image, 5000)},
	} {
		t.Run(pair.name, func(t *testing.T) {
			post := func(c artifactChoice) response {
				t.Helper()
				return d.json(t, append(view.args(t, c, "PrivateQuestion"), "--asset", asset, "--author", "PrivateAuthor")...)
			}
			post(pair.first)
			selected := post(pair.second)
			id := selected.Thread.ID
			ref := d.reference(t, selected)
			if pair.name == "region" {
				boundaryDraft(t, d, selected, id)
				d.ok(t, "author", "--set", "PreferenceOnly")
				t.Setenv("DOCT_TOKEN", "CredentialOnly")
				other := text.Thread
				d.ok(t, "delete-thread", path, other.ID, "--guard", other.control(t, other.ID).Guard)
			}
			line := d.reference(t, selected)
			exclude(t, line, asset, image.Image["sha256"].(string), "PrivateLabel", "PrivateQuestion", "PrivateAuthor", "UnrelatedThread", "UnsentDraft", "PreferenceOnly", "CredentialOnly")
			if line != ref {
				t.Fatal("private state or unrelated discussion changed the reference")
			}
			got := decode[artifactResult](t, d.ok(t, "follow", path, ref, "--json")).Thread
			got.original(t, pair.second, d.source, view.Revision)
			if got.ID != id {
				t.Fatalf("expected second %s, got %s", pair.name, got.ID)
			}
			if pair.name == "region" {
				got.Location.check(t, "detached", 0, 0) // No inherited image grant.
			} else {
				got.Location.check(t, "attached", pair.second.Start, pair.second.End)
			}

			// Keep every ID and all quoted bytes; replace only the structured
			// selection. Prove the substitute itself is valid and readable.
			review := decode[params](t, d.contents(t, referenceReview))
			threads := review["threads"].([]any)
			threads[len(threads)-1].(map[string]any)["target"] = pair.first.Target
			d.writeFixture(t, referenceReview, remoteJSON(t, review))
			fresh := d.reference(t, selected)
			decode[artifactResult](t, d.ok(t, "follow", path, fresh, "--json")).Thread.original(t, pair.first, d.source, view.Revision)
			exclude(t, d.reject(t, "follow", path, ref, "--json"), asset, "PrivateQuestion", "UnrelatedThread")
		})
	}
}

func TestReferenceSeparateFromWorkspaceAndMessageLinks(t *testing.T) {
	p := newLocalProject(t)
	v := p.doc(t, p.design, "comment", "--quote", "queue", "--body", "This one").response
	id, mid := v.Thread.ID, v.Thread.Messages[0].ID
	local := newDraft(t, localSource)
	local.writeFixture(t, referenceReview, p.contents(t, localDesign+".doct.json"))
	v.Path = path
	ref := local.reference(t, v)
	link := decode[response](t, p.ok(t, "link", localDesign, mid, "--json")).Link
	checkMessageLink(t, link, "", p.design, id, mid)
	if got := p.doc(t, p.design, "follow", link); got.ThreadID != id || got.MessageID != mid {
		t.Fatalf("message fragment resolved to the wrong destination: %+v", got)
	}
	p.reject(t, "follow", localDesign, link)
	p.reject(t, "workspace", ".", "doc", p.design, "follow", ref)
	p.reject(t, "workspace", ".", "doc", p.design, "reference", id)
	workspace := p.tools(t, p.design, "")
	workspace.denied(t, "follow", params{"document_id": p.design, "fragment": ref})
	workspace.denied(t, "reference", params{"document_id": p.design, "id": id})
	reader := local.mcp(t, "sam", "reader")
	reader.denied(t, "reference", params{"id": id})
	reader.denied(t, "follow", params{"fragment": ref})
	if got := local.json(t, "follow", path, ref, "--json"); got.Thread.ID != id {
		t.Fatalf("local reference unavailable on authorized copy: %+v", got)
	}
}
