package gitpack

import (
	"os"
	"path/filepath"
	"testing"
)

// Known IDs from Git itself: the empty blob and the empty tree.
func TestWellKnownHashes(t *testing.T) {
	if got := Hash(Blob, nil).String(); got != "e69de29bb2d1d6434b8b29ae775ad8c2e48c5391" {
		t.Fatalf("empty blob: %s", got)
	}
	if got := Hash(Tree, EncodeTree(nil)).String(); got != "4b825dc642cb6eb9a060e54bf8d69288fbee4904" {
		t.Fatalf("empty tree: %s", got)
	}
	if got := Hash(Blob, []byte("hello\n")).String(); got != "ce013625030ba8dba906f756967f9e9ca394464a" {
		t.Fatalf("hello blob: %s", got)
	}
}

func TestTreeOrder(t *testing.T) {
	var id OID
	b := EncodeTree([]TreeEntry{{"a.b", false, id}, {"a", true, id}, {"a-b", false, id}})
	// Directory "a" sorts as "a/", after "a-b" and "a.b".
	want := "100644 a-b\x00" + string(id[:]) + "100644 a.b\x00" + string(id[:]) + "40000 a\x00" + string(id[:])
	if string(b) != want {
		t.Fatalf("tree order wrong: %q", b)
	}
}

func TestPackWriter(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.pack")
	w, err := CreatePack(p)
	if err != nil {
		t.Fatal(err)
	}
	w.Add(Blob, []byte("hello\n"))
	w.Add(Blob, []byte("hello\n"))
	w.Add(Blob, make([]byte, 5000))
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if string(b[:4]) != "PACK" || b[11] != 2 || w.Count() != 2 {
		t.Fatalf("header %q count %d", b[:12], w.Count())
	}
}
