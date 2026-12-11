// Package history is the file format for a generated repository history:
// the input that the ingestion runner feeds into the server and that the
// slow reference replays. It uses small integers instead of hashes (file,
// path and version numbers) so the reference can keep a whole 2M-changeset
// history in a few hundred megabytes. File contents are not stored; they are
// a pure function of the version number (see package gen).
package history

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
)

// Op is a change kind.
type Op byte

const (
	Add    Op = 'A'
	Modify Op = 'M'
	Delete Op = 'D'
	Rename Op = 'R'
)

// Change is one file-level change relative to the first parent.
type Change struct {
	Op      Op
	File    int32 // stable file identity; survives renames
	Path    int32 // path after the change (for Delete, the removed path)
	From    int32 // source path for Rename, else -1
	Version int32 // content version after the change, -1 for Delete
	Base    int32 // version this one was edited from, -1 for a fresh file
}

// Changeset is one log entry. Index is its position in the log.
type Changeset struct {
	Index   int32
	Parent1 int32 // -1 for the root
	Parent2 int32 // -1 unless this is a merge
	Branch  int32 // 0 for main, otherwise the side branch number
	Author  int32
	TimeMs  int64
	Changes []Change
}

const magic = "TMHIST1\n"

// Writer streams changesets to a file.
type Writer struct {
	f    *os.File
	bw   *bufio.Writer
	buf  []byte
	next int32
	last int64
}

// Create starts a new history file.
func Create(path string) (*Writer, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	bw := bufio.NewWriterSize(f, 4<<20)
	bw.WriteString(magic)
	return &Writer{f: f, bw: bw}, nil
}

// Write appends cs. Changesets must be written in Index order.
func (w *Writer) Write(cs *Changeset) error {
	if cs.Index != w.next {
		return fmt.Errorf("history: index %d written out of order (want %d)", cs.Index, w.next)
	}
	b := w.buf[:0]
	b = binary.AppendVarint(b, int64(cs.Index-cs.Parent1))
	b = binary.AppendVarint(b, int64(cs.Parent2))
	b = binary.AppendUvarint(b, uint64(cs.Branch))
	b = binary.AppendUvarint(b, uint64(cs.Author))
	b = binary.AppendVarint(b, cs.TimeMs-w.last)
	b = binary.AppendUvarint(b, uint64(len(cs.Changes)))
	for _, c := range cs.Changes {
		b = append(b, byte(c.Op))
		b = binary.AppendUvarint(b, uint64(c.File))
		b = binary.AppendUvarint(b, uint64(c.Path))
		if c.Op == Rename {
			b = binary.AppendUvarint(b, uint64(c.From))
		}
		if c.Op != Delete {
			b = binary.AppendUvarint(b, uint64(c.Version))
			b = binary.AppendVarint(b, int64(c.Base))
		}
	}
	w.buf = b
	w.next++
	w.last = cs.TimeMs
	_, err := w.bw.Write(b)
	return err
}

// Close flushes and closes the file.
func (w *Writer) Close() error {
	if err := w.bw.Flush(); err != nil {
		w.f.Close()
		return err
	}
	return w.f.Close()
}

// Reader streams changesets back.
type Reader struct {
	f    *os.File
	br   *bufio.Reader
	next int32
	last int64
}

// Open opens a history file for reading.
func Open(path string) (*Reader, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	br := bufio.NewReaderSize(f, 4<<20)
	hdr := make([]byte, len(magic))
	if _, err := io.ReadFull(br, hdr); err != nil || string(hdr) != magic {
		f.Close()
		return nil, errors.New("history: not a history file")
	}
	return &Reader{f: f, br: br}, nil
}

// Next reads the next changeset into cs, reusing its Changes slice. It
// returns io.EOF at the end.
func (r *Reader) Next(cs *Changeset) error {
	d, err := binary.ReadVarint(r.br)
	if err == io.EOF {
		return io.EOF
	}
	if err != nil {
		return fmt.Errorf("history: changeset %d: %w", r.next, err)
	}
	var e error
	uv := func() uint64 {
		v, err := binary.ReadUvarint(r.br)
		if err != nil && e == nil {
			e = err
		}
		return v
	}
	sv := func() int64 {
		v, err := binary.ReadVarint(r.br)
		if err != nil && e == nil {
			e = err
		}
		return v
	}
	cs.Index = r.next
	cs.Parent1 = r.next - int32(d)
	cs.Parent2 = int32(sv())
	cs.Branch = int32(uv())
	cs.Author = int32(uv())
	cs.TimeMs = r.last + sv()
	n := uv()
	if n > 1<<24 {
		return fmt.Errorf("history: changeset %d claims %d changes", r.next, n)
	}
	cs.Changes = cs.Changes[:0]
	for i := uint64(0); i < n && e == nil; i++ {
		op, err := r.br.ReadByte()
		if err != nil {
			e = err
			break
		}
		c := Change{Op: Op(op), From: -1, Version: -1, Base: -1}
		c.File = int32(uv())
		c.Path = int32(uv())
		if c.Op == Rename {
			c.From = int32(uv())
		}
		if c.Op != Delete {
			c.Version = int32(uv())
			c.Base = int32(sv())
		}
		cs.Changes = append(cs.Changes, c)
	}
	if e != nil {
		return fmt.Errorf("history: changeset %d: %w", r.next, e)
	}
	r.next++
	r.last = cs.TimeMs
	return nil
}

// Close closes the file.
func (r *Reader) Close() error { return r.f.Close() }

// WritePaths writes the path table: one length-prefixed string per path ID.
func WritePaths(path string, paths []string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	bw := bufio.NewWriterSize(f, 4<<20)
	var b []byte
	for _, p := range paths {
		b = binary.AppendUvarint(b[:0], uint64(len(p)))
		bw.Write(b)
		bw.WriteString(p)
	}
	if err := bw.Flush(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// ReadPaths loads the path table.
func ReadPaths(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	br := bufio.NewReaderSize(f, 4<<20)
	var out []string
	for {
		n, err := binary.ReadUvarint(br)
		if err == io.EOF {
			return out, nil
		}
		if err != nil || n > 4096 {
			return nil, fmt.Errorf("history: bad path table entry %d", len(out))
		}
		b := make([]byte, n)
		if _, err := io.ReadFull(br, b); err != nil {
			return nil, err
		}
		out = append(out, string(b))
	}
}
