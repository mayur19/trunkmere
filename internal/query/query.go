// Package query defines the read API that CI jobs and tools use instead of
// a checkout: file contents at a revision, path history, blame, merge base
// and tree diff. Every answer is computed on the server from derived data.
package query

import (
	"context"

	"trunkmere/internal/hashid"
	"trunkmere/internal/notimpl"
	"trunkmere/internal/store"
)

// DiffEntry is one changed path between two revisions.
type DiffEntry struct {
	Path   string
	Status byte // 'A', 'M', 'D' or 'R'
	From   string
}

// Service answers queries.
type Service interface {
	// FileAt returns the blob ID at path in rev, or ok=false if absent.
	FileAt(ctx context.Context, rev hashid.ID, path string) (id hashid.ID, ok bool, err error)
	// History returns first-parent changesets that changed the file now at
	// path (following renames), newest first, at most limit.
	History(ctx context.Context, rev hashid.ID, path string, limit int) ([]hashid.ID, error)
	// Blame returns, per line, the changeset that introduced it.
	Blame(ctx context.Context, rev hashid.ID, path string) ([]hashid.ID, error)
	// MergeBase returns the best common ancestor with the highest log
	// position, or the zero ID if there is none.
	MergeBase(ctx context.Context, a, b hashid.ID) (hashid.ID, error)
	// Diff returns changed paths from a to b, sorted by path.
	Diff(ctx context.Context, a, b hashid.ID) ([]DiffEntry, error)
}

// New returns the query service over a store.
func New(repo store.Repo) (Service, error) {
	return nil, notimpl.New("TM-301", "query service over derived data")
}
