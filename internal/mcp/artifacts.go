package mcp

import "github.com/astrojerms/doct/internal/technical"

// A workspace supplies document_id on every document tool and never grants
// images. Keep those differences visible to clients before they compose a call.
func commentTool(workspace bool) tool {
	t := define(commenter, "comment", "Start an immediate discussion. Supply either an exact quote (and start for repeats) or a target and revision from artifacts with the inspected document identity. Never supply a quote or start with a target.", []string{"body"}, "quote", "start")
	t.Input.Properties["target"] = targetProperty(workspace)
	passage := object{"target": false}
	typed := []string{"target", "revision"}
	if !workspace {
		t.Input.Properties["expected_document_id"] = object{"type": "string", "description": "For a target only: copy document_id from artifacts, including an empty string before initialization."}
		passage["expected_document_id"] = false
		typed = append(typed, "expected_document_id")
	}
	t.Input.OneOf = []object{
		{"required": []string{"quote"}, "properties": passage},
		{"required": typed, "properties": object{"quote": false, "start": false}},
	}
	return t
}

func targetProperty(workspace bool) object {
	key := object{"type": "string", "minLength": 1}
	ref := func(kinds ...string) object {
		return object{"type": "object", "additionalProperties": false, "required": []string{"kind", "key"},
			"properties": object{"kind": object{"type": "string", "enum": kinds}, "key": key}}
	}
	forms := []schema{{
		Type: "object", Required: []string{"kind", "artifact"},
		Properties: map[string]object{
			"kind": {"const": "artifact"}, "artifact": ref("flowchart", "sequence", "state", "er", "image", "code", "table"),
		},
	}, {
		Type: "object", Required: []string{"kind", "artifact"},
		Properties: map[string]object{
			"kind": {"const": "artifact"},
			"artifact": {"type": "object", "additionalProperties": false, "required": []string{"kind", "key"},
				"properties": object{
					"kind": object{"type": "string", "enum": []string{"html-figure", "html-table", "html-code"}},
					"key":  object{"type": "string", "pattern": "^id:[A-Za-z_][A-Za-z0-9_-]{0,63}$"},
				}},
		},
	}, {
		Type: "object", Required: []string{"kind", "artifact", "element"},
		Properties: map[string]object{
			"kind":     {"type": "string", "enum": []string{"node", "edge", "participant"}},
			"artifact": ref("flowchart", "sequence", "state", "er"), "element": key,
		},
	}, {
		Type: "object", Required: []string{"kind", "artifact", "element"},
		Properties: map[string]object{
			"kind": {"type": "string", "enum": []string{
				technical.D2Node, technical.D2Edge, technical.Equation, technical.ChartValue,
				technical.Operation, technical.Request, technical.Response,
			}},
			"artifact": ref("code"), "element": key,
		},
	}}
	if !workspace {
		offset := object{"type": "integer", "minimum": 0, "maximum": 9999}
		size := object{"type": "integer", "minimum": 1, "maximum": 10000}
		forms = append(forms, schema{
			Type: "object", Required: []string{"kind", "artifact", "image", "rect"},
			Properties: map[string]object{
				"kind": {"const": "region"}, "artifact": ref("image"),
				"image": {"type": "object", "additionalProperties": false, "required": []string{"path", "sha256"},
					"description": "Copy the image evidence returned by artifacts. A path never grants file access.",
					"properties":  object{"path": key, "sha256": object{"type": "string", "pattern": "^[0-9a-f]{64}$"}}},
				"rect": {"type": "object", "additionalProperties": false, "required": []string{"x", "y", "width", "height"},
					"description": "Basis points from the oriented image's top left. x + width and y + height must not exceed 10000.",
					"properties":  object{"x": offset, "y": offset, "width": size, "height": size}},
			},
		})
	}
	return object{"type": "object", "description": "Copy a selectable target from artifacts; never infer a key from display text.", "oneOf": forms}
}
