package runner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"trunkmere/internal/ingest"
	"trunkmere/internal/query"
	"trunkmere/internal/reference"
	"trunkmere/internal/store"
)

// Queries ingests the generated history into a fresh store and compares the
// server's answers with the reference answers, query by query.
func Queries(ctx context.Context, e Env) error {
	start := time.Now()
	r := e.result("queries")
	qs, err := reference.ReadJSONL[reference.Query](filepath.Join(e.DataDir, reference.QueriesFile))
	if err != nil {
		return fmt.Errorf("queries: %w (run tm gen first)", err)
	}
	exp, err := reference.ReadJSONL[reference.Answer](filepath.Join(e.DataDir, reference.ExpectedFile))
	if err != nil {
		return err
	}
	if len(exp) != len(qs) {
		return fmt.Errorf("queries: %d queries but %d answers", len(qs), len(exp))
	}
	r.Total = int64(len(qs))
	byKind := map[string][2]int{}
	for _, q := range qs {
		v := byKind[q.Kind]
		v[1]++
		byKind[q.Kind] = v
	}
	err = func() error {
		dir, err := os.MkdirTemp("", "trunkmere-queries-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		repo, err := store.Open(ctx, store.Options{Dir: dir})
		if err != nil {
			return err
		}
		defer repo.Close()
		m, err := ingest.Generated(ctx, repo, e.DataDir, e.Seed)
		if err != nil {
			return err
		}
		svc, err := query.New(repo)
		if err != nil {
			return err
		}
		for i, q := range qs {
			got, err := ask(ctx, svc, m, q)
			if err != nil {
				return fmt.Errorf("query %d (%s): %w", q.ID, q.Kind, err)
			}
			if got.Canonical() == exp[i].Canonical() {
				r.Pass++
				v := byKind[q.Kind]
				v[0]++
				byKind[q.Kind] = v
			}
		}
		return nil
	}()
	detail := map[string]string{}
	for k, v := range byKind {
		detail[k] = fmt.Sprintf("%d/%d", v[0], v[1])
	}
	r.Detail = detail
	r.Finish(start, err)
	return e.emit(r)
}

// ask runs one query and converts the answer back to generated indexes.
func ask(ctx context.Context, svc query.Service, m ingest.Map, q reference.Query) (reference.Answer, error) {
	back := make(map[[32]byte]int32, 0)
	idx := func(id [32]byte) int32 {
		if len(back) == 0 {
			for i, x := range m {
				back[x] = int32(i)
			}
		}
		if v, ok := back[id]; ok {
			return v
		}
		return -2
	}
	a := reference.Answer{ID: q.ID}
	switch q.Kind {
	case reference.KindFileAt:
		id, ok, err := svc.FileAt(ctx, m[q.Rev], q.Path)
		if err != nil {
			return a, err
		}
		if ok {
			a.Blob = id.String()
		} else {
			a.Absent = true
		}
	case reference.KindHistory:
		ids, err := svc.History(ctx, m[q.Rev], q.Path, reference.HistoryLimit)
		if err != nil {
			return a, err
		}
		for _, id := range ids {
			a.Changesets = append(a.Changesets, idx(id))
		}
	case reference.KindBlame:
		ids, err := svc.Blame(ctx, m[q.Rev], q.Path)
		if err != nil {
			return a, err
		}
		for _, id := range ids {
			a.Lines = append(a.Lines, idx(id))
		}
	case reference.KindMergeBase:
		id, err := svc.MergeBase(ctx, m[q.Rev], m[q.Rev2])
		if err != nil {
			return a, err
		}
		b := int32(-1)
		if !id.IsZero() {
			b = idx(id)
		}
		a.Base = &b
	case reference.KindDiff:
		ds, err := svc.Diff(ctx, m[q.Rev], m[q.Rev2])
		if err != nil {
			return a, err
		}
		for _, d := range ds {
			a.Changes = append(a.Changes, reference.DiffEntry{Path: d.Path, Status: string(d.Status), From: d.From})
		}
	}
	return a, nil
}
