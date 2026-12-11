package object

import (
	"fmt"
	"sort"
	"strings"

	"trunkmere/internal/hashid"
)

// Mode is the type of a tree entry.
type Mode byte

const (
	ModeFile    Mode = 'f'
	ModeExec    Mode = 'x'
	ModeSymlink Mode = 'l'
	ModeDir     Mode = 'd'
)

func (m Mode) valid() bool {
	return m == ModeFile || m == ModeExec || m == ModeSymlink || m == ModeDir
}

// Entry is one name in a directory.
type Entry struct {
	Name string
	Mode Mode
	ID   hashid.ID // blob ID for files and symlinks, tree ID for directories
}

// Tree is one directory level. Entries are kept sorted by name (plain byte
// order) and names are unique.
type Tree struct {
	Entries []Entry
}

// ValidName reports whether s can be a single path component.
func ValidName(s string) bool {
	if s == "" || s == "." || s == ".." || len(s) > 255 {
		return false
	}
	return !strings.ContainsAny(s, "/\x00")
}

// NewTree sorts entries and checks them.
func NewTree(entries []Entry) (Tree, error) {
	es := append([]Entry(nil), entries...)
	sort.Slice(es, func(i, j int) bool { return es[i].Name < es[j].Name })
	t := Tree{Entries: es}
	return t, t.check()
}

func (t Tree) check() error {
	for i, e := range t.Entries {
		if !ValidName(e.Name) {
			return fmt.Errorf("%w: bad entry name %q", ErrCorrupt, e.Name)
		}
		if !e.Mode.valid() {
			return fmt.Errorf("%w: bad mode %q for %q", ErrCorrupt, e.Mode, e.Name)
		}
		if i > 0 && t.Entries[i-1].Name >= e.Name {
			return fmt.Errorf("%w: entries not strictly sorted at %q", ErrCorrupt, e.Name)
		}
	}
	return nil
}

// Encode returns the canonical encoding.
func (t Tree) Encode() ([]byte, error) {
	if err := t.check(); err != nil {
		return nil, err
	}
	w := &writer{}
	w.uvarint(uint64(len(t.Entries)))
	for _, e := range t.Entries {
		w.str(e.Name)
		w.byte1(byte(e.Mode))
		w.raw(e.ID[:])
	}
	return w.b, nil
}

// ID returns the tree's content address.
func (t Tree) ID() (hashid.ID, error) {
	b, err := t.Encode()
	if err != nil {
		return hashid.Zero, err
	}
	return hashid.Of(hashid.KindTree, b), nil
}

// DecodeTree parses a canonical tree encoding.
func DecodeTree(b []byte) (Tree, error) {
	r := &reader{b: b}
	n := r.uvarint()
	if n > uint64(len(b)) {
		return Tree{}, fmt.Errorf("%w: entry count %d too large", ErrCorrupt, n)
	}
	t := Tree{Entries: make([]Entry, 0, n)}
	for i := uint64(0); i < n && r.err == nil; i++ {
		var e Entry
		e.Name = r.str()
		e.Mode = Mode(r.byte1())
		copy(e.ID[:], r.take(hashid.Size))
		t.Entries = append(t.Entries, e)
	}
	if err := r.done(); err != nil {
		return Tree{}, err
	}
	return t, t.check()
}

// Lookup finds name with a binary search.
func (t Tree) Lookup(name string) (Entry, bool) {
	i := sort.Search(len(t.Entries), func(i int) bool { return t.Entries[i].Name >= name })
	if i < len(t.Entries) && t.Entries[i].Name == name {
		return t.Entries[i], true
	}
	return Entry{}, false
}
