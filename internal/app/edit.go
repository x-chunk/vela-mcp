package app

import (
	"context"
	"errors"

	"go.xchunk.org/vela/api"
)

// EditText applies exact text replacements to a stored file through Vela's
// PATCH /api/v1/content/{path}, which keeps the file's ID, links and
// metadata. rev, when positive, must be the current revision. The request
// shape is checked here so that a malformed call never reaches Vela.
func (w *Workspace) EditText(ctx context.Context, p string, edits []api.TextEdit, rev int64) (*api.TextEditResponse, error) {
	p, err := w.object(p, api.ScopeRW)
	if err != nil {
		return nil, err
	}
	if err = revision(rev); err != nil {
		return nil, err
	}
	req := api.TextEditRequest{Edits: edits}
	if err = req.Validate(); err != nil {
		return nil, invalid("%s", err)
	}
	res, err := w.gateway.EditText(ctx, p, req, rev)
	var ae *api.Error
	if errors.As(err, &ae) && ae.Code == api.CodeMethodNotAllowed {
		// Servers before v0.11.0 route only GET and PUT to content paths.
		return nil, invalid("the Vela server cannot edit text; edit_file requires Vela v0.11.0 or newer")
	}
	return res, err
}
