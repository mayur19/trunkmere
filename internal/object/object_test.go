package object

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"trunkmere/internal/hashid"
)

func TestBlobRoundTrip(t *testing.T) {
	for _, content := range [][]byte{nil, []byte("x"), bytes.Repeat([]byte("line of text\n"), 500)} {
		stored := EncodeBlob(content)
		got, err := DecodeBlob(stored, 0)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, content) {
			t.Fatalf("round trip changed %d bytes", len(content))
		}
	}
	big := bytes.Repeat([]byte("a"), 10000)
	if s := EncodeBlob(big); s[0] != CodecFlate || len(s) > 200 {
		t.Fatalf("repetitive blob not compressed: codec %d, %d bytes", s[0], len(s))
	}
	if _, err := DecodeBlob(EncodeBlob(big), 100); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("size limit not enforced: %v", err)
	}
}

func TestBlobIDIgnoresCodec(t *testing.T) {
	a := []byte(strings.Repeat("same content ", 40))
	if BlobID(a) != hashid.Of(hashid.KindBlob, a) {
		t.Fatal("blob ID must hash the raw content")
	}
}

func TestTreeCanonical(t *testing.T) {
	id := BlobID([]byte("x"))
	t1, err := NewTree([]Entry{{"b.go", ModeFile, id}, {"a", ModeDir, id}})
	if err != nil {
		t.Fatal(err)
	}
	t2, _ := NewTree([]Entry{{"a", ModeDir, id}, {"b.go", ModeFile, id}})
	i1, _ := t1.ID()
	i2, _ := t2.ID()
	if i1 != i2 {
		t.Fatal("entry order changed the tree ID")
	}
	b, _ := t1.Encode()
	back, err := DecodeTree(b)
	if err != nil {
		t.Fatal(err)
	}
	if e, ok := back.Lookup("b.go"); !ok || e.ID != id {
		t.Fatal("lookup after decode failed")
	}
	if _, err := NewTree([]Entry{{"a", ModeFile, id}, {"a", ModeFile, id}}); err == nil {
		t.Fatal("duplicate names accepted")
	}
	if _, err := NewTree([]Entry{{"a/b", ModeFile, id}}); err == nil {
		t.Fatal("slash in name accepted")
	}
	if _, err := DecodeTree(append(b, 0)); err == nil {
		t.Fatal("trailing byte accepted")
	}
}

func TestChangesetRoundTrip(t *testing.T) {
	blob := BlobID([]byte("v2"))
	p := hashid.Of(hashid.KindChangeset, []byte("parent"))
	c := &Changeset{
		Parents: []hashid.ID{p},
		Author:  "builder-17",
		TimeMs:  1700000000123,
		Message: "update parser",
		Changes: []Change{
			{Path: "src/z.go", Op: OpModify, Mode: ModeFile, Blob: blob},
			{Path: "docs/old.md", Op: OpDelete},
			{Path: "lib/new.go", Op: OpRename, Mode: ModeFile, Blob: blob, From: "lib/old.go"},
		},
	}
	if err := c.Normalize(); err != nil {
		t.Fatal(err)
	}
	b, err := c.Encode()
	if err != nil {
		t.Fatal(err)
	}
	back, err := DecodeChangeset(b)
	if err != nil {
		t.Fatal(err)
	}
	b2, _ := back.Encode()
	if !bytes.Equal(b, b2) {
		t.Fatal("re-encoding differs")
	}
	if back.Changes[0].Path != "docs/old.md" {
		t.Fatal("changes not sorted")
	}
	bad := &Changeset{Changes: []Change{{Path: "a", Op: OpDelete, Blob: blob}}}
	if _, err := bad.Encode(); err == nil {
		t.Fatal("delete with blob accepted")
	}
	if _, err := DecodeChangeset(b[:len(b)-3]); err == nil {
		t.Fatal("truncated changeset accepted")
	}
}
