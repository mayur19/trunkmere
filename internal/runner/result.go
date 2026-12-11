// Package runner holds the pass/total checks. Each runner prints one line
// per bar and writes a JSON record under out/. A run counts toward the bars
// only on the full profile; anything smaller is printed NOT ELIGIBLE.
package runner

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"trunkmere/internal/notimpl"
)

// Result is one scored line.
type Result struct {
	Bar      string    `json:"bar"`
	Profile  string    `json:"profile"`
	Eligible bool      `json:"eligible"`
	Pass     int64     `json:"pass"`
	Total    int64     `json:"total"`
	Status   string    `json:"status"` // PASS, FAIL or NOT IMPLEMENTED
	Blocker  string    `json:"blocker,omitempty"`
	Detail   any       `json:"detail,omitempty"`
	Elapsed  float64   `json:"elapsedSec"`
	When     time.Time `json:"when"`
}

// Finish fills in status from the counts or the blocking error.
func (r *Result) Finish(start time.Time, err error) {
	r.Elapsed = time.Since(start).Seconds()
	r.When = time.Now().UTC().Truncate(time.Second)
	switch {
	case err != nil && notimpl.Is(err):
		r.Status, r.Blocker = "NOT IMPLEMENTED", notimpl.TaskOf(err)
	case err != nil:
		r.Status, r.Blocker = "FAIL", err.Error()
	case r.Total > 0 && r.Pass == r.Total:
		r.Status = "PASS"
	default:
		r.Status = "FAIL"
	}
}

// Print writes the human-readable line.
func (r Result) Print(w io.Writer) {
	el := ""
	if strings.HasPrefix(r.Bar, "selftest") {
		el = "  (self-test, not a bar)"
	} else if !r.Eligible {
		el = "  NOT ELIGIBLE (profile " + r.Profile + ")"
	}
	extra := ""
	if r.Blocker != "" {
		extra = "  [" + r.Blocker + "]"
	}
	fmt.Fprintf(w, "%-28s %10d / %-10d %-16s%s%s\n", r.Bar, r.Pass, r.Total, r.Status, extra, el)
}

// Save writes the JSON record to out/<bar>-<profile>.json.
func (r Result) Save(outDir string) error {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(outDir, r.Bar+"-"+r.Profile+".json"), append(b, '\n'), 0o644)
}

// Env is shared runner configuration.
type Env struct {
	Profile string
	Full    bool
	DataDir string // data/<profile>
	OutDir  string
	Seed    uint64
	Out     io.Writer
}

func (e Env) result(bar string) Result {
	return Result{Bar: bar, Profile: e.Profile, Eligible: e.Full}
}

func (e Env) emit(r Result) error {
	r.Print(e.Out)
	return r.Save(e.OutDir)
}
