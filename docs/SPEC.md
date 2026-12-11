# Trunkmere specification

This is the contract the code has to meet. Where it says "the reference",
it means `internal/reference`: when this document and the reference
disagree, the reference wins and this document gets fixed.

## 1. Model

Trunkmere stores one repository as a log of **changesets**. A changeset
records:

- its parents (none for the root, one normally, two for a merge);
- author, server time in milliseconds, and message;
- the list of file changes **relative to its first parent**, one per path,
  sorted by path. Each change is `A` (add), `M` (modify), `D` (delete) or
  `R` (rename from another path, optionally with new content), with the
  file mode and the content address of the new blob.

A changeset does not name a root tree. Trees are **derived data**: the root
tree of a changeset is its first parent's tree with the changes applied.
Two changesets with the same parents and the same changes have the same ID.

Clients are assumed to be online. Most of them are automated jobs. The
server does the expensive work (commits, rebases, merges, history and
blame); clients keep a bounded cache and lay out files.

### 1.1 Content addresses

Every object is named by SHA-256 over a one-byte kind tag, a zero byte, and
the object's canonical encoding (`internal/hashid`):

| Kind | Tag | Hashed bytes |
|---|---|---|
| blob | `b` | raw file contents (not the compressed form) |
| tree | `t` | canonical tree encoding |
| changeset | `c` | canonical changeset encoding |

### 1.2 Canonical encodings

All integers are unsigned or zig-zag varints. Strings are a varint length
followed by bytes.

- **Tree**: entry count, then for each entry in strictly increasing byte
  order of name: name, mode byte (`f` file, `x` executable, `l` symlink,
  `d` directory), 32-byte ID. Names are non-empty, at most 255 bytes, and
  contain no `/` or NUL.
- **Changeset**: parent count and parents, author, time, message, change
  count, then each change: path, op byte, and for anything but `D`: mode and
  blob ID, and for `R`: the source path.
- **Stored blob**: one codec byte (0 raw, 1 deflate) and the payload. The
  codec never affects the blob's ID.

Decoders reject trailing bytes, unsorted or duplicate entries, invalid
names and inconsistent change fields (`internal/object`).

## 2. Write-ahead log

The authoritative store is log-structured. Segments start with the header
`TMWAL1\n`. A record is:

```
u32 length (little endian) | u32 CRC-32C over type and payload | u8 type | payload
```

Types: 1 changeset, 2 blob, 3 tree, 4 ref update, 5 checkpoint. Recovery
reads records until the first short, oversized or checksum-failing record
and truncates there. There are no pack files and there is never a full
copy of the repository in one place; objects are found through an index
from content address to segment offset (TM-203).

## 3. Commits

`Commit(ref, base, changes)`:

1. Blobs the server does not have arrive with the request and are checked
   against their IDs.
2. If `ref` still points at `base`, the changeset is created on `base`.
3. If `ref` has moved, the server **rebases**: if no path in `changes` was
   written by any changeset between `base` and the current head, the
   changeset is created on the current head. Otherwise it returns
   `ErrConflict` naming the paths, and the client retries with a new base.
4. The ref moves with a compare-and-swap on one record. Creating a
   changeset never waits for another changeset; only the swap is ordered.

Only `main` and `release/<name>` refs exist. There are no per-user
branches on the server; work in progress lives in clients or as unattached
changesets.

**Concurrency guarantee.** After any number of concurrent commits, reading
`main`'s first-parent chain back to the starting point gives a log in which
every acknowledged commit appears exactly once, nothing unacknowledged
appears, no commit overwrote a path written after its base, and the served
tree equals a serialized replay of that log (`reference.CheckSerial`).

## 4. Derived data

Each derived type is a function of a changeset's own changes and its
parents' values, so it can be computed when the changeset is written
(eager) or on first use (lazy), with identical results.

- **Root tree** (TM-210).
- **Path history**: for a file identity, the first-parent changesets that
  changed it, following renames (TM-303).
- **Blame**: for each line of a file version, the changeset that introduced
  that line (TM-304).
- **Commit-graph skip lists**: generation numbers and jump pointers for
  ancestry and merge-base queries (TM-306).

### 4.1 Blame

Blame follows a file's content versions, not the commit graph: each
version is diffed against the version it was edited from, kept lines keep
their origin, and inserted lines get the changeset that introduced the
version. A pure rename, or a merge that carries a branch's version over
unchanged, does not change blame.

The diff is a longest common subsequence found by greedy search over edit
distance (`reference.Match`). Prefix and suffix lines that match are kept
first. When two edit scripts are equally short, at each step a deletion
from the old version is preferred over an insertion from the new version
unless the insertion reaches further along the old version. Generated
lines repeat now and then, so this rule changes answers and the server's
diff must follow it exactly.

### 4.2 Merge base

`MergeBase(a, b)` is the best common ancestor of `a` and `b` (a common
ancestor that is not an ancestor of another common ancestor). If there are
several, the one with the highest log position wins. If there is none, the
answer is "none".

## 5. Query API

| Query | Answer |
|---|---|
| `file_at(rev, path)` | blob ID, or absent |
| `history(rev, path, limit=50)` | first-parent changesets that changed the file now at `path`, following renames, newest first, all at or before `rev` |
| `blame(rev, path)` | one changeset per line |
| `merge_base(a, b)` | changeset or none |
| `diff(a, b)` | changed paths sorted by path, each `A`, `M`, `D` or `R` with the source path for renames; renames are paired by file identity |

HTTP routes are listed in `internal/server`; all are `GET`, loopback only,
and refuse cross-origin pages.

## 6. Object tiers

Three tiers serve objects with one RPC, `Get(id)` / `GetMany(ids)`:

1. a **daemon** on every build node, shared by every job on that node;
2. a **regional cache**;
3. the **authoritative server**.

Every request names an immutable object, so any tier holding it can answer
and every tier verifies bytes against the ID before caching or serving.
Tiers hold no state that cannot be refetched. A checkout fetches the root
tree, then only the trees under the requested directories, then blobs.
Transfers resume per object.

## 7. Generated inputs

All inputs come from `tm gen` with a seed (`internal/gen`). Nothing is
downloaded.

| Profile | Live files | Changesets | CI jobs | Queries | Git commits |
|---|---|---|---|---|---|
| smoke | 2,000 | 1,000 | 2,000 | 100 | 170 |
| small | 50,000 | 20,000 | 20,000 | 400 | 2,500 |
| medium | 500,000 | 200,000 | 100,000 | 1,000 | 16,000 |
| **full** | **5,000,000** | **2,000,000** | **1,000,000** | **2,000** | **37,500** |

### 7.1 History file (`history.bin`)

Header `TMHIST1\n`, then one record per changeset in log order: parent
deltas, branch number (0 = main), author, time delta, and changes. Each
change carries a stable **file** number (survives renames), a **path**
number (into `paths.bin`), the source path for renames, a content
**version**, and the **base** version it was edited from. A change whose
base equals its version adds no new version (pure rename, or a merge
carrying a branch's version).

Shape of the history:

- The initial import adds 60% of the files in chunks of 50,000.
- Main-line changesets touch 1 to about 10 files (0.5% touch 50 to 500),
  mostly in one focus directory. Hot files are picked with a heavy skew.
- Directories split once they hold 256 files or 48 subdirectories.
- About 1.5% of steps open a side branch; branch changesets edit files that
  have not changed on main since the fork, or files the branch added. A
  merge carries the branch's versions; files also edited on main get a
  fresh resolution version.

### 7.2 File contents

Contents are not stored. A fresh version's lines are a function of the
seed and the version number; an edited version applies one to three line
edits to its base. Lines carry no version markers.

### 7.3 CI trace (`ci.bin`)

One record per job: a main revision (skewed toward the head at that point
in the trace), a node (0-511), a region (node mod 4), and one to six
directories picked with a skew toward large directories.

### 7.4 Git corpus

Linear histories written as a real Git repository each: `HEAD`, `config`,
`refs/heads/main` and one undeltified pack, no index file. `expected.txt`
lists every commit's ID and tree ID.

## 8. Bars

| Bar | Pass means |
|---|---|
| queries | answer equals the reference's, field for field |
| concurrency | scenario's final log passes the serialized-replay check |
| crash | after a crash at that write step, recovery yields a prefix of the clean log with every acknowledged commit |
| cache_tiers | every file the job checked out matches the served tree; plus daemon and regional hit rates of at least 99% |
| git_ingest | the commit's stored tree exports to the same Git tree ID |

Budgets are in `bench/budgets.json`. Every bar and budget counts only on the
full profile on the reference machine (offline Linux, 4 cores, 16 GB).
