package mcpserver

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.xchunk.org/vela-mcp/internal/access"
	"go.xchunk.org/vela-mcp/internal/app"
	"go.xchunk.org/vela-mcp/internal/catalog"
	"go.xchunk.org/vela/api"
)

// editGateway answers EditText with a canned response or error.
type editGateway struct {
	app.Gateway
	req api.TextEditRequest
	rev int64
	err error
}

func (g *editGateway) Open(context.Context, access.Credential) (app.Gateway, error) { return g, nil }

func (g *editGateway) EditText(_ context.Context, p string, req api.TextEditRequest, rev int64) (*api.TextEditResponse, error) {
	g.req, g.rev = req, rev
	if g.err != nil {
		return nil, g.err
	}
	return &api.TextEditResponse{
		Object:  api.Object{ID: "01k0000000000000000000000a", Path: p, Size: 12, Revision: 8, SHA256: "abc", ContentType: "text/markdown"},
		Changed: true,
		Edits:   []api.TextEditResult{{Replacements: 1, StartLine: 2, EndLine: 3}},
	}, nil
}

func editSession(t *testing.T, g *editGateway) *mcp.ClientSession {
	t.Helper()
	svc := &app.Service{
		Resolver: access.Static{Identity: access.Identity{Subject: "edit", Scope: api.ScopeRW, Credential: access.NewCredential("fixture-only")}},
		Gateways: g,
	}
	return connect(t, New(svc, catalog.Defaults(), time.Second))
}

func TestEditFileIsEnabledByDefault(t *testing.T) {
	session := editSession(t, &editGateway{})
	listed, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range listed.Tools {
		if tool.Name != "edit_file" {
			continue
		}
		if tool.Annotations.ReadOnlyHint || tool.Annotations.DestructiveHint == nil || !*tool.Annotations.DestructiveHint {
			t.Fatalf("edit_file annotations = %+v; want a destructive write", tool.Annotations)
		}
		b, _ := json.Marshal(tool.InputSchema)
		for _, want := range []string{`"maxItems":64`, `"minItems":1`, `"old_text"`, `"replace_all"`, `"required":["path","edits"]`} {
			if !strings.Contains(string(b), want) {
				t.Errorf("edit_file schema lacks %s: %s", want, b)
			}
		}
		return
	}
	t.Fatal("edit_file is not registered by default")
}

func TestEditFileResult(t *testing.T) {
	g := &editGateway{}
	session := editSession(t, g)
	args := map[string]any{
		"path":              "notes/todo.md",
		"expected_revision": 7,
		"edits":             []any{map[string]any{"old_text": "- [ ] deploy", "new_text": "- [x] deploy"}},
	}
	data := retrievalData(t, retrievalCall(t, session, "edit_file", args))
	if g.rev != 7 || len(g.req.Edits) != 1 || g.req.Edits[0].OldText != "- [ ] deploy" {
		t.Fatalf("gateway saw %+v at revision %d", g.req, g.rev)
	}
	if data["path"] != "notes/todo.md" || data["revision"] != float64(8) || data["size"] != float64(12) || data["changed"] != true {
		t.Fatalf("concise result = %v", data)
	}
	if _, ok := data["object"]; ok {
		t.Fatal("concise result carries the full object")
	}
	edits := data["edits"].([]any)[0].(map[string]any)
	if edits["start_line"] != float64(2) || edits["end_line"] != float64(3) || edits["replacements"] != float64(1) {
		t.Fatalf("edit ranges = %v", edits)
	}
	args["response_format"] = "detailed"
	data = retrievalData(t, retrievalCall(t, session, "edit_file", args))
	if obj, ok := data["object"].(map[string]any); !ok || obj["sha256"] != "abc" {
		t.Fatalf("detailed result = %v", data)
	}
}

func TestEditFileFailuresCarryRecovery(t *testing.T) {
	for code, want := range map[api.ErrorCode]string{
		api.CodeEditNotFound:    "copy old_text exactly",
		api.CodeEditAmbiguous:   "replace_all",
		api.CodeNotText:         "binary",
		api.CodePayloadTooLarge: "max_create_bytes",
	} {
		t.Run(string(code), func(t *testing.T) {
			g := &editGateway{err: &api.Error{Code: code, Message: "failed", Details: map[string]any{"edit_index": 0}}}
			res, err := editSession(t, g).CallTool(context.Background(), &mcp.CallToolParams{Name: "edit_file", Arguments: map[string]any{
				"path": "a.md", "edits": []any{map[string]any{"old_text": "a", "new_text": "b"}},
			}})
			if err != nil || !res.IsError {
				t.Fatalf("call = %+v, %v; want a tool error", res, err)
			}
			detail := res.StructuredContent.(map[string]any)["error"].(map[string]any)
			if detail["code"] != string(code) || !strings.Contains(detail["recovery"].(string), want) {
				t.Fatalf("error = %v; want recovery mentioning %q", detail, want)
			}
		})
	}
}
