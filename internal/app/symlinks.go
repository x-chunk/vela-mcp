package app

import (
	"context"
	"strings"

	"go.xchunk.org/vela/api"
)

// SymlinkResult reports a single new symlink.
type SymlinkResult struct {
	Object  *api.Object `json:"object"`
	Created bool        `json:"created"`
}

// symlinkRequest validates metadata for new symlinks. Like new files, they
// default to private; other omitted fields are copied from the source by Vela.
// Content type cannot be set because a symlink has no content of its own.
func symlinkRequest(source, p string, m Metadata) (api.CreateSymlinkRequest, error) {
	if m.ContentType != "" {
		return api.CreateSymlinkRequest{}, invalid("content_type cannot be set on a symlink; it follows the target")
	}
	o, err := m.options()
	if err != nil {
		return api.CreateSymlinkRequest{}, err
	}
	if o.ClearExpiry {
		return api.CreateSymlinkRequest{}, invalid("expires_at must be a future time or duration for a new symlink")
	}
	v := o.Visibility
	if v == "" {
		v = api.Private
	}
	req := api.CreateSymlinkRequest{Source: source, Path: p, Visibility: &v, Title: o.Title, Description: o.Description, ExpiresAt: o.ExpiresAt}
	if o.Tags != nil {
		req.Tags = &o.Tags
	}
	if o.Disposition != "" {
		req.Disposition = &o.Disposition
	}
	return req, nil
}

// CreateSymlink links a new path to an existing file. It never overwrites:
// replacing would retarget a symlink or trash a file at the destination.
func (w *Workspace) CreateSymlink(ctx context.Context, source, p string, m Metadata) (*SymlinkResult, error) {
	source, err := w.object(source, api.ScopeRO)
	if err != nil {
		return nil, err
	}
	p, err = w.object(p, api.ScopeRW)
	if err != nil {
		return nil, err
	}
	if source == p {
		return nil, invalid("source and path must differ")
	}
	req, err := symlinkRequest(source, p, m)
	if err != nil {
		return nil, err
	}
	obj, created, err := w.gateway.CreateSymlink(ctx, req)
	if err != nil {
		return nil, err
	}
	return &SymlinkResult{obj, created}, nil
}

// CreateSymlinkTree links every file under a source directory to the same
// relative path under a destination directory in one Vela transaction.
func (w *Workspace) CreateSymlinkTree(ctx context.Context, source, p string, m Metadata) (*api.SymlinkTreeResponse, error) {
	source, err := w.directory(source, api.ScopeRO, false)
	if err != nil {
		return nil, err
	}
	p, err = w.directory(p, api.ScopeRW, false)
	if err != nil {
		return nil, err
	}
	if source == "" || p == "" || strings.HasPrefix(p, source) {
		return nil, invalid("cannot link the root or link a directory into itself")
	}
	req, err := symlinkRequest(source, p, m)
	if err != nil {
		return nil, err
	}
	return w.gateway.CreateSymlinkTree(ctx, req)
}
