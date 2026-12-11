# Trunkmere

Version control for very large monorepos where most clients are build
jobs, test runners and scripts rather than people at a terminal.

Most version control assumes each client keeps a full copy of history and
does its own merging. That is the right trade for a laptop. It is the wrong
one for a repository with millions of files and a CI fleet that checks it
out tens of thousands of times an hour: every job pays to fetch and unpack
history it never reads, and the servers spend their time building and
shipping pack files.

Trunkmere turns that around. Clients are assumed to be online. The server
keeps a log of changesets, does commits, rebases and merges itself, and
answers history, blame, diff and merge-base questions through an API, so a
lot of CI never needs a checkout at all. When a job does need files, it
asks for the root tree, then only the directories it wants, then the
blobs, through a daemon on its node and a cache in its region.

## How it works

- **Changeset log.** Each changeset stores only what changed relative to
  its first parent, with content-addressed pointers to compressed blobs.
  Trees are derived from the parent's tree plus the changes. There are no
  pack files and no full copy of the repository anywhere.
- **Server-side commits.** A client sends changes against a base. If the
  ref has moved and none of the changed paths were touched since the base,
  the server rebases the change onto the head itself. Creating a changeset
  never takes a lock; only moving the ref is a compare-and-swap on one
  record. Only `main` and `release/*` refs exist.
- **Derived data.** Blame, path history and commit-graph skip lists are
  each defined from a changeset and its parents' values, so they can be
  built at commit time or on first use and come out the same either way.
- **Three tiers, one RPC.** Node daemon, regional cache, authoritative
  server. Every request names an immutable object, so any tier that has it
  can answer, and every tier checks the bytes against the ID.
- **Git ingestion.** A pack and object reader written in this repository
  imports Git histories, and each imported commit must export to the same
  Git tree ID.

The details are in [docs/SPEC.md](docs/SPEC.md).

## Stack

- **Go 1.21, standard library only**, built with `CGO_ENABLED=0`: store,
  tiers, query API, command-line tool, generators, reference and runners.
- **Own log-structured storage** on local disk. An optional PostgreSQL ref
  store is planned as a second backend (TM-251).
- **TypeScript** for the web UI (history, blame, diff), compiled with `tsc`,
  no framework.
- Target machine: offline Linux, 4 cores, 16 GB RAM, no GPU.

## Done vs pending

About 8% of the work is done: the formats, the test inputs, the answer
keys and the checks. The system itself is not written yet. Every missing
piece returns a not-implemented error that names its task.

| Area | Done | Pending |
|---|---|---|
| Objects | Content addresses; canonical blob, tree and changeset encodings with strict decoders | — |
| Log | Record framing, checksums, recovery scan, torn-write injection | Segments, object index, compaction, group commit, checkpoints (TM-201..TM-209) |
| Refs | In-memory compare-and-swap store, name rules | PostgreSQL backend, ref log, release refs (TM-240..TM-252) |
| Commits | Request and result types | Server-side commit, rebase, merge, conflict detection, idempotency (TM-220..TM-233) |
| Derived data | — | Root trees, path history, blame, skip lists, eager/lazy policy (TM-210, TM-301..TM-316) |
| Query API | HTTP skeleton, health route, loopback and origin checks | Every query route (TM-321..TM-329) |
| Tiers | Interfaces | Daemon, regional cache, server tier, sparse and lazy checkout (TM-501..TM-543) |
| Git | Object hashing, tree order, pack writer (for the corpus) | Pack and loose readers, delta resolution, ingestion, tree export (TM-701..TM-717) |
| Inputs | History, content, CI trace and Git corpus generators at full scale | More history shapes (TM-801..TM-811) |
| Checks | Reference answers, serialized-replay checker, five runners, bench harness, self-tests | Bench drivers for server budgets (TM-901..TM-906) |
| Web UI | Shell that calls the API and shows which task is missing | Log, blame, diff, tree and history views (TM-1001..TM-1008) |
| Client | — | commit, checkout, status, stack commands (TM-1201..TM-1207) |

[docs/TASKS.md](docs/TASKS.md) has all 165 tasks (13 done; 140 of the 152 open ones
are M, L or XL).

## The bars

Run with `./bin/tm check all -profile full`. Only full-profile runs count;
anything smaller prints NOT ELIGIBLE.

| Bar | What passes | Today (full) |
|---|---|---|
| queries | Server answer equals the slow reference on file-at-rev, path history, blame, merge base and diff | 0 / 2,000 |
| concurrency | Up to 1,000 concurrent committers with server-side rebases; final log equals a serialized replay, no lost or duplicated changes | 0 / 16 scenarios |
| crash | Crash at every durable write step; recovery leaves a prefix with every acknowledged commit | 0 / 2,000 crash points (planned minimum) |
| cache_tiers | 1M-job CI trace through 512 daemons and 4 regional caches; every checked-out file verified; at least 99% hit rate per tier | 0 / 1,000,000 jobs |
| git_ingest | Every commit of the generated Git repositories exports to the same tree ID | 0 / 37,500 commits |

Everything stops today at TM-201, the store itself.

The full profile is a 2,000,000-changeset history over 5,000,000 live files
(5.66M paths, 646k directories, 9.3M content versions, 24k merges), a
1,000,000-job CI trace and five Git repositories. The reference answers are
built by replaying all of it.

**Budgets** (`bench/budgets.json`, `./bin/tm bench -profile full`): 0 / 15
met. Thirteen need the server: commit latency p99 at 1,000 committers,
sustained commits per second, cold and warm sparse checkout of a 10k-file
slice, blame on the deepest file, history, merge base and file-at-rev
latency, full ingestion time, Git ingestion rate, server memory, and the
two tier hit rates. The other two time the generators and currently miss
(history 5.9 s against 2.5 s; CI trace 0.5 s against 0.15 s).

## Getting started

```sh
make build test
./bin/tm gen -profile smoke
./bin/tm check all -profile smoke
./bin/tm selftest -profile smoke
make serve            # http://127.0.0.1:7420, needs tsc for the web UI
```

[docs/TESTING.md](docs/TESTING.md) covers every runner and how the checks
are themselves checked.

## What won't work within the desktop limits

- **Several regions and many nodes are simulated in one process.** The
  cache runner models 512 daemons and 4 regional caches with in-process
  tiers. Real network latency, packet loss and cross-region bandwidth are
  out of scope; the RPC is defined so the tiers can run as separate
  processes (TM-541), but the bars use one machine.
- **The lazy working copy (TM-532) needs a filesystem shim.** Without
  kernel filesystem support on the reference machine it falls back to
  materialising files on first access through the client, not
  transparently.
- **Disk.** The full inputs take about 1.4 GB; an ingested full store will
  need several more. Generated data under `data/` should be deleted after
  measuring.
- **Real repositories.** The machine is offline, so the Git corpus is
  generated (undeltified packs, linear histories). Deltified packs are
  covered only if the git tool is present (TM-717).

## Layout

```
cmd/tm/              command-line entry point
internal/hashid      content addresses
internal/object      canonical encodings
internal/wal         log framing and recovery
internal/refs        ref store
internal/store       authoritative store (stub)
internal/query       query API (stub)
internal/tier        daemon, cache, server tiers, checkout (stub)
internal/ingest      generated-history and Git ingestion (stub)
internal/gitpack     Git hashing, pack writer; reader (stub)
internal/gen         seeded generators
internal/history     generated history file format
internal/reference   slow reference answers and the serialized-replay checker
internal/runner      pass/total runners and self-tests
internal/bench       budgets harness
internal/server      HTTP API
internal/taskids     check that every task ID used exists
web/                 web UI
bench/budgets.json   budgets
docs/                SPEC, TESTING, TASKS, THIRD_PARTY
```

## About this project

Trunkmere is an independent side project, built on personal time with
personal equipment. It was not made for, paid for by, or on behalf of any
employer, client or team, and it uses no employer's code, data or
confidential information. Every dataset in the repository is generated by
the code here. Third-party names and package licences are listed in
[docs/THIRD_PARTY.md](docs/THIRD_PARTY.md).

## License

MIT. See [LICENSE](LICENSE).
