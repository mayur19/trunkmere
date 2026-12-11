package gen

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"trunkmere/internal/history"
)

// VersionTable records, for every content version, which file it belongs
// to, which version it was edited from, and the changeset that introduced
// it. A change whose Base equals its Version reuses an existing version (a
// pure rename, or a merge carrying a branch's version) and adds no row.
type VersionTable struct {
	File []int32
	Base []int32 // -1 for a fresh file
	Cs   []int32
}

// LoadVersions builds the version table from a history file.
func LoadVersions(historyPath string) (*VersionTable, error) {
	r, err := history.Open(historyPath)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	vt := &VersionTable{}
	var cs history.Changeset
	for {
		err := r.Next(&cs)
		if err == io.EOF {
			return vt, nil
		}
		if err != nil {
			return nil, err
		}
		for _, c := range cs.Changes {
			if c.Version < 0 || c.Base == c.Version {
				continue
			}
			if int(c.Version) != len(vt.File) {
				return nil, fmt.Errorf("gen: version %d introduced out of order (have %d)", c.Version, len(vt.File))
			}
			vt.File = append(vt.File, c.File)
			vt.Base = append(vt.Base, c.Base)
			vt.Cs = append(vt.Cs, cs.Index)
		}
	}
}

// Content produces file contents for versions. Contents are not stored
// anywhere: a fresh version is a function of (seed, version) and an edited
// version is a few line edits applied to its base. Recently produced
// versions are cached, so replaying a history in order is cheap.
type Content struct {
	seed  uint64
	vt    *VersionTable
	cache map[int32][]string
	ring  []int32
	pos   int
}

// NewContent returns a content source with room for capacity cached versions.
func NewContent(seed uint64, vt *VersionTable, capacity int) *Content {
	if capacity < 16 {
		capacity = 16
	}
	return &Content{seed: seed, vt: vt, cache: make(map[int32][]string, capacity), ring: make([]int32, 0, capacity)}
}

// ErrNoVersion is returned for a version outside the table.
var ErrNoVersion = errors.New("gen: unknown content version")

// Lines returns the lines of version v. Callers must not modify the slice.
func (c *Content) Lines(v int32) ([]string, error) {
	if v < 0 || int(v) >= len(c.vt.File) {
		return nil, ErrNoVersion
	}
	if l, ok := c.cache[v]; ok {
		return l, nil
	}
	// Walk back to a cached or fresh ancestor, then roll forward.
	var chain []int32
	cur := v
	var lines []string
	for {
		if l, ok := c.cache[cur]; ok {
			lines = l
			break
		}
		chain = append(chain, cur)
		if c.vt.Base[cur] < 0 {
			break
		}
		cur = c.vt.Base[cur]
	}
	for i := len(chain) - 1; i >= 0; i-- {
		ver := chain[i]
		if c.vt.Base[ver] < 0 {
			lines = c.fresh(ver)
		} else {
			lines = c.edit(lines, ver)
		}
		c.put(ver, lines)
	}
	return lines, nil
}

// Bytes returns version v as file bytes (lines joined with newlines).
func (c *Content) Bytes(v int32) ([]byte, error) {
	l, err := c.Lines(v)
	if err != nil {
		return nil, err
	}
	return []byte(strings.Join(l, "\n") + "\n"), nil
}

func (c *Content) put(v int32, lines []string) {
	if len(c.ring) < cap(c.ring) {
		c.ring = append(c.ring, v)
	} else {
		delete(c.cache, c.ring[c.pos])
		c.ring[c.pos] = v
		c.pos = (c.pos + 1) % len(c.ring)
	}
	c.cache[v] = lines
}

// line makes one line of plausible-looking text. Lines carry no version
// marker, so blame has to be worked out from the edit history, not read off
// the text, and short lines repeat now and then, which keeps diff ties real.
func line(r *RNG, v int32, k int) string {
	var sb strings.Builder
	sb.WriteString(strings.Repeat("\t", r.Skew(4, 2)))
	n := 1 + r.Skew(7, 1.3)
	for i := 0; i < n; i++ {
		if i > 0 {
			sb.WriteByte(' ')
		}
		sb.WriteString(word(r))
	}
	switch r.Intn(5) {
	case 0:
		sb.WriteString("(" + strconv.Itoa(r.Intn(100)) + ")")
	case 1:
		sb.WriteString(" {")
	case 2:
		sb.WriteByte(';')
	}
	return sb.String()
}

func (c *Content) fresh(v int32) []string {
	r := Derive(c.seed, 2, uint64(v))
	n := 4 + r.Skew(160, 1.7)
	out := make([]string, n)
	for k := range out {
		out[k] = line(r, v, k)
	}
	return out
}

func (c *Content) edit(base []string, v int32) []string {
	r := Derive(c.seed, 3, uint64(v))
	out := append(make([]string, 0, len(base)+3), base...)
	k := 0
	edits := 1 + r.Intn(3)
	for e := 0; e < edits; e++ {
		switch op := r.Intn(4); {
		case op <= 1 && len(out) > 0: // replace
			out[r.Intn(len(out))] = line(r, v, k)
			k++
		case op == 2: // insert
			at := r.Intn(len(out) + 1)
			out = append(out, "")
			copy(out[at+1:], out[at:])
			out[at] = line(r, v, k)
			k++
		case len(out) > 1: // delete
			at := r.Intn(len(out))
			out = append(out[:at], out[at+1:]...)
		}
	}
	if k == 0 || equal(out, base) { // every version changes something
		out = append(out, line(r, v, k))
	}
	return out
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
