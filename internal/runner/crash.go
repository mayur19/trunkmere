package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"trunkmere/internal/gen"
	"trunkmere/internal/hashid"
	"trunkmere/internal/object"
	"trunkmere/internal/store"
)

// crashWorkload returns the number of commits in the crash workload and
// the minimum number of crash points a run must reach. Every durable write
// step the store reports through its fault hook during the workload is a
// crash point; until the store exists the planned minimum is the total.
func crashWorkload(full bool) (commits, minPoints int) {
	if full {
		return 400, 2000
	}
	return 40, 200
}

var errCrash = errors.New("simulated crash")

// Crash enumerates every durable write step of a fixed workload, then for
// each step runs the workload again, crashes there, reopens the store and
// checks that the log is a prefix of the clean run and that every
// acknowledged commit survived.
func Crash(ctx context.Context, e Env) error {
	start := time.Now()
	r := e.result("crash")
	commits, minPoints := crashWorkload(e.Full)
	r.Total = int64(minPoints)
	err := func() error {
		var steps []string
		clean, err := crashRun(ctx, e, commits, func(s string) error { steps = append(steps, s); return nil }, nil)
		if err != nil {
			return err
		}
		if len(steps) < minPoints {
			return fmt.Errorf("store reported %d write steps, the workload needs at least %d", len(steps), minPoints)
		}
		r.Total = int64(len(steps))
		for i := range steps {
			n := 0
			hook := func(string) error {
				n++
				if n == i+1 {
					return errCrash
				}
				return nil
			}
			ok, err := crashRun(ctx, e, commits, hook, clean)
			if err != nil {
				return err
			}
			if ok != nil {
				r.Pass++
			}
		}
		return nil
	}()
	r.Detail = map[string]int{"commits": commits, "minimumCrashPoints": minPoints}
	r.Finish(start, err)
	return e.emit(r)
}

// crashRun runs the workload with hook installed. With clean == nil it is
// the counting run and returns the full log. Otherwise it crashes, reopens,
// verifies against clean, and returns a non-nil log if recovery was right.
func crashRun(ctx context.Context, e Env, commits int, hook func(string) error, clean []hashid.ID) ([]hashid.ID, error) {
	dir, err := os.MkdirTemp("", "trunkmere-crash-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	var clock int64 = 1_700_000_000_000
	opts := store.Options{Dir: dir, FaultHook: hook, Clock: func() int64 { clock++; return clock }}
	repo, err := store.Open(ctx, opts)
	if err != nil {
		return nil, err
	}
	rng := gen.Derive(e.Seed, 30)
	var acked []hashid.ID
	var base hashid.ID
	crashed := false
	for k := 0; k < commits; k++ {
		body := []byte(fmt.Sprintf("crash workload commit %d %d\n", k, rng.Uint64()))
		id := object.BlobID(body)
		ch := object.Change{Path: fmt.Sprintf("dir%02d/file%04d.txt", k%17, k), Op: object.OpAdd, Mode: object.ModeFile, Blob: id}
		res, err := repo.Commit(ctx, store.CommitRequest{Ref: "main", Base: base, Author: "crash", Message: fmt.Sprint(k), Changes: []object.Change{ch}, Blobs: map[hashid.ID][]byte{id: body}})
		if errors.Is(err, errCrash) {
			crashed = true
			break
		}
		if err != nil {
			return nil, err
		}
		acked = append(acked, res.ID)
		base = res.ID
	}
	if clean == nil {
		repo.Close()
		return acked, nil
	}
	if !crashed {
		return nil, fmt.Errorf("crash point never reached")
	}
	// Abandon the crashed store without closing it, then recover.
	opts.FaultHook = nil
	repo2, err := store.Open(ctx, opts)
	if err != nil {
		return nil, nil // failing to reopen is a failed crash point
	}
	defer repo2.Close()
	var log []hashid.ID
	head, err := repo2.Resolve(ctx, "main")
	for err == nil && !head.IsZero() {
		log = append([]hashid.ID{head}, log...)
		cs, cerr := repo2.Changeset(ctx, head)
		if cerr != nil || len(cs.Parents) == 0 {
			break
		}
		head = cs.Parents[0]
	}
	if len(log) < len(acked) || len(log) > len(clean) {
		return nil, nil
	}
	for i := range log {
		if log[i] != clean[i] {
			return nil, nil
		}
	}
	return log, nil
}
