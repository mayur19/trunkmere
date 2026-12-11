package runner

import (
	"bufio"
	"context"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"trunkmere/internal/gen"
	"trunkmere/internal/gitpack"
	"trunkmere/internal/ingest"
	"trunkmere/internal/store"
)

// GitDirs lists the generated Git repositories for a profile.
func GitDirs(dataDir string) ([]string, error) {
	ms, err := filepath.Glob(filepath.Join(dataDir, "git", "repo*"))
	sort.Strings(ms)
	return ms, err
}

// readExpected loads "commit tree" pairs.
func readExpected(path string) (map[gitpack.OID]gitpack.OID, []gitpack.OID, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	m := map[gitpack.OID]gitpack.OID{}
	var order []gitpack.OID
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		c, t, ok := strings.Cut(sc.Text(), " ")
		if !ok {
			return nil, nil, fmt.Errorf("bad line in %s", path)
		}
		var co, to gitpack.OID
		if n, err := hex.Decode(co[:], []byte(c)); err != nil || n != 20 {
			return nil, nil, fmt.Errorf("bad commit ID in %s", path)
		}
		if n, err := hex.Decode(to[:], []byte(t)); err != nil || n != 20 {
			return nil, nil, fmt.Errorf("bad tree ID in %s", path)
		}
		m[co] = to
		order = append(order, co)
	}
	return m, order, sc.Err()
}

// GitIngest imports each generated Git repository into a fresh store and
// checks, commit by commit, that the stored tree exports to the same Git
// tree ID. A commit passes only if its tree ID matches exactly.
func GitIngest(ctx context.Context, e Env) error {
	start := time.Now()
	r := e.result("git_ingest")
	repos, err := GitDirs(e.DataDir)
	if err != nil || len(repos) == 0 {
		return fmt.Errorf("git_ingest: no repositories under %s/git (run tm gen first)", e.DataDir)
	}
	type rep struct {
		exp   map[gitpack.OID]gitpack.OID
		order []gitpack.OID
	}
	var all []rep
	for _, d := range repos {
		exp, order, err := readExpected(filepath.Join(d, gen.GitExpected))
		if err != nil {
			return err
		}
		all = append(all, rep{exp, order})
		r.Total += int64(len(order))
	}
	detail := map[string]string{}
	err = func() error {
		for i, d := range repos {
			sdir, err := os.MkdirTemp("", "trunkmere-git-")
			if err != nil {
				return err
			}
			defer os.RemoveAll(sdir)
			repo, err := store.Open(ctx, store.Options{Dir: sdir})
			if err != nil {
				return err
			}
			ids, err := ingest.Git(ctx, repo, filepath.Join(d, ".git"))
			if err != nil {
				repo.Close()
				return err
			}
			pass := 0
			for _, c := range all[i].order {
				id, ok := ids[c]
				if !ok {
					continue
				}
				tree, err := ingest.GitTree(ctx, repo, id)
				if err != nil {
					repo.Close()
					return err
				}
				if tree == all[i].exp[c] {
					pass++
				}
			}
			repo.Close()
			r.Pass += int64(pass)
			detail[filepath.Base(d)] = fmt.Sprintf("%d/%d", pass, len(all[i].order))
		}
		return nil
	}()
	r.Detail = detail
	r.Finish(start, err)
	return e.emit(r)
}
