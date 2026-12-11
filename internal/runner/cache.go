package runner

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"trunkmere/internal/hashid"
	"trunkmere/internal/object"

	"trunkmere/internal/gen"
	"trunkmere/internal/ingest"
	"trunkmere/internal/store"
	"trunkmere/internal/tier"
)

// MinHitRate is the bar for every tier on the CI trace.
const MinHitRate = 0.99

// Cache replays the CI checkout trace through daemons, regional caches and
// the server. A job passes when every file it checked out matches the
// content its tree names. The bar also needs a hit rate of at least 99% at
// the daemon and regional tiers (server-tier hits are store cache hits).
func Cache(ctx context.Context, e Env) error {
	start := time.Now()
	r := e.result("cache_tiers")
	var jobs int64
	if err := gen.ReadCI(filepath.Join(e.DataDir, gen.CIFile), func(gen.Job) error { jobs++; return nil }); err != nil {
		return fmt.Errorf("cache: %w (run tm gen first)", err)
	}
	r.Total = jobs
	dirs, err := gen.ReadDirs(filepath.Join(e.DataDir, gen.DirsFile))
	if err != nil {
		return err
	}
	stats := map[string]tier.Stats{}
	err = func() error {
		sdir, err := os.MkdirTemp("", "trunkmere-cache-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(sdir)
		repo, err := store.Open(ctx, store.Options{Dir: sdir})
		if err != nil {
			return err
		}
		defer repo.Close()
		m, err := ingest.Generated(ctx, repo, e.DataDir, e.Seed)
		if err != nil {
			return err
		}
		top, err := tier.NewServer(repo)
		if err != nil {
			return err
		}
		regions := make([]tier.Getter, gen.Regions)
		for i := range regions {
			if regions[i], err = tier.NewCache(top, 8<<30); err != nil {
				return err
			}
		}
		daemons := make([]tier.Getter, gen.Nodes)
		for i := range daemons {
			if daemons[i], err = tier.NewDaemon(regions[i%gen.Regions], tier.DaemonOptions{CacheBytes: 2 << 30}); err != nil {
				return err
			}
		}
		work, err := os.MkdirTemp("", "trunkmere-ws-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(work)
		err = gen.ReadCI(filepath.Join(e.DataDir, gen.CIFile), func(j gen.Job) error {
			root, err := repo.RootTree(ctx, m[j.Rev])
			if err != nil {
				return err
			}
			want := make([]string, len(j.Dirs))
			for i, d := range j.Dirs {
				want[i] = dirs[d]
			}
			dest := filepath.Join(work, fmt.Sprint(j.Node))
			os.RemoveAll(dest)
			if _, err := tier.Checkout(ctx, daemons[j.Node], root, want, dest); err != nil {
				return err
			}
			ok, err := verifyCheckout(ctx, repo, root, want, dest)
			if err != nil {
				return err
			}
			if ok {
				r.Pass++
			}
			return nil
		})
		if err != nil {
			return err
		}
		stats["server"] = top.Stats()
		stats["regional"] = sum(regions)
		stats["daemon"] = sum(daemons)
		return nil
	}()
	detail := map[string]any{"jobs": jobs, "minHitRate": MinHitRate}
	for k, s := range stats {
		detail[k] = fmt.Sprintf("%.4f", s.HitRate())
	}
	r.Detail = detail
	r.Finish(start, err)
	if r.Status == "PASS" && (stats["daemon"].HitRate() < MinHitRate || stats["regional"].HitRate() < MinHitRate) {
		r.Status = "FAIL"
		r.Blocker = "hit rate below 99% at a tier"
	}
	return e.emit(r)
}

func sum(gs []tier.Getter) tier.Stats {
	var t tier.Stats
	for _, g := range gs {
		s := g.Stats()
		t.Requests += s.Requests
		t.Hits += s.Hits
		t.Misses += s.Misses
		t.BytesServed += s.BytesServed
		t.BytesFetched += s.BytesFetched
	}
	return t
}

// verifyCheckout compares every file under the requested directories in
// the served tree with what the client wrote, byte for byte via blob IDs,
// and checks that nothing else was written.
func verifyCheckout(ctx context.Context, repo store.Repo, root hashid.ID, dirs []string, dest string) (bool, error) {
	want := map[string]string{}
	all, err := listTree(ctx, repo, root, "")
	if err != nil {
		return false, err
	}
	for p, id := range all {
		for _, d := range dirs {
			if strings.HasPrefix(p, d+"/") {
				want[p] = id
				break
			}
		}
	}
	got := 0
	walkErr := filepath.WalkDir(dest, func(path string, de fs.DirEntry, err error) error {
		if err != nil || de.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dest, path)
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if want[filepath.ToSlash(rel)] != object.BlobID(body).String() {
			return errMismatch
		}
		got++
		return nil
	})
	if walkErr == errMismatch {
		return false, nil
	}
	if walkErr != nil {
		return false, walkErr
	}
	return got == len(want), nil
}

var errMismatch = errors.New("checkout mismatch")
