package history

import (
	"io"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "h.bin")
	w, err := Create(p)
	if err != nil {
		t.Fatal(err)
	}
	in := []Changeset{
		{Index: 0, Parent1: -1, Parent2: -1, TimeMs: 1000, Changes: []Change{{Op: Add, File: 0, Path: 0, From: -1, Version: 0, Base: -1}}},
		{Index: 1, Parent1: 0, Parent2: -1, Branch: 3, Author: 9, TimeMs: 900, Changes: []Change{
			{Op: Modify, File: 0, Path: 0, From: -1, Version: 1, Base: 0},
			{Op: Rename, File: 1, Path: 7, From: 2, Version: 5, Base: 4},
			{Op: Delete, File: 2, Path: 3, From: -1, Version: -1, Base: -1},
		}},
		{Index: 2, Parent1: 0, Parent2: 1, TimeMs: 5000},
	}
	for i := range in {
		if err := w.Write(&in[i]); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Write(&Changeset{Index: 7}); err == nil {
		t.Fatal("out-of-order index accepted")
	}
	w.Close()
	r, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for i := range in {
		var cs Changeset
		if err := r.Next(&cs); err != nil {
			t.Fatal(err)
		}
		if len(cs.Changes) == 0 {
			cs.Changes = nil
		}
		if !reflect.DeepEqual(cs, in[i]) {
			t.Fatalf("changeset %d:\n got %+v\nwant %+v", i, cs, in[i])
		}
	}
	var cs Changeset
	if err := r.Next(&cs); err != io.EOF {
		t.Fatalf("want EOF, got %v", err)
	}
}

func TestPaths(t *testing.T) {
	p := filepath.Join(t.TempDir(), "paths.bin")
	in := []string{"a/b.go", "", "deep/x/y/z.txt"}
	if err := WritePaths(p, in); err != nil {
		t.Fatal(err)
	}
	out, err := ReadPaths(p)
	if err != nil || !reflect.DeepEqual(in, out) {
		t.Fatalf("got %v %v", out, err)
	}
}
