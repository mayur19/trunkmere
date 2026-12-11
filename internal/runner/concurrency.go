package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"trunkmere/internal/gen"
	"trunkmere/internal/hashid"
	"trunkmere/internal/object"
	"trunkmere/internal/reference"
	"trunkmere/internal/store"
)

// Scenario is one concurrency workload.
type Scenario struct {
	Name        string
	Committers  int
	CommitsEach int
	HotFiles    int     // shared files every committer may touch
	HotShare    float64 // chance a commit touches a hot file
	PerCommit   int     // files per commit
}

// Scenarios returns the workloads for a profile. Full scale ends at 1,000
// concurrent committers.
func Scenarios(full bool) []Scenario {
	sizes := []int{10, 50, 100, 250, 500, 1000}
	each := 40
	if !full {
		sizes = []int{4, 8, 16, 32, 50, 64}
		each = 10
	}
	var out []Scenario
	for _, n := range sizes {
		out = append(out,
			Scenario{Name: fmt.Sprintf("disjoint-%d", n), Committers: n, CommitsEach: each, HotFiles: 0, HotShare: 0, PerCommit: 3},
			Scenario{Name: fmt.Sprintf("mixed-%d", n), Committers: n, CommitsEach: each, HotFiles: 500, HotShare: 0.3, PerCommit: 3},
		)
	}
	out = append(out,
		Scenario{Name: "hot-1000-files", Committers: sizes[len(sizes)-1], CommitsEach: each, HotFiles: 1000, HotShare: 1, PerCommit: 2},
		Scenario{Name: "hot-50-files", Committers: sizes[len(sizes)-1], CommitsEach: each, HotFiles: 50, HotShare: 1, PerCommit: 1},
		Scenario{Name: "single-hot-file", Committers: sizes[2], CommitsEach: each, HotFiles: 1, HotShare: 1, PerCommit: 1},
		Scenario{Name: "large-commits", Committers: sizes[3], CommitsEach: each / 2, HotFiles: 5000, HotShare: 0.5, PerCommit: 200},
	)
	return out
}

// Concurrency runs every scenario against a fresh store and checks the
// final log against a serialized replay.
func Concurrency(ctx context.Context, e Env) error {
	start := time.Now()
	r := e.result("concurrency")
	sc := Scenarios(e.Full)
	r.Total = int64(len(sc))
	detail := map[string]string{}
	var firstErr error
	for _, s := range sc {
		bad, err := runScenario(ctx, e, s)
		switch {
		case err != nil:
			detail[s.Name] = err.Error()
			if firstErr == nil {
				firstErr = err
			}
		case len(bad) > 0:
			detail[s.Name] = fmt.Sprintf("%d violations, first: %s", len(bad), bad[0])
		default:
			detail[s.Name] = "ok"
			r.Pass++
		}
	}
	r.Detail = detail
	if r.Pass > 0 && r.Pass < r.Total {
		firstErr = nil // partial results are a plain FAIL
	}
	r.Finish(start, firstErr)
	return e.emit(r)
}

func runScenario(ctx context.Context, e Env, s Scenario) ([]string, error) {
	dir, err := os.MkdirTemp("", "trunkmere-conc-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	repo, err := store.Open(ctx, store.Options{Dir: dir})
	if err != nil {
		return nil, err
	}
	defer repo.Close()
	// The seed changeset creates the hot files.
	seed := &object.Changeset{Author: "seed", Message: "seed"}
	blobs := map[hashid.ID][]byte{}
	for i := 0; i < s.HotFiles; i++ {
		body := []byte(fmt.Sprintf("hot file %d\n", i))
		id := object.BlobID(body)
		blobs[id] = body
		seed.Changes = append(seed.Changes, object.Change{Path: fmt.Sprintf("hot/f%05d.txt", i), Op: object.OpAdd, Mode: object.ModeFile, Blob: id})
	}
	if s.HotFiles == 0 {
		body := []byte("readme\n")
		blobs[object.BlobID(body)] = body
		seed.Changes = []object.Change{{Path: "README", Op: object.OpAdd, Mode: object.ModeFile, Blob: object.BlobID(body)}}
	}
	seed.Normalize()
	res, err := repo.Commit(ctx, store.CommitRequest{Ref: "main", Author: "seed", Message: "seed", Changes: seed.Changes, Blobs: blobs})
	if err != nil {
		return nil, err
	}
	seedID := res.ID

	var mu sync.Mutex
	var acked []reference.SerialCommit
	var wg sync.WaitGroup
	errs := make(chan error, s.Committers)
	for c := 0; c < s.Committers; c++ {
		wg.Add(1)
		go func(c int) {
			defer wg.Done()
			rng := gen.Derive(e.Seed, 20, uint64(c))
			for k := 0; k < s.CommitsEach; k++ {
				files := map[string]string{}
				var changes []object.Change
				bl := map[hashid.ID][]byte{}
				for f := 0; f < s.PerCommit; f++ {
					path := fmt.Sprintf("own/c%04d/k%04d-%03d.txt", c, k, f)
					op := object.OpAdd
					if s.HotFiles > 0 && rng.Chance(s.HotShare) {
						path = fmt.Sprintf("hot/f%05d.txt", rng.Intn(s.HotFiles))
						op = object.OpModify
					}
					if _, dup := files[path]; dup {
						continue
					}
					body := []byte(fmt.Sprintf("committer %d commit %d file %d\n", c, k, f))
					id := object.BlobID(body)
					bl[id] = body
					files[path] = id.String()
					changes = append(changes, object.Change{Path: path, Op: op, Mode: object.ModeFile, Blob: id})
				}
				cs := &object.Changeset{Changes: changes}
				cs.Normalize()
				for attempt := 0; ; attempt++ {
					base, err := repo.Resolve(ctx, "main")
					if err != nil {
						errs <- err
						return
					}
					res, err := repo.Commit(ctx, store.CommitRequest{Ref: "main", Base: base, Author: fmt.Sprintf("c%d", c), Message: fmt.Sprintf("commit %d", k), Changes: cs.Changes, Blobs: bl})
					if errors.Is(err, store.ErrConflict) && attempt < 200 {
						continue
					}
					if err != nil {
						errs <- err
						return
					}
					mu.Lock()
					acked = append(acked, reference.SerialCommit{ID: res.ID.String(), Base: base.String(), Files: files})
					mu.Unlock()
					break
				}
			}
		}(c)
	}
	wg.Wait()
	close(errs)
	if err := <-errs; err != nil {
		return nil, err
	}
	log, tree, err := readBack(ctx, repo, seedID)
	if err != nil {
		return nil, err
	}
	for i := range acked {
		if acked[i].Base == seedID.String() {
			acked[i].Base = ""
		}
	}
	return reference.CheckSerial(acked, log, 1, tree), nil
}

// readBack walks main's first-parent chain back to the seed and returns the
// log oldest first, plus the final tree as the server serves it (from the
// derived root tree, not rebuilt from the log).
func readBack(ctx context.Context, repo store.Repo, seed hashid.ID) ([]reference.LogEntry, map[string]string, error) {
	head, err := repo.Resolve(ctx, "main")
	if err != nil {
		return nil, nil, err
	}
	var log []reference.LogEntry
	for id := head; ; {
		cs, err := repo.Changeset(ctx, id)
		if err != nil {
			return nil, nil, err
		}
		e := reference.LogEntry{ID: id.String(), Files: map[string]string{}}
		for _, ch := range cs.Changes {
			if ch.Op == object.OpDelete {
				e.Files[ch.Path] = ""
			} else {
				e.Files[ch.Path] = ch.Blob.String()
			}
		}
		log = append(log, e)
		if id == seed || len(cs.Parents) == 0 {
			break
		}
		id = cs.Parents[0]
	}
	for i, j := 0, len(log)-1; i < j; i, j = i+1, j-1 {
		log[i], log[j] = log[j], log[i]
	}
	root, err := repo.RootTree(ctx, head)
	if err != nil {
		return nil, nil, err
	}
	served, err := listTree(ctx, repo, root, "")
	return log, served, err
}

func listTree(ctx context.Context, repo store.Repo, id hashid.ID, prefix string) (map[string]string, error) {
	out := map[string]string{}
	b, err := repo.Object(ctx, id)
	if err != nil {
		return nil, err
	}
	t, err := object.DecodeTree(b)
	if err != nil {
		return nil, err
	}
	for _, e := range t.Entries {
		p := prefix + e.Name
		if e.Mode == object.ModeDir {
			sub, err := listTree(ctx, repo, e.ID, p+"/")
			if err != nil {
				return nil, err
			}
			for k, v := range sub {
				out[k] = v
			}
		} else {
			out[p] = e.ID.String()
		}
	}
	return out, nil
}
