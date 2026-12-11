package reference

import (
	"fmt"
	"sort"
)

// SerialCommit is one commit the server acknowledged during a concurrency
// run, as the client saw it.
type SerialCommit struct {
	ID    string            // changeset ID the server returned
	Base  string            // changeset the client built on ("" = the seed state)
	Files map[string]string // path -> blob ID written
}

// LogEntry is one changeset on the final ref, oldest first, as read back
// from the server after the run.
type LogEntry struct {
	ID    string
	Files map[string]string // path -> blob ID written by this changeset
}

// CheckSerial checks a concurrency run against a serialized replay:
//
//  1. every acknowledged commit is on the final ref exactly once, and
//     nothing else is (after the seed entries);
//  2. replaying the final log in order, no commit overwrote a file that
//     another commit wrote after the first commit's base (no lost update);
//  3. the final tree equals the replayed tree.
//
// seedLen is how many leading log entries existed before the run. It
// returns a list of violations; empty means the run is correct.
func CheckSerial(acked []SerialCommit, log []LogEntry, seedLen int, finalTree map[string]string) []string {
	var bad []string
	pos := make(map[string]int, len(log))
	for i, e := range log {
		if _, dup := pos[e.ID]; dup {
			bad = append(bad, fmt.Sprintf("changeset %s appears twice in the log", e.ID))
		}
		pos[e.ID] = i
	}
	ackSet := make(map[string]*SerialCommit, len(acked))
	for i := range acked {
		a := &acked[i]
		if _, dup := ackSet[a.ID]; dup {
			bad = append(bad, fmt.Sprintf("changeset %s acknowledged twice", a.ID))
		}
		ackSet[a.ID] = a
		if _, ok := pos[a.ID]; !ok {
			bad = append(bad, fmt.Sprintf("acknowledged changeset %s is missing from the log (lost commit)", a.ID))
		}
	}
	for i := seedLen; i < len(log); i++ {
		if ackSet[log[i].ID] == nil {
			bad = append(bad, fmt.Sprintf("log entry %d (%s) was never acknowledged", i, log[i].ID))
		}
	}
	lastWriter := map[string]int{} // path -> log position of last write
	tree := map[string]string{}
	for i, e := range log {
		a := ackSet[e.ID]
		if a != nil && i >= seedLen {
			basePos := seedLen - 1
			if a.Base != "" {
				p, ok := pos[a.Base]
				if !ok {
					bad = append(bad, fmt.Sprintf("changeset %s has unknown base %s", a.ID, a.Base))
				}
				basePos = p
			}
			for path, blob := range a.Files {
				if w, ok := lastWriter[path]; ok && w > basePos {
					bad = append(bad, fmt.Sprintf("changeset %s overwrote %s, written at log position %d after its base at %d (lost update)", a.ID, path, w, basePos))
				}
				if e.Files[path] != blob {
					bad = append(bad, fmt.Sprintf("changeset %s wrote %s=%s but the log says %s", a.ID, path, blob, e.Files[path]))
				}
			}
		}
		for path, blob := range e.Files {
			lastWriter[path] = i
			if blob == "" {
				delete(tree, path)
			} else {
				tree[path] = blob
			}
		}
	}
	var diffs []string
	for p, b := range tree {
		if finalTree[p] != b {
			diffs = append(diffs, p)
		}
	}
	for p := range finalTree {
		if _, ok := tree[p]; !ok {
			diffs = append(diffs, p)
		}
	}
	sort.Strings(diffs)
	for _, p := range diffs {
		bad = append(bad, fmt.Sprintf("final tree differs from serialized replay at %s", p))
	}
	return bad
}
