// Package gitpack reads and writes Git's object and pack formats. The
// writer exists today because the generator needs it to build the Git
// corpus. The reader (pack parsing, delta resolution, index-free scanning)
// is TM-701..TM-706.
package gitpack

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
)

// Type is a Git object type as numbered in pack files.
type Type byte

const (
	Commit Type = 1
	Tree   Type = 2
	Blob   Type = 3
	Tag    Type = 4
)

func (t Type) String() string {
	switch t {
	case Commit:
		return "commit"
	case Tree:
		return "tree"
	case Blob:
		return "blob"
	case Tag:
		return "tag"
	}
	return "type" + strconv.Itoa(int(t))
}

// OID is a Git object ID (SHA-1).
type OID [20]byte

func (o OID) String() string { return hex.EncodeToString(o[:]) }

// Hash computes the ID Git gives an object: SHA-1 over "<type> <len>\0"
// followed by the body.
func Hash(t Type, body []byte) OID {
	h := sha1.New()
	fmt.Fprintf(h, "%s %d\x00", t, len(body))
	h.Write(body)
	var o OID
	copy(o[:], h.Sum(nil))
	return o
}

// TreeEntry is one entry in a Git tree.
type TreeEntry struct {
	Name  string
	IsDir bool
	ID    OID
}

// EncodeTree returns a tree body in Git's order: entries sorted by name,
// where a directory sorts as if its name ended in "/".
func EncodeTree(entries []TreeEntry) []byte {
	es := append([]TreeEntry(nil), entries...)
	key := func(e TreeEntry) string {
		if e.IsDir {
			return e.Name + "/"
		}
		return e.Name
	}
	sort.Slice(es, func(i, j int) bool { return key(es[i]) < key(es[j]) })
	var b bytes.Buffer
	for _, e := range es {
		if e.IsDir {
			b.WriteString("40000 ")
		} else {
			b.WriteString("100644 ")
		}
		b.WriteString(e.Name)
		b.WriteByte(0)
		b.Write(e.ID[:])
	}
	return b.Bytes()
}

// EncodeCommit returns a commit body.
func EncodeCommit(tree OID, parents []OID, author string, timeSec int64, msg string) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "tree %s\n", tree)
	for _, p := range parents {
		fmt.Fprintf(&b, "parent %s\n", p)
	}
	fmt.Fprintf(&b, "author %s <%s@gen.invalid> %d +0000\n", author, author, timeSec)
	fmt.Fprintf(&b, "committer %s <%s@gen.invalid> %d +0000\n\n", author, author, timeSec)
	b.WriteString(msg)
	b.WriteByte('\n')
	return b.Bytes()
}
