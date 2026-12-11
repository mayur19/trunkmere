package reference

import (
	"fmt"
	"math/rand"
	"sync"
	"testing"
)

// toyServer is a deliberately simple, correct, lock-based server used only
// to show the checker accepts correct runs and catches broken ones.
type toyServer struct {
	mu     sync.Mutex
	log    []LogEntry
	writer map[string]int
}

func (s *toyServer) head() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.log[len(s.log)-1].ID
}

func (s *toyServer) commit(base string, files map[string]string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	bp := -1
	for i, e := range s.log {
		if e.ID == base {
			bp = i
		}
	}
	for p := range files {
		if w, ok := s.writer[p]; ok && w > bp {
			return "", false
		}
	}
	id := fmt.Sprintf("c%d", len(s.log))
	s.log = append(s.log, LogEntry{ID: id, Files: files})
	for p := range files {
		s.writer[p] = len(s.log) - 1
	}
	return id, true
}

func run(t *testing.T) (*toyServer, []SerialCommit) {
	s := &toyServer{writer: map[string]int{}, log: []LogEntry{{ID: "seed", Files: map[string]string{"a": "0", "b": "0"}}}}
	s.writer["a"], s.writer["b"] = 0, 0
	var mu sync.Mutex
	var acked []SerialCommit
	var wg sync.WaitGroup
	for c := 0; c < 40; c++ {
		wg.Add(1)
		go func(c int) {
			defer wg.Done()
			r := rand.New(rand.NewSource(int64(c)))
			for k := 0; k < 25; k++ {
				files := map[string]string{fmt.Sprintf("hot%d", r.Intn(5)): fmt.Sprintf("%d-%d", c, k)}
				if r.Intn(3) == 0 {
					files[fmt.Sprintf("own%d/%d", c, k)] = "x"
				}
				for {
					base := s.head()
					if id, ok := s.commit(base, files); ok {
						mu.Lock()
						acked = append(acked, SerialCommit{ID: id, Base: base, Files: files})
						mu.Unlock()
						break
					}
				}
			}
		}(c)
	}
	wg.Wait()
	return s, acked
}

func finalTree(log []LogEntry) map[string]string {
	t := map[string]string{}
	for _, e := range log {
		for p, b := range e.Files {
			t[p] = b
		}
	}
	return t
}

func TestCheckSerialAcceptsCorrectRun(t *testing.T) {
	s, acked := run(t)
	if bad := CheckSerial(acked, s.log, 1, finalTree(s.log)); len(bad) != 0 {
		t.Fatalf("correct run rejected: %v", bad[:1])
	}
}

func TestCheckSerialCatchesLostCommit(t *testing.T) {
	s, acked := run(t)
	log := append(append([]LogEntry(nil), s.log[:10]...), s.log[11:]...)
	if bad := CheckSerial(acked, log, 1, finalTree(log)); len(bad) == 0 {
		t.Fatal("dropped commit not detected")
	}
}

func TestCheckSerialCatchesLostUpdate(t *testing.T) {
	s, acked := run(t)
	// Find a commit whose hot file was already written by an earlier
	// commit, and pretend it was built on the seed state.
	written := map[string]bool{}
	pos := map[string]int{}
	for i, e := range s.log {
		pos[e.ID] = i
	}
	byPos := make([]*SerialCommit, len(s.log))
	for i := range acked {
		byPos[pos[acked[i].ID]] = &acked[i]
	}
	for _, a := range byPos[1:] {
		for p := range a.Files {
			if written[p] {
				a.Base = "seed"
				if bad := CheckSerial(acked, s.log, 1, finalTree(s.log)); len(bad) == 0 {
					t.Fatal("lost update not detected")
				}
				return
			}
		}
		for p := range a.Files {
			written[p] = true
		}
	}
	t.Fatal("no suitable commit in the run")
}

func TestCheckSerialCatchesTreeMismatch(t *testing.T) {
	s, acked := run(t)
	tree := finalTree(s.log)
	tree["hot0"] = "wrong"
	if bad := CheckSerial(acked, s.log, 1, tree); len(bad) == 0 {
		t.Fatal("tree mismatch not detected")
	}
}
