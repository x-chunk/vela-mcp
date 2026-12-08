package app

import (
	"context"
	"errors"
	"testing"

	"go.xchunk.org/vela/api"
)

type editGateway struct {
	Gateway
	path string
	req  api.TextEditRequest
	rev  int64
	err  error
}

func (g *editGateway) EditText(_ context.Context, p string, req api.TextEditRequest, rev int64) (*api.TextEditResponse, error) {
	g.path, g.req, g.rev = p, req, rev
	if g.err != nil {
		return nil, g.err
	}
	return &api.TextEditResponse{Object: api.Object{Path: p, Revision: rev + 1}, Changed: true, Edits: []api.TextEditResult{{Replacements: 1, StartLine: 1, EndLine: 1}}}, nil
}

func TestEditTextForwardsValidRequests(t *testing.T) {
	g := &editGateway{}
	w := workspace(g, api.ScopeRW, "notes/")
	edits := []api.TextEdit{{OldText: "a", NewText: "b"}}
	res, err := w.EditText(context.Background(), "/notes/a.md", edits, 4)
	if err != nil || !res.Changed || g.path != "notes/a.md" || g.rev != 4 || len(g.req.Edits) != 1 {
		t.Fatalf("EditText = %+v, %v; gateway saw %q %+v rev %d", res, err, g.path, g.req, g.rev)
	}
}

func TestEditTextRejectsBeforeCallingVela(t *testing.T) {
	cases := []struct {
		name  string
		scope api.Scope
		path  string
		edits []api.TextEdit
		rev   int64
	}{
		{"read-only key", api.ScopeRO, "notes/a.md", []api.TextEdit{{OldText: "a", NewText: "b"}}, 0},
		{"outside prefix", api.ScopeRW, "other/a.md", []api.TextEdit{{OldText: "a", NewText: "b"}}, 0},
		{"no edits", api.ScopeRW, "notes/a.md", nil, 0},
		{"empty old_text", api.ScopeRW, "notes/a.md", []api.TextEdit{{NewText: "b"}}, 0},
		{"negative revision", api.ScopeRW, "notes/a.md", []api.TextEdit{{OldText: "a", NewText: "b"}}, -1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := &editGateway{}
			_, err := workspace(g, tc.scope, "notes/").EditText(context.Background(), tc.path, tc.edits, tc.rev)
			if err == nil || g.path != "" {
				t.Fatalf("EditText = %v; gateway called with %q", err, g.path)
			}
		})
	}
}

func TestEditTextExplainsOldServers(t *testing.T) {
	g := &editGateway{err: &api.Error{Code: api.CodeMethodNotAllowed, Message: "method not allowed; allowed: GET, HEAD, PUT"}}
	_, err := workspace(g, api.ScopeRW, "").EditText(context.Background(), "a.md", []api.TextEdit{{OldText: "a", NewText: "b"}}, 0)
	var inv *Invalid
	if !errors.As(err, &inv) || inv.Message != "the Vela server cannot edit text; edit_file requires Vela v0.11.0 or newer" {
		t.Fatalf("EditText on an old server = %v", err)
	}
}
