// Package ingest feeds outside histories into a store: the generated
// history used by the runners, and Git repositories.
package ingest

import (
	"context"

	"trunkmere/internal/gitpack"
	"trunkmere/internal/hashid"
	"trunkmere/internal/notimpl"
	"trunkmere/internal/store"
)

// Map turns generated changeset indexes into stored changeset IDs.
type Map []hashid.ID

// Generated replays the generated history in dir into repo, committing
// every changeset through the normal commit path, and returns the map.
func Generated(ctx context.Context, repo store.Repo, dir string, seed uint64) (Map, error) {
	return nil, notimpl.New("TM-401", "ingest the generated history through the commit path")
}

// Git imports every commit reachable from the repository's refs.
func Git(ctx context.Context, repo store.Repo, gitDir string) (map[gitpack.OID]hashid.ID, error) {
	return nil, notimpl.New("TM-711", "Git repository ingestion")
}

// GitTree recomputes the Git tree ID for a stored changeset, which proves
// the import kept every path, mode and byte.
func GitTree(ctx context.Context, repo store.Repo, cs hashid.ID) (gitpack.OID, error) {
	return gitpack.OID{}, notimpl.New("TM-713", "export a stored tree as a Git tree ID")
}
