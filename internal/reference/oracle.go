package reference

import (
	"container/heap"
	"io"
	"path/filepath"
	"sort"

	"trunkmere/internal/gen"
	"trunkmere/internal/history"
	"trunkmere/internal/object"
)

// Files written by the oracle.
const (
	QueriesFile  = "queries.jsonl"
	ExpectedFile = "expected.jsonl"
)

type pending struct {
	q    Query
	file int32
	ver  int32 // file_at and blame: version at Rev (-1 = absent)
}

type openDiff struct {
	q      Query
	before map[int32][2]int32 // file -> {path, version} just before Rev+1; path -1 = absent
	after  map[int32][2]int32 // same files at Rev2
}

// Oracle replays one generated history.
type Oracle struct {
	dir  string
	seed uint64

	paths   []string
	parent1 []int32
	parent2 []int32
	branch  []int32
	main    []int32

	// Main-line state, indexed by file.
	filePath []int32
	fileVer  []int32
	livePos  []int32
	live     []int32
	deleted  []int32 // recently deleted path IDs, for absent lookups
}

// Stats reports what the oracle produced.
type Stats struct {
	Queries   int            `json:"queries"`
	ByKind    map[string]int `json:"byKind"`
	Changeset int            `json:"changesetsReplayed"`
}

// Build replays dir's history, chooses n queries with a seeded generator,
// computes every answer, and writes queries.jsonl and expected.jsonl.
func Build(dir string, seed uint64, n int) (Stats, error) {
	o := &Oracle{dir: dir, seed: seed}
	var err error
	if o.paths, err = history.ReadPaths(filepath.Join(dir, gen.PathsFile)); err != nil {
		return Stats{}, err
	}
	if o.main, err = gen.ReadMain(filepath.Join(dir, gen.MainFile)); err != nil {
		return Stats{}, err
	}
	qs, ans, err := o.run(n)
	if err != nil {
		return Stats{}, err
	}
	st := Stats{Queries: len(qs), ByKind: map[string]int{}, Changeset: len(o.parent1)}
	for _, q := range qs {
		st.ByKind[q.Kind]++
	}
	if err := WriteJSONL(filepath.Join(dir, QueriesFile), qs); err != nil {
		return st, err
	}
	return st, WriteJSONL(filepath.Join(dir, ExpectedFile), ans)
}

// plan assigns each query a main-line position and a kind.
type planned struct {
	pos  int // index into o.main
	kind string
	span int // diff: number of main steps
}

func (o *Oracle) plan(n int) []planned {
	r := gen.Derive(o.seed, 9)
	kinds := []struct {
		kind  string
		share float64
	}{{KindFileAt, 0.30}, {KindHistory, 0.20}, {KindBlame, 0.15}, {KindMergeBase, 0.20}, {KindDiff, 0.15}}
	var out []planned
	// Queries start after the initial import so trees are non-trivial.
	start := len(o.main) / 20
	for _, k := range kinds {
		c := int(float64(n)*k.share + 0.5)
		for i := 0; i < c; i++ {
			p := planned{pos: start + r.Intn(len(o.main)-start), kind: k.kind}
			if k.kind == KindDiff {
				p.span = 1 + r.Intn(40)
				if p.pos+p.span >= len(o.main) {
					p.pos = len(o.main) - 1 - p.span
				}
			}
			out = append(out, p)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].pos < out[j].pos })
	return out
}

func (o *Oracle) run(n int) ([]Query, []Answer, error) {
	plan := o.plan(n)
	r := gen.Derive(o.seed, 10)
	h, err := history.Open(filepath.Join(o.dir, gen.HistoryFile))
	if err != nil {
		return nil, nil, err
	}
	defer h.Close()

	isMain := map[int32]int{} // changeset -> position on main
	for i, c := range o.main {
		isMain[c] = i
	}
	var pend []pending
	var diffs []*openDiff
	var mbPlans []planned
	var branchCs []int32
	nextPlan := 0
	id := 0
	var cs history.Changeset
	for {
		err := h.Next(&cs)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, err
		}
		o.parent1 = append(o.parent1, cs.Parent1)
		o.parent2 = append(o.parent2, cs.Parent2)
		o.branch = append(o.branch, cs.Branch)
		pos, onMain := isMain[cs.Index]
		if !onMain {
			branchCs = append(branchCs, cs.Index)
			continue
		}
		for _, d := range diffs {
			if d.q.Rev < cs.Index && cs.Index <= d.q.Rev2 {
				for _, c := range cs.Changes {
					if _, seen := d.before[c.File]; !seen {
						d.before[c.File] = o.state(c.File)
					}
				}
			}
		}
		o.apply(&cs)
		for _, d := range diffs {
			if d.after == nil && cs.Index == d.q.Rev2 {
				d.after = make(map[int32][2]int32, len(d.before))
				for f := range d.before {
					d.after[f] = o.state(f)
				}
			}
		}
		for nextPlan < len(plan) && plan[nextPlan].pos == pos {
			p := plan[nextPlan]
			nextPlan++
			q := Query{ID: id, Kind: p.kind, Rev: cs.Index}
			id++
			switch p.kind {
			case KindFileAt:
				if len(o.deleted) > 0 && r.Chance(0.1) {
					q.Path = o.paths[o.deleted[r.Intn(len(o.deleted))]]
					pend = append(pend, pending{q: q, file: -1, ver: -1})
					continue
				}
				fallthrough
			case KindHistory, KindBlame:
				f := o.live[r.Intn(len(o.live))]
				q.Path = o.paths[o.filePath[f]]
				pend = append(pend, pending{q: q, file: f, ver: o.fileVer[f]})
			case KindDiff:
				q.Rev2 = o.main[p.pos+p.span]
				diffs = append(diffs, &openDiff{q: q, before: map[int32][2]int32{}})
			case KindMergeBase:
				mbPlans = append(mbPlans, p)
				id-- // numbered after the pass
			}
		}
	}
	return o.answer(pend, diffs, mbPlans, branchCs, &id, r)
}

func (o *Oracle) state(f int32) [2]int32 {
	if int(f) >= len(o.livePos) || o.livePos[f] < 0 {
		return [2]int32{-1, -1}
	}
	return [2]int32{o.filePath[f], o.fileVer[f]}
}

func (o *Oracle) grow(f int32) {
	for int(f) >= len(o.filePath) {
		o.filePath = append(o.filePath, -1)
		o.fileVer = append(o.fileVer, -1)
		o.livePos = append(o.livePos, -1)
	}
}

func (o *Oracle) apply(cs *history.Changeset) {
	for _, c := range cs.Changes {
		o.grow(c.File)
		switch c.Op {
		case history.Add:
			o.livePos[c.File] = int32(len(o.live))
			o.live = append(o.live, c.File)
			o.filePath[c.File], o.fileVer[c.File] = c.Path, c.Version
		case history.Modify, history.Rename:
			if c.Op == history.Rename {
				o.remember(c.From)
			}
			o.filePath[c.File], o.fileVer[c.File] = c.Path, c.Version
		case history.Delete:
			p := o.livePos[c.File]
			last := o.live[len(o.live)-1]
			o.live[p] = last
			o.livePos[last] = p
			o.live = o.live[:len(o.live)-1]
			o.livePos[c.File] = -1
			o.remember(c.Path)
		}
	}
}

func (o *Oracle) remember(path int32) {
	if len(o.deleted) < 4096 {
		o.deleted = append(o.deleted, path)
	} else {
		o.deleted[int(path)%4096] = path
	}
}

func (o *Oracle) answer(pend []pending, diffs []*openDiff, mbPlans []planned, branchCs []int32, id *int, r *gen.RNG) ([]Query, []Answer, error) {
	vt, err := gen.LoadVersions(filepath.Join(o.dir, gen.HistoryFile))
	if err != nil {
		return nil, nil, err
	}
	content := gen.NewContent(o.seed, vt, 1<<18)
	var qs []Query
	var as []Answer

	// History answers need every main-line change to the queried files.
	touch := map[int32][]int32{}
	for _, p := range pend {
		if p.q.Kind == KindHistory {
			touch[p.file] = nil
		}
	}
	if err := o.collectTouches(touch); err != nil {
		return nil, nil, err
	}

	for _, p := range pend {
		a := Answer{ID: p.q.ID}
		switch p.q.Kind {
		case KindFileAt:
			if p.ver < 0 {
				a.Absent = true
				break
			}
			b, err := content.Bytes(p.ver)
			if err != nil {
				return nil, nil, err
			}
			a.Blob = object.BlobID(b).String()
		case KindHistory:
			list := touch[p.file]
			for i := len(list) - 1; i >= 0 && len(a.Changesets) < HistoryLimit; i-- {
				if list[i] <= p.q.Rev {
					a.Changesets = append(a.Changesets, list[i])
				}
			}
		case KindBlame:
			lines, err := blame(content, vt, p.ver)
			if err != nil {
				return nil, nil, err
			}
			a.Lines = lines
		}
		qs = append(qs, p.q)
		as = append(as, a)
	}
	for _, d := range diffs {
		qs = append(qs, d.q)
		as = append(as, Answer{ID: d.q.ID, Changes: o.finishDiff(d)})
	}
	for range mbPlans {
		q := Query{ID: *id, Kind: KindMergeBase}
		*id++
		if len(branchCs) > 0 && r.Chance(0.8) {
			x := branchCs[r.Intn(len(branchCs))]
			q.Rev = x
			q.Rev2 = o.mainAfter(x, 1+r.Intn(2000))
		} else {
			a := o.main[len(o.main)/20+r.Intn(len(o.main)-len(o.main)/20)]
			q.Rev, q.Rev2 = a, o.mainAfter(a, r.Intn(500))
		}
		base := o.mergeBase(q.Rev, q.Rev2)
		qs = append(qs, q)
		as = append(as, Answer{ID: q.ID, Base: &base})
	}
	// Order by ID so the files read naturally.
	idx := make([]int, len(qs))
	for i := range idx {
		idx[i] = i
	}
	sort.Slice(idx, func(i, j int) bool { return qs[idx[i]].ID < qs[idx[j]].ID })
	q2, a2 := make([]Query, len(qs)), make([]Answer, len(as))
	for i, k := range idx {
		q2[i], a2[i] = qs[k], as[k]
	}
	return q2, a2, nil
}

func (o *Oracle) collectTouches(touch map[int32][]int32) error {
	if len(touch) == 0 {
		return nil
	}
	mainSet := make(map[int32]bool, len(o.main))
	for _, c := range o.main {
		mainSet[c] = true
	}
	h, err := history.Open(filepath.Join(o.dir, gen.HistoryFile))
	if err != nil {
		return err
	}
	defer h.Close()
	var cs history.Changeset
	for {
		err := h.Next(&cs)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if !mainSet[cs.Index] {
			continue
		}
		for _, c := range cs.Changes {
			if l, ok := touch[c.File]; ok {
				touch[c.File] = append(l, cs.Index)
			}
		}
	}
}

// mainAfter returns the main changeset `steps` positions after the first
// main changeset with index >= c.
func (o *Oracle) mainAfter(c int32, steps int) int32 {
	i := sort.Search(len(o.main), func(i int) bool { return o.main[i] >= c })
	i += steps
	if i >= len(o.main) {
		i = len(o.main) - 1
	}
	return o.main[i]
}

func (o *Oracle) finishDiff(d *openDiff) []DiffEntry {
	var out []DiffEntry
	for f, b := range d.before {
		a := d.after[f]
		switch {
		case b[0] < 0 && a[0] < 0:
		case b[0] < 0:
			out = append(out, DiffEntry{Path: o.paths[a[0]], Status: "A"})
		case a[0] < 0:
			out = append(out, DiffEntry{Path: o.paths[b[0]], Status: "D"})
		case a[0] != b[0]:
			out = append(out, DiffEntry{Path: o.paths[a[0]], Status: "R", From: o.paths[b[0]]})
		case a[1] != b[1]:
			out = append(out, DiffEntry{Path: o.paths[a[0]], Status: "M"})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// blame returns, for each line of version v, the changeset that introduced
// it, by replaying the file's version chain from its first version.
func blame(content *gen.Content, vt *gen.VersionTable, v int32) ([]int32, error) {
	var chain []int32
	for cur := v; cur >= 0; cur = vt.Base[cur] {
		chain = append(chain, cur)
	}
	var prevLines []string
	var origin []int32
	for i := len(chain) - 1; i >= 0; i-- {
		ver := chain[i]
		lines, err := content.Lines(ver)
		if err != nil {
			return nil, err
		}
		m := Match(prevLines, lines)
		next := make([]int32, len(lines))
		for j, k := range m {
			if k >= 0 {
				next[j] = origin[k]
			} else {
				next[j] = vt.Cs[ver]
			}
		}
		prevLines, origin = lines, next
	}
	return origin, nil
}

// mergeBase returns the best common ancestor of a and b with the highest
// index. Changesets are numbered in topological order (parents first), so
// walking in decreasing index visits every node after all its descendants.
func (o *Oracle) mergeBase(a, b int32) int32 {
	const (
		fromA = 1 << iota
		fromB
		stale
	)
	flags := map[int32]int{a: fromA}
	flags[b] |= fromB
	pq := &maxHeap{}
	heap.Push(pq, a)
	if b != a {
		heap.Push(pq, b)
	}
	var found []int32
	active := func() bool {
		for _, c := range *pq {
			if flags[c]&stale == 0 {
				return true
			}
		}
		return false
	}
	for pq.Len() > 0 && active() {
		c := heap.Pop(pq).(int32)
		f := flags[c]
		if f&(fromA|fromB) == fromA|fromB && f&stale == 0 {
			found = append(found, c)
			f |= stale
			flags[c] = f
		}
		for _, p := range []int32{o.parent1[c], o.parent2[c]} {
			if p < 0 {
				continue
			}
			old, seen := flags[p]
			nf := old | f
			if !seen || nf != old {
				flags[p] = nf
				if !seen {
					heap.Push(pq, p)
				}
			}
		}
	}
	// Nodes are visited in decreasing index, so the first one found is the
	// best common ancestor with the highest index.
	if len(found) == 0 {
		return -1
	}
	return found[0]
}

type maxHeap []int32

func (h maxHeap) Len() int            { return len(h) }
func (h maxHeap) Less(i, j int) bool  { return h[i] > h[j] }
func (h maxHeap) Swap(i, j int)       { h[i], h[j] = h[j], h[i] }
func (h *maxHeap) Push(x interface{}) { *h = append(*h, x.(int32)) }
func (h *maxHeap) Pop() interface{} {
	old := *h
	x := old[len(old)-1]
	*h = old[:len(old)-1]
	return x
}
