package gen

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// CIFile is the checkout trace inside a profile directory.
const CIFile = "ci.bin"

// Job is one CI checkout: a revision on main, the machine it runs on, and
// the directories it needs. Jobs are spread over Nodes daemons in Regions
// regional caches.
type Job struct {
	Rev    int32 // changeset index on main
	Node   uint16
	Region uint8
	Dirs   []int32 // indexes into dirs.txt
}

// Trace topology.
const (
	Nodes   = 512
	Regions = 4
)

const ciMagic = "TMCI1\n"

// GenerateCI writes the checkout trace for an existing history in dir.
// Revisions lean heavily toward recent main changesets; directory sets lean
// toward large, popular directories, the way build jobs do.
func GenerateCI(dir string, seed uint64, jobs int) error {
	main, err := ReadMain(filepath.Join(dir, MainFile))
	if err != nil {
		return err
	}
	sizes, err := readDirSizes(filepath.Join(dir, DirsFile))
	if err != nil {
		return err
	}
	// Popular directories first.
	order := make([]int32, len(sizes))
	for i := range order {
		order[i] = int32(i)
	}
	sort.SliceStable(order, func(a, b int) bool { return sizes[order[a]] > sizes[order[b]] })
	f, err := os.Create(filepath.Join(dir, CIFile))
	if err != nil {
		return err
	}
	bw := bufio.NewWriterSize(f, 4<<20)
	bw.WriteString(ciMagic)
	r := Derive(seed, 4)
	var b []byte
	for j := 0; j < jobs; j++ {
		// Position in time grows with j; the job builds something near the
		// main head at that moment.
		head := int(float64(len(main)) * (0.5 + 0.5*float64(j)/float64(jobs)))
		if head < 1 {
			head = 1
		}
		back := r.Skew(head, 6)
		rev := main[head-1-back]
		node := uint16(r.Intn(Nodes))
		nd := 1 + r.Skew(6, 1.5)
		b = binary.AppendUvarint(b[:0], uint64(rev))
		b = binary.AppendUvarint(b, uint64(node))
		b = append(b, byte(int(node)%Regions))
		b = binary.AppendUvarint(b, uint64(nd))
		for k := 0; k < nd; k++ {
			b = binary.AppendUvarint(b, uint64(order[r.Skew(len(order), 3)]))
		}
		bw.Write(b)
	}
	if err := bw.Flush(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// ReadCI streams the trace, calling fn for each job.
func ReadCI(path string, fn func(Job) error) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	br := bufio.NewReaderSize(f, 4<<20)
	hdr := make([]byte, len(ciMagic))
	if _, err := io.ReadFull(br, hdr); err != nil || string(hdr) != ciMagic {
		return fmt.Errorf("gen: %s is not a CI trace", path)
	}
	var job Job
	for {
		rev, err := binary.ReadUvarint(br)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		node, _ := binary.ReadUvarint(br)
		region, _ := br.ReadByte()
		nd, err := binary.ReadUvarint(br)
		if err != nil || nd > 64 {
			return fmt.Errorf("gen: corrupt CI trace")
		}
		job.Rev, job.Node, job.Region = int32(rev), uint16(node), region
		job.Dirs = job.Dirs[:0]
		for k := uint64(0); k < nd; k++ {
			d, err := binary.ReadUvarint(br)
			if err != nil {
				return err
			}
			job.Dirs = append(job.Dirs, int32(d))
		}
		if err := fn(job); err != nil {
			return err
		}
	}
}

// ReadMain loads main.bin.
func ReadMain(path string) ([]int32, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	out := make([]int32, len(b)/4)
	for i := range out {
		out[i] = int32(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return out, nil
}

// ReadDirs loads dirs.txt as directory names.
func ReadDirs(path string) ([]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		name, _, _ := strings.Cut(l, "\t")
		out = append(out, name)
	}
	return out, nil
}

func readDirSizes(path string) ([]int, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []int
	for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		_, n, _ := strings.Cut(l, "\t")
		v, err := strconv.Atoi(n)
		if err != nil {
			return nil, fmt.Errorf("gen: bad line in %s: %q", path, l)
		}
		out = append(out, v)
	}
	return out, nil
}
