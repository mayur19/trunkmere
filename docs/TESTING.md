# Testing

## Quick loop

```sh
make test                 # unit tests (CGO_ENABLED=0 is set by the Makefile)
make gen PROFILE=smoke    # generate the smallest inputs into data/smoke
make check PROFILE=smoke  # every runner, printed as NOT ELIGIBLE
make selftest PROFILE=smoke
make bench PROFILE=smoke
```

## Full scale

```sh
./bin/tm gen -profile full        # about 1 minute, 1.4 GB in data/full
./bin/tm check all -profile full
./bin/tm bench -profile full
./bin/tm selftest -profile full   # needs the git tool for the corpus check
```

Results go to `out/<bar>-<profile>.json` and `out/bench-<profile>.json`.

Generation times on the development laptop (not the reference machine):
history 5.9 s, CI trace 0.5 s, Git corpus 47 s, reference answers 10 s.

## What each runner does

**queries.** Opens a fresh store, ingests the generated history through the
normal commit path (TM-401), and asks the query service each question in
`queries.jsonl`. Answers are converted back to generated changeset numbers
and compared with `expected.jsonl` as canonical JSON. 2,000 queries at full
scale: 600 file_at (10% for deleted paths), 400 history, 300 blame, 400
merge base, 300 diff.

**concurrency.** 16 scenarios, up to 1,000 goroutine committers, each
retrying on conflict with a fresh base. Mixes of private files, shared hot
files (from 1 to 5,000) and large commits. After the run the runner reads
`main`'s first-parent chain and the served tree and calls
`reference.CheckSerial`.

**crash.** A fixed 400-commit workload with an injected clock, so a clean
run and a crashed run produce identical changeset IDs. The store reports
every durable write step through `Options.FaultHook`; the counting run
records them, then the runner crashes at each step in turn, reopens the
store and checks the recovered log. Until the store exists, the total is
the planned minimum of 2,000 crash points.

**cache_tiers.** 512 daemons, 4 regional caches and the server. Every job in
the 1M-job trace checks out its directories through its node's daemon, and
the runner hashes every written file against the served tree.

**git_ingest.** Imports each generated Git repository and compares, commit
by commit, the exported Git tree ID with `expected.txt`.

## Checking the checkers

- `internal/reference` tests: the diff keeps a longest common subsequence
  on every pair of strings up to length 4 over a three-letter alphabet; the
  merge base is right on a hand-drawn graph; the oracle answers every query
  and is deterministic.
- `reference.CheckSerial` accepts a correct lock-based toy server and
  catches a dropped commit, a lost update and a wrong final tree.
- `internal/gen` tests replay a history and check every delta against its
  first parent's tree.
- `tm selftest` runs the git tool's own `index-pack` and `fsck` on every
  generated repository and checks the head tree against `expected.txt`, and
  cuts a log segment of real changesets at every byte to check recovery.

## Databases

The optional PostgreSQL ref store (TM-251) must be tested against a
database created for the test and dropped afterwards. Never point tests at
an existing database.
