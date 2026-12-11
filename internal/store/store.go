// Package store is the authoritative server's storage: the write-ahead log
// of changesets, the content-addressed blob and tree store, derived data,
// and server-side commit, rebase and merge.
//
// The types and the contract are fixed here; the implementation is not
// written yet. Open returns a not-implemented error naming the first task.
package store

import (
	"context"
	"errors"

	"trunkmere/internal/hashid"
	"trunkmere/internal/notimpl"
	"trunkmere/internal/object"
	"trunkmere/internal/refs"
)

// ErrConflict means a commit touches a path that changed on the ref after
// the commit's base, so the server could not rebase it automatically.
var ErrConflict = errors.New("store: conflicting change on target ref")

// ErrNotFound means an object or changeset does not exist.
var ErrNotFound = errors.New("store: not found")

// Options configures a store.
type Options struct {
	Dir          string       // data directory for log segments and indexes
	Refs         refs.Store   // nil means an in-memory ref store
	SyncEvery    int          // group-commit size; 0 means sync every batch
	EagerDerived bool         // compute blame/history data at commit time
	Clock        func() int64 // server clock in Unix ms; nil means wall clock
	FaultHook    func(step string) error
	// FaultHook, when set, is called before every durable write step with
	// a stable step name. Returning an error simulates a crash there. The
	// crash runner uses it to enumerate and hit every step (TM-603).
}

// CommitRequest asks the server to create a changeset on Ref.
type CommitRequest struct {
	Ref     string          // "main" or "release/<name>"
	Base    hashid.ID       // changeset the client's changes were made against
	Parent2 hashid.ID       // second parent for a merge, zero otherwise
	Author  string          //
	Message string          //
	Changes []object.Change // relative to Base; the server rebases if Ref moved
	Blobs   map[hashid.ID][]byte
	// Blobs carries the content of any blob the server may not have yet.
	// The server verifies each one against its ID.
}

// CommitResult reports where the changeset landed.
type CommitResult struct {
	ID       hashid.ID // the new changeset
	Parent   hashid.ID // first parent actually used (Base, or the rebased-onto head)
	Rebased  bool      // true if Ref had moved past Base
	Position uint64    // sequence number in the log
}

// Repo is what the runners and the HTTP layer need from a store.
type Repo interface {
	Commit(ctx context.Context, req CommitRequest) (CommitResult, error)
	Resolve(ctx context.Context, ref string) (hashid.ID, error)
	Object(ctx context.Context, id hashid.ID) ([]byte, error) // stored encoding
	Changeset(ctx context.Context, id hashid.ID) (*object.Changeset, error)
	RootTree(ctx context.Context, id hashid.ID) (hashid.ID, error) // derived
	Close() error
}

// Open opens or creates a store.
func Open(ctx context.Context, opts Options) (Repo, error) {
	return nil, notimpl.New("TM-201", "log-structured store: segments, object index and recovery")
}
