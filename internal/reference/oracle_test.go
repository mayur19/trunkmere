package reference

import (
	"path/filepath"
	"testing"

	"trunkmere/internal/gen"
)

func smoke(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if _, err := gen.GenerateHistory(dir, gen.HistoryParams{Seed: 11, Files: 4000, Changesets: 3000, Authors: 30, ImportChunk: 1000}); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestBuildAnswersEveryQuery(t *testing.T) {
	dir := smoke(t)
	st, err := Build(dir, 11, 200)
	if err != nil {
		t.Fatal(err)
	}
	qs, err := ReadJSONL[Query](filepath.Join(dir, QueriesFile))
	if err != nil {
		t.Fatal(err)
	}
	as, err := ReadJSONL[Answer](filepath.Join(dir, ExpectedFile))
	if err != nil {
		t.Fatal(err)
	}
	if len(qs) != st.Queries || len(as) != len(qs) || len(qs) < 190 {
		t.Fatalf("%d queries, %d answers, stats %+v", len(qs), len(as), st)
	}
	for i, q := range qs {
		a := as[i]
		if a.ID != q.ID || q.ID != i {
			t.Fatalf("query %d: answer ID %d", q.ID, a.ID)
		}
		switch q.Kind {
		case KindFileAt:
			if a.Blob == "" && !a.Absent {
				t.Fatalf("file_at %d has no answer", q.ID)
			}
		case KindHistory:
			if len(a.Changesets) == 0 || a.Changesets[0] > q.Rev {
				t.Fatalf("history %d: %v at rev %d", q.ID, a.Changesets, q.Rev)
			}
		case KindBlame:
			if len(a.Lines) == 0 {
				t.Fatalf("blame %d empty", q.ID)
			}
			for _, c := range a.Lines {
				if c > q.Rev {
					t.Fatalf("blame %d names future changeset %d", q.ID, c)
				}
			}
		case KindMergeBase:
			if a.Base == nil || *a.Base > q.Rev || *a.Base > q.Rev2 {
				t.Fatalf("merge_base %d: %v for %d,%d", q.ID, a.Base, q.Rev, q.Rev2)
			}
		}
	}
	// Same seed, same answers.
	dir2 := smoke(t)
	Build(dir2, 11, 200)
	as2, _ := ReadJSONL[Answer](filepath.Join(dir2, ExpectedFile))
	for i := range as {
		if as[i].Canonical() != as2[i].Canonical() {
			t.Fatalf("answer %d differs between runs", i)
		}
	}
}

// A branch commit's merge base with a later main revision is either the
// commit itself (already merged) or a main changeset before it (the fork).
func TestMergeBaseOnTinyGraph(t *testing.T) {
	//   0 - 1 - 2 ------ 5 - 6     main
	//        \          /
	//         3 ------ 4           branch
	o := &Oracle{
		parent1: []int32{-1, 0, 1, 1, 3, 2, 5},
		parent2: []int32{-1, -1, -1, -1, -1, 4, -1},
	}
	cases := []struct{ a, b, want int32 }{
		{3, 2, 1}, {4, 6, 4}, {3, 6, 3}, {2, 4, 1}, {6, 6, 6}, {0, 6, 0},
	}
	for _, c := range cases {
		if got := o.mergeBase(c.a, c.b); got != c.want {
			t.Errorf("mergeBase(%d,%d) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}
