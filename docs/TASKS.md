# Tasks

165 tasks in 12 milestones. 13 are done. Sizes: S 15, M 90, L 52, XL 8.

Sizes are relative: S is a small, contained change; M touches one package; L spans several packages or needs careful design; XL is a subsystem. There are no time estimates.

A task is done when its "Done when" column is true on the full profile where that applies. Code that is not written yet returns a not-implemented error naming its task, and `go test ./internal/taskids` fails if code mentions an ID that is not in this file.


## M0 Foundations (done)

What exists today. Everything else builds on these.

| ID | Size | Status | Task | Done when |
|---|---|---|---|---|
| TM-001 | S | done | Content addresses: SHA-256 over a kind tag and the canonical bytes | `internal/hashid` used by every object |
| TM-002 | M | done | Canonical blob, tree and changeset encodings with strict decoders | `go test ./internal/object` passes; re-encoding is byte-identical |
| TM-003 | M | done | Write-ahead log record framing with checksums and recovery scan | every torn tail recovers to a whole-record prefix (`internal/wal` tests) |
| TM-004 | S | done | In-memory ref store with compare-and-swap; ref name rules | racing swaps: exactly one winner |
| TM-005 | L | done | Seeded monorepo history generator (5M files, 2M changesets, skewed directories, renames, side branches, merges) | replay test: every delta valid against its first parent's tree |
| TM-006 | M | done | Content source: per-version file contents from the seed, cached chain replay | contents do not depend on cache state |
| TM-007 | M | done | CI checkout trace generator (1M jobs, 512 nodes, 4 regions) | `tm gen` writes ci.bin |
| TM-008 | M | done | Git corpus generator with an in-repo pack writer | `tm selftest`: git fsck and head tree match expected.txt |
| TM-009 | L | done | Slow reference: file-at-rev, path history, blame, merge base, tree diff | oracle tests; same seed gives identical answers |
| TM-010 | M | done | Serialized-replay checker for concurrency runs | accepts a correct toy server, catches lost commits and lost updates |
| TM-011 | M | done | Runners for queries, concurrency, crash, cache tiers and Git ingestion | each prints pass/total and writes out/*.json |
| TM-012 | M | done | Budgets file and bench harness with NOT ELIGIBLE below full scale | `tm bench` prints every budget |
| TM-013 | S | done | HTTP skeleton (health, loopback and origin checks) and web UI shell | `internal/server` tests |

## M1 Authoritative store

Log-structured storage on local disk. No packfiles, no full copy of the repository anywhere; every object is addressed by content.

| ID | Size | Status | Task | Done when |
|---|---|---|---|---|
| TM-201 | XL | pending | Store skeleton: Open, segment directory layout, recovery from the last valid record, Close | `store.Open` works; crash runner can reopen after a kill |
| TM-202 | L | pending | Segment rotation and sealed-segment immutability; segment manifest written atomically | segments roll at a size limit; manifest survives a crash between steps |
| TM-203 | L | pending | Object index: content address to (segment, offset), persisted as sorted runs plus an in-memory head | lookup p99 under 50 µs with 50M objects |
| TM-204 | L | pending | Index compaction: merge runs in the background without blocking writers | index size stays within 1.2x of live entries |
| TM-205 | M | pending | Blob write path: verify the client's blob ID, compress, append, index | a wrong blob ID is rejected; duplicate blobs are stored once |
| TM-206 | L | pending | Changeset write path: validate against the first parent's tree, assign a log position | invalid deltas (add over existing, delete missing) are rejected |
| TM-207 | L | pending | Group commit: batch fsyncs across concurrent commits with a bounded wait | B02 reaches 3,000 commits/s without losing durability |
| TM-208 | M | pending | Checkpoint records so recovery does not rescan sealed segments | recovery time independent of history length |
| TM-209 | M | pending | Store-level metrics: append latency, fsync latency, bytes per kind | exposed on the metrics endpoint (TM-1103) |
| TM-210 | XL | pending | Root tree derivation: build each changeset's tree from its parent tree plus the delta, sharing unchanged subtrees | every changeset's root tree matches the reference replay |
| TM-211 | L | pending | Tree cache: hot directory levels kept decoded; eviction by size | root derivation for a 1-file change touches only its path's directories |
| TM-212 | M | pending | Rename and delete handling in tree derivation, including directory pruning | empty directories never appear |
| TM-213 | L | pending | Large-changeset path: split huge imports across log records without breaking atomicity | a 50,000-file import commits atomically |
| TM-220 | XL | pending | Server-side commit: accept changes against a base, rebase onto the current ref head if no path conflicts | concurrency runner: disjoint scenarios pass |
| TM-221 | L | pending | Conflict detection by path against changes since the base, using per-path last-writer positions | hot-file scenarios: no lost updates |
| TM-222 | L | pending | Lock-free commit path: changeset creation never blocks on another commit; only the ref swap is ordered | no global lock in a mutex profile at 1,000 committers |
| TM-223 | M | pending | Retry and backoff guidance in conflict responses (which paths moved, new head) | clients converge in under 5 attempts on the mixed scenarios |
| TM-224 | L | pending | Server-side merge: two-parent changeset with a delta relative to the first parent | merge changesets from the generator ingest correctly |
| TM-225 | L | pending | Server-side rebase of a stack of changesets onto a new base | a 20-changeset stack rebases in one request |
| TM-226 | M | pending | Idempotent commit requests (client request ID) so a retried request never creates a duplicate | no duplicates when the client retries after a timeout |
| TM-227 | M | pending | Author and message validation; server clock injection for tests | crash runner's fixed clock gives identical changeset IDs across runs |
| TM-231 | L | pending | Commit latency under 1,000 committers: per-ref commit pipeline, minimal work under the ref swap | B01 met |
| TM-232 | L | pending | Sustained commit throughput tuning | B02 met |
| TM-233 | M | pending | Memory accounting and caps for indexes and caches | B11 met |
| TM-240 | L | pending | Release refs: create from a main changeset, commit to them, forward-merge to main | release scenarios in the concurrency runner |
| TM-241 | M | pending | Ref history log (who moved which ref when) stored in the WAL | ref log query returns every swap |
| TM-251 | M | pending | PostgreSQL ref store: one table, conditional update per swap | ref store contract tests pass against a throwaway database |
| TM-252 | M | pending | Ref store contract test suite shared by memory and PostgreSQL backends | same suite runs on both |
| TM-260 | L | pending | Object garbage report: unreachable blobs and trees (no deletion, report only) | report on the full profile in under 10 minutes |

## M2 Query API and derived data

Derived data is defined recursively from the parents' values and can be computed eagerly at commit time or lazily on first use.

| ID | Size | Status | Task | Done when |
|---|---|---|---|---|
| TM-301 | L | pending | Query service skeleton over the store | `query.New` returns a working service |
| TM-302 | M | pending | FileAt: path lookup through derived trees | file_at queries pass |
| TM-303 | XL | pending | Path history derived data: per-file lineage that follows renames, with skip pointers | history queries pass; B06 met |
| TM-304 | XL | pending | Blame derived data: per-version line origins computed from the parent version with the specified diff | blame queries pass; B05 met |
| TM-305 | L | pending | Diff implementation matching the reference's tie-breaking rule exactly | blame answers equal the reference on every query |
| TM-306 | L | pending | Commit-graph skip lists (generation numbers plus jump pointers) | merge-base queries pass; B07 met |
| TM-307 | L | pending | Merge base with multiple candidates: pick the best common ancestor with the highest log position | matches the reference on criss-cross merges |
| TM-308 | L | pending | Tree diff between two revisions, with rename pairing by file identity | diff queries pass |
| TM-309 | M | pending | Eager versus lazy policy per derived type; backfill job for lazy types | switching policy gives identical answers |
| TM-310 | L | pending | Derived-data storage: append-only, keyed by changeset, rebuildable from the log | deleting derived data and rebuilding gives identical bytes |
| TM-311 | M | pending | Directory listing at a revision | listing matches the reference tree |
| TM-312 | L | pending | Batch query endpoint (many file_at or blame calls in one request) | 1,000 file_at calls in one request under 100 ms |
| TM-313 | M | pending | File contents at a revision with byte ranges | range reads return exact slices |
| TM-314 | M | pending | Change listing for one changeset including rename sources | changeset endpoint matches the log |
| TM-315 | L | pending | Bisect helper API: given good and bad revisions and a path filter, return the midpoint | bisect over 10,000 changesets in 14 calls |
| TM-316 | M | pending | Revert helper: build the inverse delta of a changeset on the server | reverting then re-applying restores the tree |
| TM-321 | S | pending | /api/refs | returns refs and heads |
| TM-322 | M | pending | /api/log with cursor paging over first-parent history | paging is stable while commits arrive |
| TM-323 | S | pending | /api/changeset | returns one changeset with its changes |
| TM-324 | S | pending | /api/file | returns file bytes at a revision |
| TM-325 | S | pending | /api/history | returns path history |
| TM-326 | S | pending | /api/blame | returns blame lines with changeset summaries |
| TM-327 | M | pending | /api/diff with tree and per-file line diffs | web UI diff view renders it |
| TM-328 | S | pending | /api/merge-base | returns the merge base |
| TM-329 | S | pending | /api/tree | returns a directory listing |
| TM-341 | M | pending | Query latency instrumentation (per kind histograms) | p50/p99 per query kind in bench output |
| TM-342 | L | pending | Blame on the deepest file under budget | B05 met |
| TM-343 | M | pending | Path history p99 under budget | B06 met |
| TM-344 | M | pending | Merge base p99 under budget | B07 met |
| TM-345 | M | pending | File-at-revision p99 under budget | B08 met |

## M3 Ingesting the generated history

The runners feed the generated history through the normal commit path, so every bar exercises real code.

| ID | Size | Status | Task | Done when |
|---|---|---|---|---|
| TM-401 | L | pending | Ingest the generated history: map file, path and version numbers to real paths and blobs | queries runner gets past ingestion |
| TM-402 | M | pending | Content feeding with bounded memory (stream contents from the generator in log order) | full profile ingests under 8 GB resident |
| TM-403 | M | pending | Side branches: commit branch changesets on detached heads, then the merge | branch changesets have correct parents |
| TM-404 | M | pending | Ingestion map persisted so runners can reuse an ingested store | second run skips ingestion |
| TM-405 | L | pending | Full-history ingestion under budget | B09 met |
| TM-406 | M | pending | Parallel blob upload ahead of changeset commits | ingestion keeps 4 cores busy |
| TM-407 | S | pending | Ingestion progress and resume after interruption | killing ingestion and restarting finishes with the same IDs |

## M4 Object tiers and checkouts

Daemon on each node, regional cache, authoritative server. Same RPC at every tier; every request is for an immutable object, so any tier can answer and every tier verifies.

| ID | Size | Status | Task | Done when |
|---|---|---|---|---|
| TM-501 | L | pending | Object RPC wire format: get one, get many, streaming responses, resumable by object | protocol tests with truncated streams |
| TM-502 | M | pending | Request coalescing: concurrent requests for the same object share one upstream fetch | 100 concurrent gets cause 1 upstream fetch |
| TM-503 | L | pending | Node daemon: shared on-disk object cache for every job on the node, served over a local socket | daemon tier hit rate measured |
| TM-504 | M | pending | Daemon cache eviction by size with recency and frequency | hit rate does not collapse under a scan |
| TM-505 | L | pending | Daemon start from a periodically refreshed snapshot of hot objects | cold-start hit rate above 90% on the trace |
| TM-506 | M | pending | Snapshot builder: pick objects by recent CI demand | snapshot under 2 GB covers 95% of requests |
| TM-507 | M | pending | Verification of every received object against its ID at every tier | corrupted bytes are refetched, never served |
| TM-511 | L | pending | Regional cache tier | regional hit rate measured |
| TM-512 | M | pending | Regional cache warm-up from peers | new regional node reaches steady hit rate within 10,000 jobs |
| TM-513 | M | pending | Negative caching for missing objects with short expiry | missing-object storms do not reach the server |
| TM-521 | L | pending | Authoritative tier over the store | server tier serves objects from segments |
| TM-522 | M | pending | Tier stats (requests, hits, misses, bytes) exported | cache runner prints per-tier hit rates |
| TM-531 | XL | pending | Sparse checkout client: fetch root tree, then only the trees under requested directories, then blobs | cache runner gets past checkout |
| TM-532 | L | pending | Lazy working copy: materialise files on first read through a filesystem shim | reading 1% of files fetches about 1% of blobs |
| TM-533 | M | pending | Workspace refresh: move a working copy to a new revision by diffing trees | refresh writes only changed files |
| TM-534 | M | pending | Checkout verification mode (hash every written file) | cache runner verifies each job |
| TM-535 | L | pending | Cold sparse checkout under budget | B03 met |
| TM-536 | M | pending | Warm sparse checkout under budget | B04 met |
| TM-537 | M | pending | Daemon-tier hit rate at or above 99% on the trace | B12 met |
| TM-538 | M | pending | Regional-tier hit rate at or above 99% on the trace | B13 met |
| TM-541 | L | pending | Object RPC over HTTP between tiers with keep-alive and backpressure | tiers can run as separate processes |
| TM-542 | M | pending | Tier topology config: which daemon talks to which cache | topology file drives the cache runner |
| TM-543 | M | pending | Failure isolation: a slow server never stalls daemon hits | daemon hits stay fast while the server is paused |

## M5 Durability and crash safety

A crash at any durable write step must leave the log as a prefix of what a clean run writes, with every acknowledged commit present.

| ID | Size | Status | Task | Done when |
|---|---|---|---|---|
| TM-601 | M | pending | Fault hook calls at every durable write step with stable step names | counting run reports at least 5 steps per commit |
| TM-602 | L | pending | Recovery: truncate torn tails, rebuild index heads, verify the ref points at a durable changeset | crash runner reopens after every crash point |
| TM-603 | L | pending | Crash runner passes at every crash point | crash bar 100% |
| TM-604 | M | pending | Ref swap durability ordering: changeset durable before the ref moves | no ref ever points at a missing changeset after a crash |
| TM-605 | M | pending | Torn-write simulation at the file layer (partial writes, reordered fsync) | recovery still yields a prefix |
| TM-606 | M | pending | Startup consistency check (fast) and deep check (full scan) commands | deep check finds an injected bad record |
| TM-607 | L | pending | Online backup: copy sealed segments plus the open segment's valid prefix | restored backup answers queries identically |
| TM-608 | M | pending | Disk-full handling: refuse writes cleanly, recover when space returns | no corruption after ENOSPC |

## M6 Git ingestion

Importing Git repositories with a pack and object reader written in the repository, verified tree by tree against Git's own IDs.

| ID | Size | Status | Task | Done when |
|---|---|---|---|---|
| TM-701 | XL | pending | Pack scanning without an index: object headers, zlib streams, offset and reference deltas | every object in the generated packs decodes |
| TM-702 | L | pending | Delta resolution with a bounded base cache | deep delta chains decode in linear time |
| TM-703 | M | pending | Loose object reader | loose objects decode and verify |
| TM-704 | M | pending | Pack index reader (version 2) when present, for random access | random lookups match scan results |
| TM-705 | M | pending | Ref discovery: HEAD, refs/heads, packed-refs | all refs found in generated and real repositories |
| TM-706 | M | pending | Commit and tree parsers (modes, names, parents, author lines) | parsers round-trip generated objects |
| TM-711 | XL | pending | Git ingestion: walk commits oldest first, convert each tree change into a changeset | git_ingest runner gets past ingestion |
| TM-712 | L | pending | Mode mapping (regular, executable, symlink, submodule entries reported and skipped) | modes survive the round trip |
| TM-713 | L | pending | Export a stored tree as a Git tree ID | git_ingest bar: every commit's tree matches |
| TM-714 | M | pending | Merge commits from Git with the correct first parent | merge histories import with correct deltas |
| TM-715 | M | pending | Incremental Git ingestion (only new commits since the last run) | re-running imports nothing new |
| TM-716 | L | pending | Git ingestion throughput | B10 met |
| TM-717 | M | pending | Generated corpus with deltified packs (via the git tool when present) to exercise delta paths | selftest builds a deltified copy and ingestion matches |

## M7 Generators, references and bars

Keeping the test inputs honest and the answer keys trustworthy.

| ID | Size | Status | Task | Done when |
|---|---|---|---|---|
| TM-801 | M | pending | Generator: binary files and executable modes in the history | modes appear in file_at and diff queries |
| TM-802 | M | pending | Generator: directory renames (many files moving together) | diff queries include large rename sets |
| TM-803 | M | pending | Generator: criss-cross merges between long-lived release branches | merge-base queries with several candidates |
| TM-804 | L | pending | Reference speed-up for full-scale blame without changing answers | oracle on full under 10 minutes; answers byte-identical |
| TM-805 | M | pending | Second independent reference for merge base (plain ancestor sets) on a sample | both references agree on 10,000 pairs |
| TM-806 | M | pending | History generator under budget | B14 met |
| TM-807 | S | pending | CI trace generator under budget | B15 met |
| TM-808 | M | pending | Query mix: path-filtered history and history across renames of renamed directories | new kinds in queries.jsonl |
| TM-809 | M | pending | Concurrency scenarios with merges and release refs | scenario count 20 |
| TM-810 | M | pending | Crash workload with merges and large changesets | crash points include merge steps |
| TM-811 | S | pending | Result history: append each run's out/*.json to a local log for trend lines | tm report shows trends |

## M8 Bench and performance

| ID | Size | Status | Task | Done when |
|---|---|---|---|---|
| TM-901 | L | pending | Bench drivers for every budget that needs the server | no budget reports NOT IMPLEMENTED |
| TM-902 | M | pending | Load generator for commit latency at 1,000 committers | B01 measured |
| TM-903 | M | pending | Profiles captured with each bench run | CPU and heap profiles under out/ |
| TM-904 | M | pending | Resident-memory sampling during bench runs | B11 measured |
| TM-905 | L | pending | Linux-specific I/O path (direct reads for sealed segments, readahead hints) | B03 improves on the reference machine |
| TM-906 | M | pending | Bench regression check against the last committed results | bench fails on a 10% regression |

## M9 Web UI

A thin UI for people: history, blame and diffs. It talks only to the query API.

| ID | Size | Status | Task | Done when |
|---|---|---|---|---|
| TM-1001 | M | pending | Log view with paging and ref switcher | renders 1,000 changesets smoothly |
| TM-1002 | M | pending | Changeset view: changes, rename arrows, parents | matches /api/changeset |
| TM-1003 | L | pending | Blame view: line origins, hover for changeset summary, jump to parent blame | blame view on the deepest file renders in under 300 ms |
| TM-1004 | L | pending | Diff view: side by side and unified, word-level highlights | large diffs stay responsive |
| TM-1005 | M | pending | Tree browser at any revision | browsing does not fetch blobs until opened |
| TM-1006 | M | pending | Path history view with rename following | renames shown inline |
| TM-1007 | S | pending | Keyboard navigation and accessible table markup | keyboard-only walkthrough works |
| TM-1008 | M | pending | Browser tests driven headlessly (log, blame, diff) | tests pass in a headless browser |

## M10 Operations and hardening

| ID | Size | Status | Task | Done when |
|---|---|---|---|---|
| TM-1101 | M | pending | Configuration file and flags for store, tiers and server | one config drives all binaries |
| TM-1102 | M | pending | Structured logs with request IDs across tiers | a request can be traced through three tiers |
| TM-1103 | M | pending | Metrics endpoint (text format) for store, tiers and queries | metrics scraped by a test |
| TM-1104 | L | pending | Access control: read and write permissions per ref and per path prefix | denied writes never reach the log |
| TM-1105 | M | pending | Authentication tokens for automated clients with scopes | token scopes enforced on every route |
| TM-1106 | M | pending | Rate limits per client on commit and query routes | abusive client does not raise others' p99 |
| TM-1107 | M | pending | Input limits: path length, changeset size, request body size | oversized requests rejected with clear errors |
| TM-1108 | M | pending | Audit log of ref moves and permission changes | audit entries for every swap |
| TM-1109 | L | pending | Read replicas of the authoritative store fed from the log | replica answers lag the primary by under 1 s |
| TM-1110 | L | pending | Horizontal split of the object store by content-address range | two storage nodes serve one repository |

## M11 Command-line client

| ID | Size | Status | Task | Done when |
|---|---|---|---|---|
| TM-1201 | M | pending | tm commit: send local changes against a base, report rebase or conflict | commits from a working copy |
| TM-1202 | M | pending | tm checkout: sparse checkout through the local daemon | checks out a 10k-file slice |
| TM-1203 | M | pending | tm status and tm diff in a working copy using the filesystem watcher state | status in under 100 ms on 100k files |
| TM-1204 | L | pending | Filesystem watcher for working copies (polling fallback) | changes detected without full scans |
| TM-1205 | M | pending | tm log, tm blame, tm show as thin wrappers over the query API | outputs match the API |
| TM-1206 | M | pending | tm stack: create, reorder and submit a stack of local changesets | stack submits through server-side rebase |
| TM-1207 | S | pending | Shell completion and help text | help for every subcommand |
