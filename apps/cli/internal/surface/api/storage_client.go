package api

import (
	"context"
	"strconv"
)

// Storage is GET /v1/storage: the smithy home by kind, with the archived sessions older than days.
func (c *Client) Storage(ctx context.Context, days int) (StorageReport, error) {
	var r StorageReport
	return r, c.call(ctx, "GET", "/v1/storage?days="+strconv.Itoa(days), nil, &r)
}

// StorageClean is POST /v1/storage/clean; days only counts for the sessions action.
func (c *Client) StorageClean(ctx context.Context, action string, days int) (StorageFreed, error) {
	var f StorageFreed
	return f, c.call(ctx, "POST", "/v1/storage/clean", StorageClean{Action: action, Days: days}, &f)
}

// StorageWorktrees is GET /v1/storage/worktrees.
func (c *Client) StorageWorktrees(ctx context.Context) (StorageWorktrees, error) {
	var w StorageWorktrees
	return w, c.call(ctx, "GET", "/v1/storage/worktrees", nil, &w)
}

// RemoveWorktree is POST /v1/storage/worktrees/remove.
func (c *Client) RemoveWorktree(ctx context.Context, r StorageRemove) (StorageFreed, error) {
	var f StorageFreed
	return f, c.call(ctx, "POST", "/v1/storage/worktrees/remove", r, &f)
}
