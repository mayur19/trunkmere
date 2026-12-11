package runner

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"trunkmere/internal/gen"
	"trunkmere/internal/hashid"
	"trunkmere/internal/history"
	"trunkmere/internal/object"
	"trunkmere/internal/wal"
)

// SelfTest checks the test inputs and the parts that exist, not the
// server. Its lines never count toward the bars.
func SelfTest(ctx context.Context, e Env) error {
	if err := selfGit(ctx, e); err != nil {
		return err
	}
	return selfWAL(e)
}

// selfGit asks the git command-line tool, if installed, to index and fsck
// every generated repository and to confirm the head tree in expected.txt.
func selfGit(ctx context.Context, e Env) error {
	start := time.Now()
	r := Result{Bar: "selftest_git_corpus", Profile: e.Profile}
	repos, err := GitDirs(e.DataDir)
	if err != nil {
		return err
	}
	r.Total = int64(len(repos))
	if _, err := exec.LookPath("git"); err != nil {
		r.Finish(start, fmt.Errorf("git not installed; skipped"))
		r.Print(e.Out)
		return nil
	}
	for _, d := range repos {
		if abs, err := filepath.Abs(d); err == nil {
			d = abs
		}
		packs, _ := filepath.Glob(filepath.Join(d, ".git", "objects", "pack", "*.pack"))
		ok := len(packs) == 1
		for _, p := range packs {
			idx := strings.TrimSuffix(p, ".pack") + ".idx"
			if !fileExists(idx) {
				ok = ok && exec.CommandContext(ctx, "git", "-C", d, "index-pack", p).Run() == nil
			}
		}
		ok = ok && exec.CommandContext(ctx, "git", "-C", d, "fsck", "--no-dangling", "--no-progress").Run() == nil
		out, err := exec.CommandContext(ctx, "git", "-C", d, "rev-parse", "main", "main^{tree}").Output()
		_, order, eerr := readExpected(filepath.Join(d, gen.GitExpected))
		if err != nil || eerr != nil || len(order) == 0 {
			ok = false
		} else {
			exp, _, _ := readExpected(filepath.Join(d, gen.GitExpected))
			head := order[len(order)-1]
			want := head.String() + "\n" + exp[head].String() + "\n"
			ok = ok && string(out) == want
		}
		if ok {
			r.Pass++
		}
	}
	r.Finish(start, nil)
	r.Print(e.Out)
	return nil
}

// selfWAL frames the first changesets of the generated history (with stand-
// in blob IDs), then cuts the segment at every byte and checks recovery
// returns exactly the whole records before the cut.
func selfWAL(e Env) error {
	start := time.Now()
	r := Result{Bar: "selftest_wal_framing", Profile: e.Profile}
	h, err := history.Open(filepath.Join(e.DataDir, gen.HistoryFile))
	if err != nil {
		return err
	}
	defer h.Close()
	paths, err := history.ReadPaths(filepath.Join(e.DataDir, gen.PathsFile))
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	w, _ := wal.NewWriter(&buf)
	var cs history.Changeset
	var ends []int64
	for n := 0; n < 200; {
		err := h.Next(&cs)
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if len(cs.Changes) > 2000 {
			continue // skip import chunks; this is about framing
		}
		oc := &object.Changeset{Author: fmt.Sprint(cs.Author), TimeMs: cs.TimeMs}
		for _, c := range cs.Changes {
			ch := object.Change{Path: paths[c.Path]}
			switch c.Op {
			case history.Delete:
				ch.Op = object.OpDelete
			default:
				ch.Op, ch.Mode = object.OpModify, object.ModeFile
				ch.Blob = hashid.Of(hashid.KindBlob, []byte(fmt.Sprint(c.Version)))
			}
			oc.Changes = append(oc.Changes, ch)
		}
		if err := oc.Normalize(); err != nil {
			return err
		}
		b, err := oc.Encode()
		if err != nil {
			return err
		}
		w.Append(wal.TypeChangeset, b)
		ends = append(ends, w.Offset())
		n++
	}
	seg := buf.Bytes()
	r.Total = int64(len(seg) - len(wal.Header) + 1)
	k := 0
	for cut := len(wal.Header); cut <= len(seg); cut++ {
		for k < len(ends) && ends[k] <= int64(cut) {
			k++
		}
		res, err := wal.Scan(bytes.NewReader(seg[:cut]))
		if err == nil && len(res.Records) == k {
			r.Pass++
		}
	}
	r.Finish(start, nil)
	r.Print(e.Out)
	return nil
}
