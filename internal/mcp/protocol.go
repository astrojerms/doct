package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/buildinfo"
	"github.com/astrojerms/doct/internal/session"
)

type object map[string]any
type fields map[string]json.RawMessage

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  object          `json:"result,omitzero"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    object `json:"data,omitempty"`
}

func invalidParams(message string) *rpcError {
	return &rpcError{Code: -32602, Message: message}
}

// Protocol objects contain camelCase names and extension metadata, unlike
// doct records. Preserve exact key spelling and reject duplicates rather than
// letting encoding/json merge fields (notably two sets of tool arguments).
func parseFields(data []byte) (fields, bool) {
	if data == nil {
		return nil, true // optional params or _meta
	}
	d := json.NewDecoder(bytes.NewReader(data))
	if start, err := d.Token(); err != nil || start != json.Delim('{') {
		return nil, false
	}
	f := make(fields)
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return nil, false
		}
		name := key.(string)
		var raw json.RawMessage
		if f[name] != nil || d.Decode(&raw) != nil {
			return nil, false
		}
		f[name] = raw
	}
	return f, true // the whole line has already passed json.Valid
}

func (f fields) only(names ...string) bool {
	for key := range f {
		if !slices.Contains(names, key) {
			return false
		}
	}
	return true
}

func text(raw json.RawMessage) string {
	var value string
	if len(raw) != 0 && raw[0] == '"' {
		_ = json.Unmarshal(raw, &value)
	}
	return value
}

// IDs are strings or integers. Keep the original token, not a float64.
func validID(id json.RawMessage) bool {
	return id[0] == '"' || ((id[0] == '-' || id[0] >= '0' && id[0] <= '9') && !bytes.ContainsAny(id, ".eE"))
}

func (s *server) handle(ctx context.Context, line []byte) *response {
	r := &response{JSONRPC: "2.0"}
	if !utf8.Valid(line) || !json.Valid(line) {
		r.Error = &rpcError{Code: -32700, Message: "parse error"}
		return r
	}
	envelope, ok := parseFields(line)
	id, method := envelope["id"], text(envelope["method"])
	if !ok || !envelope.only("jsonrpc", "id", "method", "params") ||
		text(envelope["jsonrpc"]) != "2.0" || method == "" || id != nil && !validID(id) {
		r.Error = &rpcError{Code: -32600, Message: "invalid request"}
		return r
	}
	params, ok := parseFields(envelope["params"])
	meta, metaOK := parseFields(params["_meta"])
	delete(params, "_meta")
	if id == nil {
		// A notification never gets a response and cannot invoke a tool.
		if ok && metaOK && method == "notifications/initialized" && s.legacy == negotiated && len(params) == 0 {
			s.legacy = initialized
		}
		return nil
	}
	r.ID = id
	if !ok || !metaOK {
		r.Error = invalidParams("expected unique fields in params and _meta objects")
		return r
	}
	modern := method == "server/discover" || meta[namespace+"protocolVersion"] != nil || meta[namespace+"clientCapabilities"] != nil
	if modern {
		if r.Error = checkVersion(meta); r.Error != nil {
			return r
		}
	}
	r.Result, r.Error = s.dispatch(ctx, method, params, modern)
	if modern && r.Error == nil {
		r.Result["resultType"] = "complete"
		r.Result["_meta"] = object{namespace + "serverInfo": serverInfo()}
	}
	return r
}

// Legacy clients negotiate once. Current clients supply version and capabilities
// per request; discovery is optional and does not initialize a legacy session.
type phase int

const (
	fresh phase = iota
	negotiated
	initialized

	namespace = "io.modelcontextprotocol/"
	current   = "2026-07-28"
	legacy    = "2025-11-25"
	previous  = "2025-06-18"
)

var (
	serverInfo = sync.OnceValue(func() object {
		return object{"name": "doct", "version": buildinfo.Version()}
	})
	capabilities = object{"tools": object{}}
	versions     = []string{current, legacy, previous}
)

func checkVersion(meta fields) *rpcError {
	version := text(meta[namespace+"protocolVersion"])
	caps, ok := parseFields(meta[namespace+"clientCapabilities"])
	if version == "" || !ok || caps == nil {
		return invalidParams("_meta requires protocolVersion and clientCapabilities")
	}
	if version != current {
		return &rpcError{Code: -32022, Message: "unsupported protocol version", Data: object{"supported": versions, "requested": version}}
	}
	return nil
}

func (s *server) dispatch(ctx context.Context, method string, params fields, modern bool) (object, *rpcError) {
	var tools []tool
	if method == "initialize" || method == "server/discover" || method == "tools/list" {
		if s.workspace != nil {
			tree, err := s.tree(ctx)
			if errors.Is(err, session.ErrSnapshotInterrupted) {
				return nil, &rpcError{Code: -32603, Message: workspaceReadInterrupted}
			}
			if err != nil {
				return nil, invalidParams("workspace unavailable; cannot discover tools")
			}
			if method == "tools/list" {
				tools = s.workspaceCatalog(tree.Documents)
			}
		} else {
			if s.access.Agent {
				if _, err := s.refresh(ctx); err != nil {
					return nil, invalidParams("agent session unavailable; cannot discover tools")
				}
			}
			if s.lease != nil && (s.throttle(ctx) != nil || s.lease.Store.Check(nil) != nil) {
				return nil, invalidParams("presentation unavailable; cannot discover tools")
			}
			tools = s.tools
		}
	}
	switch method {
	case "initialize":
		if modern || s.legacy != fresh {
			return nil, invalidParams("unexpected initialize")
		}
		version := text(params["protocolVersion"])
		info, validInfo := parseFields(params["clientInfo"])
		caps, validCaps := parseFields(params["capabilities"])
		if !params.only("protocolVersion", "clientInfo", "capabilities") || version == "" ||
			!validInfo || text(info["name"]) == "" || text(info["version"]) == "" || !validCaps || caps == nil {
			return nil, invalidParams("initialize requires protocolVersion, capabilities and clientInfo with name and version")
		}
		if version != previous {
			version = legacy
		}
		s.legacy = negotiated
		return object{"protocolVersion": version, "capabilities": capabilities, "serverInfo": serverInfo()}, nil
	case "server/discover":
		if len(params) != 0 {
			return nil, invalidParams("server/discover takes only _meta")
		}
		return object{"supportedVersions": versions, "capabilities": capabilities}, nil
	case "ping":
		if len(params) != 0 {
			return nil, invalidParams("ping takes no arguments")
		}
		return object{}, nil
	case "tools/list", "tools/call":
		if !modern && s.legacy != initialized {
			return nil, invalidParams("complete initialization or send per-request MCP metadata")
		}
		if method == "tools/call" {
			return s.call(ctx, params)
		}
		if len(params) != 0 {
			return nil, invalidParams("tools/list takes no cursor; all tools fit on one page")
		}
		return object{"tools": tools}, nil
	default:
		return nil, &rpcError{Code: -32601, Message: "method not found"}
	}
}
