// Package bench runs the time and size budgets in bench/budgets.json. A
// budget counts only when measured on the full profile; smaller runs print
// NOT ELIGIBLE next to the number.
package bench

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"trunkmere/internal/notimpl"
	"trunkmere/internal/store"
)

// Budget is one entry in budgets.json.
type Budget struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Measure string  `json:"measure"`
	Unit    string  `json:"unit"`
	Limit   float64 `json:"limit"`
	Max     bool    `json:"max"` // true: value must be <= limit; false: >= limit
	Task    string  `json:"task"`
}

// File is the budgets file.
type File struct {
	Machine string   `json:"machine"`
	Budgets []Budget `json:"budgets"`
}

// Load reads budgets.json.
func Load(path string) (File, error) {
	var f File
	b, err := os.ReadFile(path)
	if err != nil {
		return f, err
	}
	return f, json.Unmarshal(b, &f)
}

// Meta is what tm gen records about a profile directory.
type Meta struct {
	Profile string             `json:"profile"`
	Seed    uint64             `json:"seed"`
	Timings map[string]float64 `json:"timingsSec"`
	Stats   any                `json:"stats"`
}

// Line is one budget result.
type Line struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Value    float64 `json:"value"`
	Unit     string  `json:"unit"`
	Limit    float64 `json:"limit"`
	Status   string  `json:"status"` // MET, MISSED, NOT IMPLEMENTED
	Task     string  `json:"task,omitempty"`
	Eligible bool    `json:"eligible"`
}

type measureFn func(ctx context.Context, dataDir string, meta Meta) (float64, error)

// needsStore is every measurement that drives the server.
func needsStore(ctx context.Context, dataDir string, _ Meta) (float64, error) {
	dir, err := os.MkdirTemp("", "trunkmere-bench-")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(dir)
	repo, err := store.Open(ctx, store.Options{Dir: dir})
	if err != nil {
		return 0, err
	}
	defer repo.Close()
	return 0, notimpl.New("TM-901", "bench driver for this budget")
}

func fromMeta(key string) measureFn {
	return func(_ context.Context, _ string, m Meta) (float64, error) {
		v, ok := m.Timings[key]
		if !ok {
			return 0, fmt.Errorf("meta.json has no %q timing; run tm gen", key)
		}
		return v, nil
	}
}

var measures = map[string]measureFn{
	"gen_history": fromMeta("history"),
	"gen_ci":      fromMeta("ci"),
}

// Run measures every budget and prints a table.
func Run(ctx context.Context, budgetsPath, dataDir, outDir, profile string, full bool, w io.Writer) ([]Line, error) {
	f, err := Load(budgetsPath)
	if err != nil {
		return nil, err
	}
	var meta Meta
	if b, err := os.ReadFile(filepath.Join(dataDir, "meta.json")); err == nil {
		json.Unmarshal(b, &meta)
	}
	var lines []Line
	met := 0
	for _, b := range f.Budgets {
		fn := measures[b.Measure]
		if fn == nil {
			fn = needsStore
		}
		v, err := fn(ctx, dataDir, meta)
		l := Line{ID: b.ID, Name: b.Name, Value: v, Unit: b.Unit, Limit: b.Limit, Eligible: full}
		switch {
		case err != nil && notimpl.Is(err):
			l.Status, l.Task = "NOT IMPLEMENTED", b.Task
		case err != nil:
			l.Status, l.Task = "ERROR: "+err.Error(), b.Task
		case b.Max && v <= b.Limit, !b.Max && v >= b.Limit:
			l.Status = "MET"
		default:
			l.Status = "MISSED"
		}
		if l.Status == "MET" && full {
			met++
		}
		el := ""
		if !full {
			el = "  NOT ELIGIBLE (profile " + profile + ")"
		}
		op := ">="
		if b.Max {
			op = "<="
		}
		val := "-"
		if err == nil {
			val = fmt.Sprintf("%.3g %s", v, b.Unit)
		}
		task := ""
		if l.Task != "" && l.Status != "MET" {
			task = "  [" + l.Task + "]"
		}
		fmt.Fprintf(w, "%-4s %-52s %-14s %s %-8g %-16s%s%s\n", b.ID, b.Name, val, op, b.Limit, l.Status, task, el)
		lines = append(lines, l)
	}
	fmt.Fprintf(w, "budgets met at full scale: %d/%d\n", met, len(f.Budgets))
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return lines, err
	}
	out, _ := json.MarshalIndent(map[string]any{"profile": profile, "eligible": full, "when": time.Now().UTC().Truncate(time.Second), "lines": lines}, "", "  ")
	return lines, os.WriteFile(filepath.Join(outDir, "bench-"+profile+".json"), append(out, '\n'), 0o644)
}
