// Package reference is the slow, obviously-correct answer key. It replays a
// generated history from the first changeset, keeps the whole main-line tree
// in plain arrays, and answers the same queries the server must answer. It
// is meant to be easy to trust, not fast.
package reference

import (
	"bufio"
	"encoding/json"
	"os"
)

// Query kinds.
const (
	KindFileAt    = "file_at"
	KindHistory   = "history"
	KindBlame     = "blame"
	KindMergeBase = "merge_base"
	KindDiff      = "diff"
)

// HistoryLimit caps history answers.
const HistoryLimit = 50

// Query is one question for the server. Revisions are changeset indexes in
// the generated history; the ingestion map turns them into changeset IDs.
type Query struct {
	ID   int    `json:"id"`
	Kind string `json:"kind"`
	Rev  int32  `json:"rev"`
	Rev2 int32  `json:"rev2,omitempty"`
	Path string `json:"path,omitempty"`
}

// DiffEntry is one line of a diff answer.
type DiffEntry struct {
	Path   string `json:"path"`
	Status string `json:"status"` // A, M, D or R
	From   string `json:"from,omitempty"`
}

// Answer is the expected result. Exactly one group of fields is set,
// depending on the query kind.
type Answer struct {
	ID         int         `json:"id"`
	Blob       string      `json:"blob,omitempty"`       // file_at: content ID (hex)
	Absent     bool        `json:"absent,omitempty"`     // file_at: no file at that path
	Changesets []int32     `json:"changesets,omitempty"` // history: newest first
	Lines      []int32     `json:"lines,omitempty"`      // blame: origin changeset per line
	Base       *int32      `json:"base,omitempty"`       // merge_base
	Changes    []DiffEntry `json:"changes,omitempty"`    // diff, sorted by path
}

// Canonical returns the JSON used to compare answers.
func (a Answer) Canonical() string {
	b, _ := json.Marshal(a)
	return string(b)
}

// WriteJSONL writes values one per line.
func WriteJSONL[T any](path string, vs []T) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	bw := bufio.NewWriter(f)
	enc := json.NewEncoder(bw)
	for _, v := range vs {
		if err := enc.Encode(v); err != nil {
			f.Close()
			return err
		}
	}
	if err := bw.Flush(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// ReadJSONL reads values written by WriteJSONL.
func ReadJSONL[T any](path string) ([]T, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []T
	dec := json.NewDecoder(bufio.NewReader(f))
	for dec.More() {
		var v T
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}
