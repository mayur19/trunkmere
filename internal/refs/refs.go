// Package refs stores the few named pointers the system keeps: main and
// release branches. A ref update is a compare-and-swap on one record and is
// separate from creating the changeset it points at, so changeset creation
// never takes a lock.
package refs

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"sync"

	"trunkmere/internal/hashid"
	"trunkmere/internal/notimpl"
)

// ErrStale means the ref no longer holds the expected value.
var ErrStale = errors.New("refs: compare-and-swap failed, ref moved")

// ErrNotFound means the ref does not exist.
var ErrNotFound = errors.New("refs: no such ref")

// ErrBadName means the name is not an allowed ref.
var ErrBadName = errors.New("refs: only main and release/<name> refs are allowed")

var nameRE = regexp.MustCompile(`^(main|release/[a-z0-9][a-z0-9._-]{0,63})$`)

// ValidName reports whether name is an allowed ref name.
func ValidName(name string) bool { return nameRE.MatchString(name) }

// Store is a ref backend.
type Store interface {
	// Get returns the current target and a version counter.
	Get(ctx context.Context, name string) (hashid.ID, uint64, error)
	// CompareAndSwap moves name from old to new. Creating a ref passes
	// hashid.Zero as old. It returns ErrStale if the ref moved.
	CompareAndSwap(ctx context.Context, name string, old, new hashid.ID) (uint64, error)
	// List returns all ref names in order.
	List(ctx context.Context) ([]string, error)
}

type entry struct {
	id      hashid.ID
	version uint64
}

// Memory is an in-process Store, used by tests and single-node setups.
type Memory struct {
	mu   sync.Mutex
	refs map[string]entry
}

// NewMemory returns an empty memory store.
func NewMemory() *Memory { return &Memory{refs: map[string]entry{}} }

func (m *Memory) Get(_ context.Context, name string) (hashid.ID, uint64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.refs[name]
	if !ok {
		return hashid.Zero, 0, fmt.Errorf("%w: %s", ErrNotFound, name)
	}
	return e.id, e.version, nil
}

func (m *Memory) CompareAndSwap(_ context.Context, name string, old, new hashid.ID) (uint64, error) {
	if !ValidName(name) {
		return 0, fmt.Errorf("%w: %q", ErrBadName, name)
	}
	if new.IsZero() {
		return 0, errors.New("refs: cannot point a ref at the zero ID")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.refs[name]
	if !ok && !old.IsZero() || ok && e.id != old {
		return 0, ErrStale
	}
	e = entry{id: new, version: e.version + 1}
	m.refs[name] = e
	return e.version, nil
}

func (m *Memory) List(_ context.Context) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, 0, len(m.refs))
	for k := range m.refs {
		out = append(out, k)
	}
	sort.Strings(out)
	return out, nil
}

// OpenPostgres would return a Store backed by one PostgreSQL table with a
// conditional UPDATE per swap.
func OpenPostgres(dsn string) (Store, error) {
	return nil, notimpl.New("TM-251", "PostgreSQL ref store")
}
