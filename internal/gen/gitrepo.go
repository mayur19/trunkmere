package gen

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"trunkmere/internal/gitpack"
	"trunkmere/internal/history"
)

// GitExpected is the per-repository answer file: one "commit tree" pair of
// hex IDs per commit, oldest first.
const GitExpected = "expected.txt"

type gitDir struct {
	files map[string]gitpack.OID
	dirs  map[string]*gitDir
	id    gitpack.OID
	dirty bool
}

func newGitDir() *gitDir {
	return &gitDir{files: map[string]gitpack.OID{}, dirs: map[string]*gitDir{}, dirty: true}
}

func (d *gitDir) walk(parts []string, create bool) *gitDir {
	cur := d
	for _, p := range parts {
		cur.dirty = true
		nx := cur.dirs[p]
		if nx == nil {
			if !create {
				return nil
			}
			nx = newGitDir()
			cur.dirs[p] = nx
		}
		cur = nx
	}
	cur.dirty = true
	return cur
}

func (d *gitDir) set(path string, id gitpack.OID) {
	parts := strings.Split(path, "/")
	d.walk(parts[:len(parts)-1], true).files[parts[len(parts)-1]] = id
}

func (d *gitDir) remove(path string) {
	parts := strings.Split(path, "/")
	stack := []*gitDir{d}
	cur := d
	for _, p := range parts[:len(parts)-1] {
		cur.dirty = true
		cur = cur.dirs[p]
		if cur == nil {
			return
		}
		stack = append(stack, cur)
	}
	cur.dirty = true
	delete(cur.files, parts[len(parts)-1])
	// Git has no empty directories: prune upward.
	for i := len(stack) - 1; i > 0; i-- {
		n := stack[i]
		if len(n.files) == 0 && len(n.dirs) == 0 {
			delete(stack[i-1].dirs, parts[i-1])
		}
	}
}

func (d *gitDir) hash(pw *gitpack.PackWriter) (gitpack.OID, error) {
	if !d.dirty {
		return d.id, nil
	}
	entries := make([]gitpack.TreeEntry, 0, len(d.files)+len(d.dirs))
	for n, id := range d.files {
		entries = append(entries, gitpack.TreeEntry{Name: n, ID: id})
	}
	names := make([]string, 0, len(d.dirs))
	for n := range d.dirs {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		id, err := d.dirs[n].hash(pw)
		if err != nil {
			return id, err
		}
		entries = append(entries, gitpack.TreeEntry{Name: n, IsDir: true, ID: id})
	}
	id, err := pw.Add(gitpack.Tree, gitpack.EncodeTree(entries))
	if err != nil {
		return id, err
	}
	d.id, d.dirty = id, false
	return id, nil
}

// GitRepoStats describes one generated repository.
type GitRepoStats struct {
	Dir     string `json:"dir"`
	Commits int    `json:"commits"`
	Objects int    `json:"objects"`
	Files   int    `json:"liveFiles"`
}

// GenerateGitRepo writes a bare-bones Git repository (HEAD, config, one ref,
// one pack, no index file) for a linear history, plus expected.txt.
func GenerateGitRepo(dir string, seed uint64, size GitRepoSize) (GitRepoStats, error) {
	st := GitRepoStats{Dir: dir}
	work := filepath.Join(dir, "source")
	gitDirPath := filepath.Join(dir, ".git")
	for _, d := range []string{work, filepath.Join(gitDirPath, "objects", "pack"), filepath.Join(gitDirPath, "refs", "heads")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return st, err
		}
	}
	hs, err := GenerateHistory(work, HistoryParams{Seed: seed, Files: size.Files, Changesets: size.Commits, Authors: 40, NoBranches: true, ImportChunk: size.Files})
	if err != nil {
		return st, err
	}
	paths, err := history.ReadPaths(filepath.Join(work, PathsFile))
	if err != nil {
		return st, err
	}
	vt, err := LoadVersions(filepath.Join(work, HistoryFile))
	if err != nil {
		return st, err
	}
	content := NewContent(seed, vt, 1<<16)
	tmpPack := filepath.Join(gitDirPath, "objects", "pack", "tmp.pack")
	pw, err := gitpack.CreatePack(tmpPack)
	if err != nil {
		return st, err
	}
	exp, err := os.Create(filepath.Join(dir, GitExpected))
	if err != nil {
		return st, err
	}
	ew := bufio.NewWriter(exp)
	r, err := history.Open(filepath.Join(work, HistoryFile))
	if err != nil {
		return st, err
	}
	root := newGitDir()
	var parent []gitpack.OID
	var cs history.Changeset
	for {
		err := r.Next(&cs)
		if err == io.EOF {
			break
		}
		if err != nil {
			return st, err
		}
		for _, c := range cs.Changes {
			if c.Op == history.Delete || c.Op == history.Rename {
				from := c.Path
				if c.Op == history.Rename {
					from = c.From
				}
				root.remove(paths[from])
			}
			if c.Op != history.Delete {
				body, err := content.Bytes(c.Version)
				if err != nil {
					return st, err
				}
				id, err := pw.Add(gitpack.Blob, body)
				if err != nil {
					return st, err
				}
				root.set(paths[c.Path], id)
			}
		}
		tree, err := root.hash(pw)
		if err != nil {
			return st, err
		}
		author := fmt.Sprintf("dev%d", cs.Author)
		commit, err := pw.Add(gitpack.Commit, gitpack.EncodeCommit(tree, parent, author, cs.TimeMs/1000, fmt.Sprintf("change %d", cs.Index)))
		if err != nil {
			return st, err
		}
		fmt.Fprintf(ew, "%s %s\n", commit, tree)
		parent = []gitpack.OID{commit}
		st.Commits++
	}
	r.Close()
	if err := ew.Flush(); err != nil {
		return st, err
	}
	exp.Close()
	st.Objects = pw.Count()
	if err := pw.Close(); err != nil {
		return st, err
	}
	sum, err := packChecksum(tmpPack)
	if err != nil {
		return st, err
	}
	if err := os.Rename(tmpPack, filepath.Join(gitDirPath, "objects", "pack", "pack-"+sum+".pack")); err != nil {
		return st, err
	}
	files := map[string]string{
		"HEAD":            "ref: refs/heads/main\n",
		"config":          "[core]\n\trepositoryformatversion = 0\n\tbare = false\n",
		"refs/heads/main": parent[0].String() + "\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(gitDirPath, name), []byte(body), 0o644); err != nil {
			return st, err
		}
	}
	st.Files = hs.LiveFiles
	// The source history is only needed to build the repo.
	return st, os.RemoveAll(work)
}

func packChecksum(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return "", err
	}
	b := make([]byte, 20)
	if _, err := f.ReadAt(b, fi.Size()-20); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
