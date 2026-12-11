package object

import (
	"fmt"
	"sort"
	"strings"

	"trunkmere/internal/hashid"
)

// Op is what a change does to one path.
type Op byte

const (
	OpAdd    Op = 'A'
	OpModify Op = 'M'
	OpDelete Op = 'D'
	OpRename Op = 'R' // the file at From moves to Path, optionally with new content
)

// Change is one file-level difference from the first parent.
type Change struct {
	Path string    // slash-separated, no leading slash
	Op   Op        //
	Mode Mode      // ModeFile, ModeExec or ModeSymlink; unused for OpDelete
	Blob hashid.ID // new content; zero for OpDelete
	From string    // source path for OpRename, empty otherwise
}

// Changeset is one entry in the write-ahead log. It records only what
// changed relative to its first parent. The root tree is derived data,
// computed from the parent's tree plus these changes.
type Changeset struct {
	Parents []hashid.ID // 0 (root), 1, or 2 (merge); the first parent defines the delta
	Author  string
	TimeMs  int64 // milliseconds since the Unix epoch, server clock
	Message string
	Changes []Change // sorted by Path, one change per path
}

// MaxChanges bounds the number of changes in one changeset.
const MaxChanges = 1 << 22

// ValidPath reports whether p is a clean relative path.
func ValidPath(p string) bool {
	if p == "" || len(p) > 4096 {
		return false
	}
	for _, c := range strings.Split(p, "/") {
		if !ValidName(c) {
			return false
		}
	}
	return true
}

// Normalize sorts changes by path and checks the changeset.
func (c *Changeset) Normalize() error {
	sort.Slice(c.Changes, func(i, j int) bool { return c.Changes[i].Path < c.Changes[j].Path })
	return c.check()
}

func (c *Changeset) check() error {
	if len(c.Parents) > 2 {
		return fmt.Errorf("%w: %d parents", ErrCorrupt, len(c.Parents))
	}
	if len(c.Parents) == 2 && c.Parents[0] == c.Parents[1] {
		return fmt.Errorf("%w: duplicate parent", ErrCorrupt)
	}
	if len(c.Changes) > MaxChanges {
		return fmt.Errorf("%w: %d changes", ErrCorrupt, len(c.Changes))
	}
	for i, ch := range c.Changes {
		if !ValidPath(ch.Path) {
			return fmt.Errorf("%w: bad path %q", ErrCorrupt, ch.Path)
		}
		if i > 0 && c.Changes[i-1].Path >= ch.Path {
			return fmt.Errorf("%w: changes not strictly sorted at %q", ErrCorrupt, ch.Path)
		}
		switch ch.Op {
		case OpAdd, OpModify:
			if ch.From != "" || ch.Blob.IsZero() || ch.Mode == ModeDir || !ch.Mode.valid() {
				return fmt.Errorf("%w: bad %c change for %q", ErrCorrupt, ch.Op, ch.Path)
			}
		case OpDelete:
			if ch.From != "" || !ch.Blob.IsZero() || ch.Mode != 0 {
				return fmt.Errorf("%w: bad delete for %q", ErrCorrupt, ch.Path)
			}
		case OpRename:
			if !ValidPath(ch.From) || ch.From == ch.Path || ch.Blob.IsZero() || ch.Mode == ModeDir || !ch.Mode.valid() {
				return fmt.Errorf("%w: bad rename to %q", ErrCorrupt, ch.Path)
			}
		default:
			return fmt.Errorf("%w: unknown op %q", ErrCorrupt, ch.Op)
		}
	}
	return nil
}

// Encode returns the canonical encoding. Call Normalize first if the changes
// may be unsorted.
func (c *Changeset) Encode() ([]byte, error) {
	if err := c.check(); err != nil {
		return nil, err
	}
	w := &writer{}
	w.uvarint(uint64(len(c.Parents)))
	for _, p := range c.Parents {
		w.raw(p[:])
	}
	w.str(c.Author)
	w.varint(c.TimeMs)
	w.str(c.Message)
	w.uvarint(uint64(len(c.Changes)))
	for _, ch := range c.Changes {
		w.str(ch.Path)
		w.byte1(byte(ch.Op))
		if ch.Op == OpDelete {
			continue
		}
		w.byte1(byte(ch.Mode))
		w.raw(ch.Blob[:])
		if ch.Op == OpRename {
			w.str(ch.From)
		}
	}
	return w.b, nil
}

// ID returns the changeset's content address.
func (c *Changeset) ID() (hashid.ID, error) {
	b, err := c.Encode()
	if err != nil {
		return hashid.Zero, err
	}
	return hashid.Of(hashid.KindChangeset, b), nil
}

// DecodeChangeset parses a canonical changeset encoding.
func DecodeChangeset(b []byte) (*Changeset, error) {
	r := &reader{b: b}
	c := &Changeset{}
	np := r.uvarint()
	if np > 2 {
		return nil, fmt.Errorf("%w: %d parents", ErrCorrupt, np)
	}
	for i := uint64(0); i < np; i++ {
		var id hashid.ID
		copy(id[:], r.take(hashid.Size))
		c.Parents = append(c.Parents, id)
	}
	c.Author = r.str()
	c.TimeMs = r.varint()
	c.Message = r.str()
	n := r.uvarint()
	if n > MaxChanges || n > uint64(len(b)) {
		return nil, fmt.Errorf("%w: change count %d", ErrCorrupt, n)
	}
	c.Changes = make([]Change, 0, n)
	for i := uint64(0); i < n && r.err == nil; i++ {
		var ch Change
		ch.Path = r.str()
		ch.Op = Op(r.byte1())
		if ch.Op != OpDelete {
			ch.Mode = Mode(r.byte1())
			copy(ch.Blob[:], r.take(hashid.Size))
			if ch.Op == OpRename {
				ch.From = r.str()
			}
		}
		c.Changes = append(c.Changes, ch)
	}
	if err := r.done(); err != nil {
		return nil, err
	}
	return c, c.check()
}
