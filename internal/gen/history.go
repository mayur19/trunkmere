package gen

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"trunkmere/internal/history"
)

// HistoryParams sizes one generated history.
type HistoryParams struct {
	Seed        uint64
	Files       int
	Changesets  int
	Authors     int
	NoBranches  bool // linear history (used for the Git corpus)
	ImportChunk int  // files per initial-import changeset; 0 means 50,000
}

// HistoryStats summarises what was generated.
type HistoryStats struct {
	Changesets int   `json:"changesets"`
	MainRevs   int   `json:"mainRevs"`
	Branches   int   `json:"branches"`
	Merges     int   `json:"merges"`
	Conflicts  int   `json:"mergeConflicts"`
	Paths      int   `json:"paths"`
	Dirs       int   `json:"dirs"`
	FilesEver  int   `json:"filesEver"`
	LiveFiles  int   `json:"liveFiles"`
	Versions   int   `json:"versions"`
	Changes    int64 `json:"changes"`
	Adds       int64 `json:"adds"`
	Modifies   int64 `json:"modifies"`
	Deletes    int64 `json:"deletes"`
	Renames    int64 `json:"renames"`
	MaxDepth   int   `json:"maxDirDepth"`
}

// Output file names inside a profile directory.
const (
	HistoryFile = "history.bin"
	PathsFile   = "paths.bin"
	DirsFile    = "dirs.txt"
	MainFile    = "main.bin" // main-line changeset indexes, uint32 little endian
)

// maxDirFiles is the soft limit on files directly inside one directory.
const maxDirFiles = 256

// maxDirKids is the soft limit on subdirectories of one directory.
const maxDirKids = 48

type branchFile struct {
	ver   int32
	path  int32
	added bool
}

type branch struct {
	id      int32
	fork    int32 // main head when the branch was opened
	tip     int32 // -1 until the first branch commit
	touched map[int32]*branchFile
	order   []int32
}

type histGen struct {
	p   HistoryParams
	r   *RNG
	out *history.Writer

	pathW   *bufio.Writer
	pathF   *os.File
	paths   int32
	nameCtr int

	dirs     []string
	dirDepth []int
	dirFiles [][]int32
	dirKids  [][]int32

	filePath   []int32
	fileVer    []int32
	fileDir    []int32
	livePos    []int32
	dirPos     []int32
	lastPathCs []int32
	lastModCs  []int32
	live       []int32

	versions int32
	next     int32 // next changeset index
	mainHead int32
	mainRevs []int32
	timeMs   int64

	open     []*branch
	branches int32
	st       HistoryStats
	changes  []history.Change
	stamp    []int32 // stamp[f] == next+1 when f already changed in the open changeset
}

// GenerateHistory writes history.bin, paths.bin, dirs.txt and main.bin into
// dir and returns summary statistics.
func GenerateHistory(dir string, p HistoryParams) (HistoryStats, error) {
	if p.Files < 10 || p.Changesets < 2 {
		return HistoryStats{}, fmt.Errorf("gen: history too small (%d files, %d changesets)", p.Files, p.Changesets)
	}
	if p.ImportChunk == 0 {
		p.ImportChunk = 50_000
	}
	if p.Authors < 1 {
		p.Authors = 1
	}
	g := &histGen{p: p, r: Derive(p.Seed, 1), mainHead: -1, timeMs: 1_704_067_200_000}
	var err error
	if g.out, err = history.Create(filepath.Join(dir, HistoryFile)); err != nil {
		return g.st, err
	}
	if g.pathF, err = os.Create(filepath.Join(dir, PathsFile)); err != nil {
		return g.st, err
	}
	g.pathW = bufio.NewWriterSize(g.pathF, 4<<20)
	for _, t := range topLevel {
		g.dirs = append(g.dirs, t)
		g.dirDepth = append(g.dirDepth, 1)
		g.dirFiles = append(g.dirFiles, nil)
		g.dirKids = append(g.dirKids, nil)
	}
	if err := g.run(); err != nil {
		return g.st, err
	}
	if err := g.out.Close(); err != nil {
		return g.st, err
	}
	if err := g.pathW.Flush(); err != nil {
		return g.st, err
	}
	if err := g.pathF.Close(); err != nil {
		return g.st, err
	}
	if err := g.writeDirs(filepath.Join(dir, DirsFile)); err != nil {
		return g.st, err
	}
	if err := writeMain(filepath.Join(dir, MainFile), g.mainRevs); err != nil {
		return g.st, err
	}
	g.st.Changesets = int(g.next)
	g.st.MainRevs = len(g.mainRevs)
	g.st.Paths = int(g.paths)
	g.st.Dirs = len(g.dirs)
	g.st.FilesEver = len(g.filePath)
	g.st.LiveFiles = len(g.live)
	g.st.Versions = int(g.versions)
	return g.st, nil
}

func (g *histGen) run() error {
	importFiles := g.p.Files * 6 / 10
	for done := 0; done < importFiles; {
		n := g.p.ImportChunk
		if importFiles-done < n {
			n = importFiles - done
		}
		g.changes = g.changes[:0]
		for i := 0; i < n; i++ {
			g.addFile(g.pickDirForAdd(-1), g.next)
		}
		done += n
		if err := g.emitMain(); err != nil {
			return err
		}
	}
	for g.next < int32(g.p.Changesets) {
		remaining := int32(g.p.Changesets) - g.next
		// Leave room to merge every open branch before the end.
		if !g.p.NoBranches && remaining <= int32(len(g.open)) {
			if err := g.mergeBranch(len(g.open) - 1); err != nil {
				return err
			}
			continue
		}
		switch u := g.r.Float(); {
		case g.p.NoBranches:
			if err := g.mainCommit(); err != nil {
				return err
			}
		case u < 0.02 && len(g.open) < 8:
			g.branches++
			g.open = append(g.open, &branch{id: g.branches, fork: g.mainHead, tip: -1, touched: map[int32]*branchFile{}})
			g.st.Branches++
		case u < 0.08 && len(g.open) > 0:
			if err := g.branchCommit(g.open[g.r.Intn(len(g.open))]); err != nil {
				return err
			}
		case u < 0.095 && len(g.open) > 0:
			if err := g.mergeBranch(g.r.Intn(len(g.open))); err != nil {
				return err
			}
		default:
			if err := g.mainCommit(); err != nil {
				return err
			}
		}
	}
	return nil
}

// ---- paths and directories ----

func (g *histGen) newPath(dir int32) int32 {
	g.nameCtr++
	s := g.dirs[dir] + "/" + fileName(g.r, g.nameCtr)
	var b [binary.MaxVarintLen64]byte
	n := binary.PutUvarint(b[:], uint64(len(s)))
	g.pathW.Write(b[:n])
	g.pathW.WriteString(s)
	id := g.paths
	g.paths++
	return id
}

func (g *histGen) newDir(parent int) int32 {
	// A directory with many subdirectories pushes new ones further down.
	for len(g.dirKids[parent]) >= maxDirKids && g.dirDepth[parent] < 8 {
		parent = int(g.dirKids[parent][g.r.Intn(len(g.dirKids[parent]))])
	}
	d := g.dirDepth[parent] + 1
	id := int32(len(g.dirs))
	g.dirs = append(g.dirs, g.dirs[parent]+"/"+word(g.r)+strconv.Itoa(len(g.dirKids[parent])))
	g.dirDepth = append(g.dirDepth, d)
	g.dirFiles = append(g.dirFiles, nil)
	g.dirKids = append(g.dirKids, nil)
	g.dirKids[parent] = append(g.dirKids[parent], id)
	if d > g.st.MaxDepth {
		g.st.MaxDepth = d
	}
	return id
}

// pickDirForAdd chooses where a new file goes: usually near focus, now and
// then in a brand-new subdirectory, so the tree keeps growing in a skewed way.
func (g *histGen) pickDirForAdd(focus int32) int32 {
	var d int
	if focus >= 0 && g.r.Chance(0.6) {
		d = int(focus)
	} else {
		d = g.r.Skew(len(g.dirs), 2.0)
	}
	// Directories split once they hold a few hundred files, the way real
	// trees grow, so no single tree object ends up with huge fan-out.
	if g.dirDepth[d] < 9 && (len(g.dirFiles[d]) >= maxDirFiles || g.r.Chance(1.0/30)) {
		return g.newDir(d)
	}
	return int32(d)
}

func (g *histGen) writeDirs(path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	bw := bufio.NewWriter(f)
	for i, d := range g.dirs {
		fmt.Fprintf(bw, "%s\t%d\n", d, len(g.dirFiles[i]))
	}
	if err := bw.Flush(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func writeMain(path string, revs []int32) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	bw := bufio.NewWriterSize(f, 1<<20)
	var b [4]byte
	for _, r := range revs {
		binary.LittleEndian.PutUint32(b[:], uint32(r))
		bw.Write(b[:])
	}
	if err := bw.Flush(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// ---- file state on the main line ----

func (g *histGen) newVersion() int32 { v := g.versions; g.versions++; return v }

func (g *histGen) allocFile(dir, path, ver int32) int32 {
	f := int32(len(g.filePath))
	g.filePath = append(g.filePath, path)
	g.fileVer = append(g.fileVer, ver)
	g.fileDir = append(g.fileDir, dir)
	g.livePos = append(g.livePos, -1)
	g.dirPos = append(g.dirPos, -1)
	g.lastPathCs = append(g.lastPathCs, g.next)
	g.lastModCs = append(g.lastModCs, g.next)
	g.stamp = append(g.stamp, 0)
	return f
}

func (g *histGen) makeLive(f int32) {
	g.livePos[f] = int32(len(g.live))
	g.live = append(g.live, f)
	d := g.fileDir[f]
	g.dirPos[f] = int32(len(g.dirFiles[d]))
	g.dirFiles[d] = append(g.dirFiles[d], f)
}

func (g *histGen) unlink(f int32) {
	p := g.livePos[f]
	last := g.live[len(g.live)-1]
	g.live[p] = last
	g.livePos[last] = p
	g.live = g.live[:len(g.live)-1]
	g.livePos[f] = -1
	d := g.fileDir[f]
	dp := g.dirPos[f]
	lastD := g.dirFiles[d][len(g.dirFiles[d])-1]
	g.dirFiles[d][dp] = lastD
	g.dirPos[lastD] = dp
	g.dirFiles[d] = g.dirFiles[d][:len(g.dirFiles[d])-1]
	g.dirPos[f] = -1
}

func (g *histGen) addFile(dir int32, cs int32) {
	path := g.newPath(dir)
	v := g.newVersion()
	f := g.allocFile(dir, path, v)
	g.makeLive(f)
	g.changes = append(g.changes, history.Change{Op: history.Add, File: f, Path: path, From: -1, Version: v, Base: -1})
	g.touch(f)
	g.st.Adds++
}

func (g *histGen) touch(f int32)        { g.stamp[f] = g.next + 1 }
func (g *histGen) touched(f int32) bool { return g.stamp[f] == g.next+1 }

func (g *histGen) hotFile() int32 { return g.live[g.r.Skew(len(g.live), 2.5)] }

func (g *histGen) emit(parent1, parent2, branchID int32) error {
	g.timeMs += int64(1_000 + g.r.Intn(59_000))
	cs := history.Changeset{
		Index: g.next, Parent1: parent1, Parent2: parent2, Branch: branchID,
		Author: int32(g.r.Skew(g.p.Authors, 1.8)), TimeMs: g.timeMs, Changes: g.changes,
	}
	if err := g.out.Write(&cs); err != nil {
		return err
	}
	g.st.Changes += int64(len(g.changes))
	g.next++
	return nil
}

func (g *histGen) emitMain() error {
	idx := g.next
	if err := g.emit(g.mainHead, -1, 0); err != nil {
		return err
	}
	g.mainHead = idx
	g.mainRevs = append(g.mainRevs, idx)
	return nil
}

// ---- main-line commits ----

func (g *histGen) changeCount() int {
	if g.r.Chance(0.005) {
		return 50 + g.r.Intn(450)
	}
	return 1 + g.r.Geometric(0.45)
}

func (g *histGen) mainCommit() error {
	g.changes = g.changes[:0]
	focus := g.fileDir[g.hotFile()]
	k := g.changeCount()
	// Grow the live set toward the target over the remaining changesets.
	left := float64(int32(g.p.Changesets)-g.next) * 2.2
	need := float64(g.p.Files - len(g.live))
	addP := 0.05
	if left > 0 {
		addP = need/left + 0.05
	}
	if addP < 0.05 {
		addP = 0.05
	}
	if addP > 0.6 {
		addP = 0.6
	}
	for i := 0; i < k; i++ {
		u := g.r.Float()
		switch {
		case u < addP:
			g.addFile(g.pickDirForAdd(focus), g.next)
		case u < addP+0.05 && len(g.live) > 100:
			g.deleteFile()
		case u < addP+0.10 && len(g.live) > 100:
			g.renameFile(focus)
		default:
			g.modifyFile(focus)
		}
	}
	if len(g.changes) == 0 {
		g.modifyFile(focus)
	}
	return g.emitMain()
}

func (g *histGen) pickUntouched(focus int32) (int32, bool) {
	for try := 0; try < 8; try++ {
		var f int32
		if focus >= 0 && len(g.dirFiles[focus]) > 0 && g.r.Chance(0.65) {
			f = g.dirFiles[focus][g.r.Intn(len(g.dirFiles[focus]))]
		} else {
			f = g.hotFile()
		}
		if !g.touched(f) {
			return f, true
		}
	}
	return 0, false
}

func (g *histGen) modifyFile(focus int32) {
	f, ok := g.pickUntouched(focus)
	if !ok {
		return
	}
	v := g.newVersion()
	g.changes = append(g.changes, history.Change{Op: history.Modify, File: f, Path: g.filePath[f], From: -1, Version: v, Base: g.fileVer[f]})
	g.fileVer[f] = v
	g.lastModCs[f] = g.next
	g.touch(f)
	g.st.Modifies++
}

func (g *histGen) deleteFile() {
	f := g.live[g.r.Intn(len(g.live))]
	if g.touched(f) {
		return
	}
	g.changes = append(g.changes, history.Change{Op: history.Delete, File: f, Path: g.filePath[f], From: -1, Version: -1, Base: -1})
	g.unlink(f)
	g.lastPathCs[f] = g.next
	g.touch(f)
	g.st.Deletes++
}

func (g *histGen) renameFile(focus int32) {
	f := g.live[g.r.Intn(len(g.live))]
	if g.touched(f) {
		return
	}
	dir := g.fileDir[f]
	if g.r.Chance(0.5) {
		dir = g.pickDirForAdd(focus)
	}
	from := g.filePath[f]
	g.unlink(f)
	g.fileDir[f] = dir
	path := g.newPath(dir)
	g.filePath[f] = path
	g.makeLive(f)
	c := history.Change{Op: history.Rename, File: f, Path: path, From: from, Version: g.fileVer[f], Base: g.fileVer[f]}
	if g.r.Chance(0.3) { // rename with an edit
		v := g.newVersion()
		c.Version, c.Base = v, g.fileVer[f]
		g.fileVer[f] = v
		g.lastModCs[f] = g.next
	}
	g.changes = append(g.changes, c)
	g.lastPathCs[f] = g.next
	g.touch(f)
	g.st.Renames++
}

// ---- side branches ----

// branchCommit edits files whose path and content have not changed on main
// since the fork, or files the branch already owns, and sometimes adds new
// files. That keeps every branch delta valid against the branch's own tree.
func (g *histGen) branchCommit(b *branch) error {
	g.changes = g.changes[:0]
	k := 1 + g.r.Intn(3)
	for i := 0; i < k; i++ {
		if g.r.Chance(0.3) {
			dir := g.pickDirForAdd(-1)
			path := g.newPath(dir)
			v := g.newVersion()
			f := g.allocFile(dir, path, v)
			b.touched[f] = &branchFile{ver: v, path: path, added: true}
			b.order = append(b.order, f)
			g.changes = append(g.changes, history.Change{Op: history.Add, File: f, Path: path, From: -1, Version: v, Base: -1})
			g.touch(f)
			continue
		}
		var f int32 = -1
		if len(b.order) > 0 && g.r.Chance(0.4) {
			f = b.order[g.r.Intn(len(b.order))]
		} else {
			for try := 0; try < 10; try++ {
				c := g.hotFile()
				if g.lastModCs[c] <= b.fork && g.lastPathCs[c] <= b.fork {
					f = c
					break
				}
			}
		}
		if f < 0 || g.touched(f) {
			continue
		}
		bf := b.touched[f]
		if bf == nil {
			bf = &branchFile{ver: g.fileVer[f], path: g.filePath[f]}
			b.touched[f] = bf
			b.order = append(b.order, f)
		}
		v := g.newVersion()
		g.changes = append(g.changes, history.Change{Op: history.Modify, File: f, Path: bf.path, From: -1, Version: v, Base: bf.ver})
		bf.ver = v
		g.touch(f)
	}
	if len(g.changes) == 0 {
		return nil
	}
	parent := b.tip
	if parent < 0 {
		parent = b.fork
	}
	idx := g.next
	if err := g.emit(parent, -1, b.id); err != nil {
		return err
	}
	b.tip = idx
	return nil
}

// mergeBranch writes a merge changeset on main. Its delta, relative to the
// main parent, carries the branch's final version of every file it touched.
// A file also edited on main since the fork gets a fresh resolution version.
func (g *histGen) mergeBranch(i int) error {
	b := g.open[i]
	g.open = append(g.open[:i], g.open[i+1:]...)
	if b.tip < 0 {
		return nil
	}
	g.changes = g.changes[:0]
	for _, f := range b.order {
		bf := b.touched[f]
		if bf.added {
			g.makeLive(f)
			g.lastPathCs[f], g.lastModCs[f] = g.next, g.next
			g.changes = append(g.changes, history.Change{Op: history.Add, File: f, Path: bf.path, From: -1, Version: bf.ver, Base: bf.ver})
			continue
		}
		if g.livePos[f] < 0 {
			continue // deleted on main; the branch edit is dropped
		}
		c := history.Change{Op: history.Modify, File: f, Path: g.filePath[f], From: -1, Version: bf.ver, Base: bf.ver}
		if g.lastModCs[f] > b.fork {
			c.Version = g.newVersion()
			c.Base = bf.ver
			g.st.Conflicts++
		}
		g.fileVer[f] = c.Version
		g.lastModCs[f] = g.next
		g.changes = append(g.changes, c)
	}
	idx := g.next
	if err := g.emit(g.mainHead, b.tip, 0); err != nil {
		return err
	}
	g.mainHead = idx
	g.mainRevs = append(g.mainRevs, idx)
	g.st.Merges++
	return nil
}
