// Command tm is the single entry point: generate inputs, run the checks
// and budgets, and serve the API and web UI.
//
//	tm gen      -profile smoke|small|medium|full [-only history,ci,git,oracle]
//	tm check    queries|concurrency|crash|cache|ingest|all -profile P
//	tm selftest -profile P
//	tm bench    -profile P
//	tm serve    [-addr 127.0.0.1:7420] [-web web]
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"trunkmere/internal/bench"
	"trunkmere/internal/gen"
	"trunkmere/internal/reference"
	"trunkmere/internal/runner"
	"trunkmere/internal/server"
)

func usage() {
	fmt.Fprintln(os.Stderr, `usage:
  tm gen      -profile smoke|small|medium|full [-only history,ci,git,oracle] [-data data] [-seed 1]
  tm check    queries|concurrency|crash|cache|ingest|all -profile P [-data data] [-out out]
  tm selftest -profile P
  tm bench    -profile P [-budgets bench/budgets.json]
  tm serve    [-addr 127.0.0.1:7420] [-web web]`)
	os.Exit(2)
}

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	ctx := context.Background()
	var err error
	switch os.Args[1] {
	case "gen":
		err = cmdGen(os.Args[2:])
	case "check":
		err = cmdCheck(ctx, os.Args[2:])
	case "selftest":
		err = cmdSelf(ctx, os.Args[2:])
	case "bench":
		err = cmdBench(ctx, os.Args[2:])
	case "serve":
		err = cmdServe(os.Args[2:])
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "tm:", err)
		os.Exit(1)
	}
}

type common struct {
	profile string
	data    string
	out     string
	seed    uint64
}

func flags(name string, args []string, extra func(*flag.FlagSet)) (common, *flag.FlagSet, error) {
	var c common
	fs := flag.NewFlagSet(name, flag.ExitOnError)
	fs.StringVar(&c.profile, "profile", "smoke", "smoke, small, medium or full")
	fs.StringVar(&c.data, "data", "data", "root directory for generated inputs")
	fs.StringVar(&c.out, "out", "out", "directory for result records")
	fs.Uint64Var(&c.seed, "seed", 1, "generator seed")
	if extra != nil {
		extra(fs)
	}
	err := fs.Parse(args)
	return c, fs, err
}

func (c common) env() (runner.Env, error) {
	p, err := gen.ProfileByName(c.profile)
	if err != nil {
		return runner.Env{}, err
	}
	return runner.Env{Profile: p.Name, Full: p.Full, DataDir: filepath.Join(c.data, p.Name), OutDir: c.out, Seed: c.seed, Out: os.Stdout}, nil
}

func cmdGen(args []string) error {
	var only string
	c, _, err := flags("gen", args, func(fs *flag.FlagSet) {
		fs.StringVar(&only, "only", "history,ci,git,oracle", "comma-separated steps")
	})
	if err != nil {
		return err
	}
	p, err := gen.ProfileByName(c.profile)
	if err != nil {
		return err
	}
	dir := filepath.Join(c.data, p.Name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	meta := bench.Meta{Profile: p.Name, Seed: c.seed, Timings: map[string]float64{}}
	if b, err := os.ReadFile(filepath.Join(dir, "meta.json")); err == nil {
		json.Unmarshal(b, &meta)
	}
	stats := map[string]any{}
	if m, ok := meta.Stats.(map[string]any); ok {
		stats = m
	}
	steps := map[string]bool{}
	for _, s := range strings.Split(only, ",") {
		steps[strings.TrimSpace(s)] = true
	}
	timed := func(name string, fn func() (any, error)) error {
		if !steps[name] {
			return nil
		}
		t := time.Now()
		fmt.Printf("gen %-8s profile=%s ...", name, p.Name)
		st, err := fn()
		if err != nil {
			fmt.Println()
			return fmt.Errorf("%s: %w", name, err)
		}
		meta.Timings[name] = time.Since(t).Seconds()
		stats[name] = st
		fmt.Printf(" %.1fs\n", meta.Timings[name])
		return nil
	}
	if err := timed("history", func() (any, error) {
		return gen.GenerateHistory(dir, gen.HistoryParams{Seed: c.seed, Files: p.Files, Changesets: p.Changesets, Authors: p.Authors})
	}); err != nil {
		return err
	}
	if err := timed("ci", func() (any, error) { return p.CIJobs, gen.GenerateCI(dir, c.seed, p.CIJobs) }); err != nil {
		return err
	}
	if err := timed("git", func() (any, error) {
		var out []gen.GitRepoStats
		os.RemoveAll(filepath.Join(dir, "git"))
		for i, sz := range p.GitRepos {
			st, err := gen.GenerateGitRepo(filepath.Join(dir, "git", fmt.Sprintf("repo%02d", i)), c.seed+uint64(i)*7919, sz)
			if err != nil {
				return nil, err
			}
			out = append(out, st)
		}
		return out, nil
	}); err != nil {
		return err
	}
	if err := timed("oracle", func() (any, error) { return reference.Build(dir, c.seed, p.Queries) }); err != nil {
		return err
	}
	meta.Stats = stats
	b, _ := json.MarshalIndent(meta, "", "  ")
	return os.WriteFile(filepath.Join(dir, "meta.json"), append(b, '\n'), 0o644)
}

func cmdCheck(ctx context.Context, args []string) error {
	if len(args) < 1 {
		usage()
	}
	which := args[0]
	c, _, err := flags("check", args[1:], nil)
	if err != nil {
		return err
	}
	e, err := c.env()
	if err != nil {
		return err
	}
	all := []struct {
		name string
		fn   func(context.Context, runner.Env) error
	}{
		{"queries", runner.Queries},
		{"concurrency", runner.Concurrency},
		{"crash", runner.Crash},
		{"cache", runner.Cache},
		{"ingest", runner.GitIngest},
	}
	ran := false
	for _, r := range all {
		if which == "all" || which == r.name {
			ran = true
			if err := r.fn(ctx, e); err != nil {
				return err
			}
		}
	}
	if !ran {
		usage()
	}
	return nil
}

func cmdSelf(ctx context.Context, args []string) error {
	c, _, err := flags("selftest", args, nil)
	if err != nil {
		return err
	}
	e, err := c.env()
	if err != nil {
		return err
	}
	return runner.SelfTest(ctx, e)
}

func cmdBench(ctx context.Context, args []string) error {
	var budgets string
	c, _, err := flags("bench", args, func(fs *flag.FlagSet) {
		fs.StringVar(&budgets, "budgets", "bench/budgets.json", "budgets file")
	})
	if err != nil {
		return err
	}
	e, err := c.env()
	if err != nil {
		return err
	}
	_, err = bench.Run(ctx, budgets, e.DataDir, e.OutDir, e.Profile, e.Full, os.Stdout)
	return err
}

func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", "127.0.0.1:7420", "listen address (loopback only)")
	web := fs.String("web", "web", "directory with index.html and dist/")
	fs.Parse(args)
	srv := &http.Server{Addr: *addr, Handler: server.Handler(*web), ReadHeaderTimeout: 5 * time.Second}
	fmt.Printf("serving on http://%s\n", *addr)
	return srv.ListenAndServe()
}
