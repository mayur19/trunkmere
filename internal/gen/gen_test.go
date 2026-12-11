package gen

import (
	"bytes"
	"crypto/sha256"
	"io"
	"os"
	"path/filepath"
	"testing"

	"trunkmere/internal/history"
)

func smokeHistory(t *testing.T, branches bool) (string, HistoryStats) {
	t.Helper()
	dir := t.TempDir()
	st, err := GenerateHistory(dir, HistoryParams{Seed: 7, Files: 3000, Changesets: 2000, Authors: 20, NoBranches: !branches, ImportChunk: 700})
	if err != nil {
		t.Fatal(err)
	}
	return dir, st
}

func digest(t *testing.T, dir string) [32]byte {
	h := sha256.New()
	for _, f := range []string{HistoryFile, PathsFile, DirsFile, MainFile} {
		b, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil {
			t.Fatal(err)
		}
		h.Write(b)
	}
	var d [32]byte
	copy(d[:], h.Sum(nil))
	return d
}

func TestHistoryDeterministic(t *testing.T) {
	a, _ := smokeHistory(t, true)
	b, _ := smokeHistory(t, true)
	if digest(t, a) != digest(t, b) {
		t.Fatal("same seed produced different files")
	}
}

// Replays the history and checks that every delta is valid against the
// tree of its first parent: adds hit free paths, modifies and deletes hit
// existing paths, renames move an existing path.
func TestHistoryDeltasValid(t *testing.T) {
	dir, st := smokeHistory(t, true)
	if st.Merges == 0 || st.Renames == 0 || st.Deletes == 0 {
		t.Fatalf("history lacks variety: %+v", st)
	}
	r, err := history.Open(filepath.Join(dir, HistoryFile))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	trees := map[int32]map[int32]int32{} // changeset -> path -> version
	var cs history.Changeset
	n := 0
	for {
		if err := r.Next(&cs); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		tree := map[int32]int32{}
		if cs.Parent1 >= 0 {
			for k, v := range trees[cs.Parent1] {
				tree[k] = v
			}
		}
		for _, c := range cs.Changes {
			_, exists := tree[c.Path]
			switch c.Op {
			case history.Add:
				if exists {
					t.Fatalf("cs %d adds existing path %d", cs.Index, c.Path)
				}
				tree[c.Path] = c.Version
			case history.Modify:
				if !exists {
					t.Fatalf("cs %d modifies missing path %d", cs.Index, c.Path)
				}
				tree[c.Path] = c.Version
			case history.Delete:
				if !exists {
					t.Fatalf("cs %d deletes missing path %d", cs.Index, c.Path)
				}
				delete(tree, c.Path)
			case history.Rename:
				if _, ok := tree[c.From]; !ok || exists {
					t.Fatalf("cs %d bad rename %d -> %d", cs.Index, c.From, c.Path)
				}
				delete(tree, c.From)
				tree[c.Path] = c.Version
			}
		}
		trees[cs.Index] = tree
		n++
	}
	if n != st.Changesets {
		t.Fatalf("read %d changesets, stats say %d", n, st.Changesets)
	}
}

func TestContentChains(t *testing.T) {
	dir, st := smokeHistory(t, true)
	vt, err := LoadVersions(filepath.Join(dir, HistoryFile))
	if err != nil {
		t.Fatal(err)
	}
	if len(vt.File) != st.Versions {
		t.Fatalf("version table has %d rows, stats say %d", len(vt.File), st.Versions)
	}
	small := NewContent(7, vt, 16)
	big := NewContent(7, vt, 1<<16)
	for v := int32(len(vt.File)) - 1; v >= 0; v -= 37 {
		a, _ := small.Bytes(v)
		b, _ := big.Bytes(v)
		if !bytes.Equal(a, b) {
			t.Fatalf("version %d depends on cache state", v)
		}
		if vt.Base[v] >= 0 {
			base, _ := big.Bytes(vt.Base[v])
			if bytes.Equal(base, b) {
				t.Fatalf("version %d equals its base", v)
			}
		}
	}
}

func TestGitRepoDeterministic(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	sa, err := GenerateGitRepo(a, 3, GitRepoSize{Files: 300, Commits: 60})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := GenerateGitRepo(b, 3, GitRepoSize{Files: 300, Commits: 60}); err != nil {
		t.Fatal(err)
	}
	ea, _ := os.ReadFile(filepath.Join(a, GitExpected))
	eb, _ := os.ReadFile(filepath.Join(b, GitExpected))
	if !bytes.Equal(ea, eb) || sa.Commits != 60 {
		t.Fatalf("git corpus not deterministic (%d commits)", sa.Commits)
	}
}
