# Quiver — Vault

## Overview

Vault is the engine module that owns the **per-namespace home directory** on disk and the **cached raw manifest store**. It is the canonical source of truth for two things:

1. The location of the namespace workdir — every arrow and collection has a unique directory derived from its namespace, used by the wizard and runtime as `WorkDir`.
2. A TTL-bounded cache of raw manifest bytes (arrow YAML or `ARROW.md`) and JSON-serialised collection aggregates, fetched by Manifold.

Vault performs filesystem I/O only. It does not parse manifests, does not know about Asynx, does not call the network. Parsing happens in Manifold; Vault stores the bytes verbatim. Domain assembly (`*domain.Arrow`) is computed by callers from the raw bytes Vault returns.

Cross-references: [manifold.md](manifold.md) · [deptree.md](deptree.md) · [manifests/v0/versioning.md](manifests/v0/versioning.md)

---

## 1. Module location

Package: `internal/engine/vault`

| File | Responsibility |
|------|----------------|
| `vault.go` | `Vault` interface + `quiverFilename` constant |
| `store.go` | `store` struct, constructors `New` / `NewWithClock`, all interface dispatch, per-namespace locking, workdir handling |
| `internal/pathsafe/` | Identity-safe percent-encoding of identity-derived filenames and directories, and the names earlier layouts gave them (§4.1) |
| `folders.go` | Which folder a row has: the record first, then the usual name, then a free one (§7.1) |
| `keep_folders.go` | Recording, at every start, the folders an earlier layout put inside one another (§7.3) |
| `remove_folder.go` | Removing the folder of a row: ordering it, asking whether another row could own it, and finishing it later (§7.4) |
| `place.go` | One folder: where it is and what it takes, and whether a name is on disk with exactly its spelling |
| `rehome.go` | Giving the folder of one row to another version of it (§7.2) |
| `internal/folderrecord/` | `folders.json`, with the folders of rows and the ones that have to go: read and checked, changed under a lock, replaced in one step, and its copy; the locks of the folders between processes (§9) |
| `internal/claim/` | Whether two paths are one place for the disk, and removing a folder without the places others may own (§7.4) |
| `internal/nested/` | Recorded folders inside another: which there are, and whether there is anything else |
| `manifest.go` | Arrow manifest read/write/delete, collection JSON envelope read/write/delete, list versions, atomic write helper, namespace path acquisition |
| `vault_entry.go` | `ManifestFile`, `CollectionVaultEntry`, `VaultMetadata` |
| `internal/index/` | The searchable index of every manifest that was cached: its tables, writing, searching and removing rows (§10) |
| `index_model.go` | The index types callers use |
| `sweep.go` | TTL sweep over arrow meta files and cached collections |
| `cached_collection.go` | Which `collection.json` files are cached collections (§6.3) |
| `errors.go` | `ErrNotCached`, `ErrStale`, `ErrInvalidNamespace`, `ErrClosed`, `ErrWorkDirCollision`, `ErrWorkDirTaken`, `ErrFoldersNotKept`, `ErrFoldersUnreadable`, `ErrConfirmedAbsent` |

The engine container (`internal/engine/container.go`) constructs Vault via `vault.New(vaultPath, namespacesPath, 0)` and calls `Container.Start(ctx)` which spawns the sweep goroutine.

---

## 2. Interface

| Method | Purpose |
|--------|---------|
| `GetArrow(ctx, ns) (ManifestFile, error)` | Read cached raw manifest. Returns `ErrNotCached` if absent. Returns `ErrStale` *with* the file content when TTL expired. Returns `ErrConfirmedAbsent` for a fresh not-found marker, with only the marker's `Commit` set. |
| `PutArrowNotFound(ctx, ns, commit) error` | Record that `ns` definitively has no manifest (at `commit`, when known), for one TTL. Only for a fetch that reached the repository and found none: recording a network failure would turn it into a false "not found" for a whole TTL. |
| `PutArrow(ctx, ns, file) error` | Write raw manifest verbatim, and the meta sidecar. Makes no workdir. |
| `DeleteArrow(ctx, ns) error` | Idempotent delete of the manifest + meta files. Staging a manifest (`arrow.StageTarget`: an update's target; `arrow.RefreshToTarget`, which fetches it first: the one-shot retry after a fetch checksum mismatch; the installed manifest a failed update puts back) deletes before it writes, so the next read never serves the replaced copy: `PutArrow` alone only replaces a file of the same name, and an `ARROW.md` would stay beside a new `arrow.yaml`. A manifest whose file isn't known only deletes. |
| `ListVersions(ctx, ns) ([]string, error)` | List all `@ref` suffixes (catalog selectors) cached under the same bare namespace. |
| `GetCollection(ctx, ns) (*CollectionVaultEntry, string, error)` | Read cached `Collection` aggregate JSON. Same `ErrStale` / `ErrNotCached` semantics. Returns the on-disk path. |
| `PutCollection(ctx, ns, collection) (string, error)` | Write a collection envelope as `collection.json` inside the namespace workdir. Returns the path written. |
| `DeleteCollection(ctx, ns) error` | Idempotent delete of `collection.json`. |
| `ListCachedCollections(ctx) ([]Namespace, error)` | List every cached collection (§6.3). A list of folders that can't be read is an error, not a shorter list. |
| `WorkDir(ctx, ns) (string, error)` | Return the namespace workdir path, creating it on first call. Single source of truth — callers must not compute paths themselves. |
| `WorkDirPath(ns) (string, error)` | The path `WorkDir` will answer, without making the folder: a download is prepared before its run begins. It goes through the same claim, so a name that has to be recorded (§7.1, §7.3) is recorded here, and the run that follows gets this very folder. |
| `Usage(ctx, ns) (diskusage.Usage, error)` | The bytes and files in `ns`'s own workdir right now, with the time the count began. Never creates the workdir: one that doesn't exist takes no space. A link counts as itself, a workdir that is itself a link is measured where it points, and what disappears or can't be read while counting is skipped. A workdir that can't be read itself, or that is a link to nothing, is an error and never 0. The walk is `fns.Footprint`, and it ends with `ctx`. The recorded folder of another row inside it isn't counted (§7.3). |
| `OrderRemoval(ctx, ns) error` | Write down that the folder of `ns` has to go, before the catalog forgets the row (§7.4). Nothing is deleted. |
| `DeleteWorkDir(ctx, ns, catalog) error` | Remove the workdir tree of a row that left the catalog. `catalog` answers the rows that are in it now, and is asked only when there is something to remove. The removal is written down first and then carried out; what another row could own stays (§7.4). The cache (manifest + meta) is preserved. Prunes empty parent directories up to (but not including) `namespacesPath`, clearing macOS Finder metadata as needed. When the folder can't be deleted (a file open on Windows) or `catalog` fails, the error is returned and the next start tries again. A row that owns no folder deletes nothing. |
| `KeepFolders(ctx, used, unknown) error` | Record the folders of the rows in `used` that an earlier layout put inside one another. The rows in `unknown`, of which nobody could say whether they were used, get no such folder until the next start (§7.3). |
| `FinishRemovals(ctx, catalog) error` | Carry out the removals that are still to be done, given the rows in the catalog, and drop those of a row that is in it. One that fails holds no other up (§7.4). |
| `Rehome(ctx, from, to, catalog) error` | Give the folder of `from` to `to`, another version of the same arrow (§7.2). The folder itself isn't touched. `catalog` is asked only when `to` had an empty folder, to tell whether that one may be removed. |
| `FindStars(ctx, ns) (*int, error)` | The stars the newest indexed find of `ns`'s repository carries, whatever ref or path `ns` names. Nil when no search learned them: the index keeps 0 for "never learned", so 0 is never an answer. |
| `SearchArrows(ctx, query) ([]IndexRow, error)` | Search the index built from every manifest that was cached. A row outlives the manifest it was built from, so a hit doesn't mean `GetArrow` succeeds. |
| `ForgetArrow(ctx, ns) error` | Drop every indexed ref of the namespace. The cached manifests stay. |
| `Start(ctx)` | Launch the sweep goroutine. Sweeps every `vault.sweep_interval` (default 5 min); exits when `ctx` is cancelled. |
| `Close() error` | Release the index database that `New` opened. Idempotent; every method that uses the index answers `ErrClosed` afterwards. |

All method signatures take `context.Context` for cancellation propagation, even for operations that perform purely synchronous filesystem work — this is consistent with the engine's envelope-typed interfaces introduced alongside the manifold port.

---

## 3. Path resolution

Vault never resolves absolute paths itself. The engine container injects two roots into the constructor:

| Argument | Default source | Meaning |
|----------|---------------|---------|
| `vaultPath` | `metadata.GetVaultPath()` → `{{home}}/vault` | Flat directory holding arrow manifest cache files. |
| `namespacesPath` | `metadata.GetNamespacesPath()` → `{{home}}/namespaces` | Per-namespace tree holding workdirs and collection envelopes. |

`{{home}}` is platform-specific:

| OS | Home root |
|----|-----------|
| macOS / Linux | `~/.quiver` |
| Windows | `{{PROFILE}}\Documents\.quiver` |

Path templates are defined in `internal/core/metadata/metadata.yaml`; resolution happens in `core/metadata` (template substitution + `filepath.FromSlash`). Directory creation for the named roots is the responsibility of `core/paths`. Vault `MkdirAll`s its own subdirectories on-demand at `Put`/`WorkDir` time.

The engine accepts `engine.WithHomeDir(dir)` for tests and isolated environments — it routes through `metadata.GetVaultPathAt(dir)` / `metadata.GetNamespacesPathAt(dir)` so the entire layout is rooted under an arbitrary directory.

---

## 4. Disk layout

```
~/.quiver/
  vault/                                                     ← flat manifest cache
    github.com%2Fvalve%2Fsteamcmd@stable.yaml                 ← raw manifest bytes
    github.com%2Fvalve%2Fsteamcmd@stable.meta.json            ← VaultMetadata sidecar
    github.com%2Fvalve%2Fsteamcmd@v1.2.3.yaml
    github.com%2Fvalve%2Fsteamcmd@v1.2.3.meta.json
    github.com%2Fvalve%2Fsteamcmd@v1.%2A.yaml                 ← selector v1.* — `*` escaped
    github.com%2Fdiscord%2Fdiscord.md                        ← `ARROW.md` source — extension preserved
    github.com%2Fdiscord%2Fdiscord.meta.json
  namespaces/                                                ← per-namespace tree
    folders.json                                             ← rows whose folder has another name (§7.1)
    folders.json.bak                                         ← its copy
    folders.json.lock                                        ← held while it changes
    folders.json.locks/                                      ← held while a folder is given away or deleted (§9)
    github.com/
      valve/
        steamcmd@stable/                                     ← workdir for steamcmd@stable
          steamcmd.sh                                        ← wizard-owned
          linux32/
        steamcmd@v1.2.3/                                     ← parallel workdir
        steamcmd@v1.%2A/                                     ← workdir for steamcmd@v1.*
        steamcmd@release%2F1.0/                              ← workdir for steamcmd@release/1.0 — a sibling, never nested
      char2cs/
        gaming.collection/
          collection.json                                    ← collection envelope
          cs2/                                               ← arrow workdir under collection
            cs2_ds
  downloads/                                                 ← not Vault's: one folder per download job
    github.com%2Fvalve%2Fsteamcmd@stable/
      3b7e…                                                  ← a whole file, named by its address and checksum
      9f02….part                                             ← a partial one
      target.json                                            ← an update's: the manifest of its target
      installed.json                                         ← an update's: the manifest of what is installed
```

`downloads/` is beside Vault's two trees and belongs to `lifecycle/internal/holding`. Vault only gives it the folder's name: `vault.FolderName(ns)`, the same encoding as a cache file. `paths.Downloads()` is its root. The two manifests are written before the steps that may need them. `target.json` is deleted when the job is over, also a failed one whose files stay; `installed.json` only when the update is recorded, the installed manifest is back on the row, or the arrow is uninstalled or gone, else the next start tries again ([manifests/v0/versioning.md §8](manifests/v0/versioning.md)). A folder is deleted when its job is done or cancelled, when a failed one is cleared from the list, and when the arrow is uninstalled or removed. At a start, folders no job owns are deleted too: only names `vault.FolderName` can have made, and never through a link.

Two distinct keying strategies coexist:

| Concern | Key | Encoding | Location |
|---------|-----|----------|----------|
| Arrow manifest cache | full `Namespace` (bare + `@selector`) | `url.PathEscape` of the bare namespace, a literal `@`, then the selector as one identity segment (see below) — one flat filename | `vaultPath/` |
| Arrow workdir, unless `folders.json` names another | full `Namespace` (bare + `@selector`) | `filepath.FromSlash` of the bare namespace; the last directory is `repo@<selector as one identity segment>` (see below) | `namespacesPath/<ns-path>/` |
| Collection envelope | full `Namespace` (collections are unversioned in practice) | `filepath.FromSlash` | `namespacesPath/<ns-path>/collection.json` |

The flat layout for the manifest cache exists because two manifest filenames (`arrow.yaml` vs `ARROW.md`) cannot collide inside the same directory — encoding the namespace into the filename and keeping the original extension solves both ambiguity and case-insensitive filesystems.

Different selectors (`@v1.2.3`, `@stable`) of the same bare namespace share a parent directory inside `namespacesPath/` and produce distinct sibling subdirectories whose name embeds the selector. The key is the catalog identity, which never changes for the life of a row: an update advances the row in place, replaces the cached manifest under the same key, and leaves the workdir where it is.

### 4.1 Identity-safe path components

A selector can carry characters no filesystem path can (`v1.*`), and two identities must
never share a path or nest one inside the other, so `pathsafe` encodes a selector into
**one** path segment before it reaches the disk. It percent-encodes
(upper-case hex):

- the Windows-reserved characters `<>:"|?*\`, and `%` itself (so decoding back is unambiguous);
- `/`, so `@release/1.0` is the sibling `repo@release%2F1.0`, never a directory inside
  `@release`'s workdir that removing `@release` would delete;
- upper-case ASCII letters and every non-ASCII byte, so `@Nightly` (`repo@%4Eightly`) and
  `@nightly` stay two paths on a case-insensitive or normalizing filesystem (macOS, Windows);
- `~` (which git forbids in a ref) and control characters;
- a trailing `.` or space, which Windows silently strips — and which is what keeps `.` and
  `..` from ever reaching the filesystem.

A plain lower-case tag or branch name without `/` (`v1.2.0`, `nightly-latest`, `stable`)
keeps its spelling, so its workdir and cache name are the same as before. A name longer
than 96 bytes (a legal git ref can be far longer than the 255-byte component limit) is cut
without splitting an escape and suffixed with `~` and 32 hex characters of the SHA-256 of
the full identity, so two long identities never share it. 96 bytes keeps a workdir under a
typical Windows home (`C:\Users\<name>\.quiver\namespaces\<host>\<user>\<segment>`) far
enough under `MAX_PATH` (260) for the arrow's own files. A capped name cannot be decoded,
so the manifest meta records its `namespace` and a capped collection directory is named by
the `collection.json` inside it.

Existing data keeps working without a move. A workdir created under an earlier layout —
the selector split on `/` into nested directories, each component escaping only what
Windows refuses, or the selector not escaped at all (`repo@v1.*`, before paths were
escaped) — is used when the new path does not exist and the old one does with exactly that
spelling. One that is inside the folder of another selector is used only when it is recorded
(§7.3). Every existence check reads directory entries, so a case-folded sibling identity
is never mistaken for it. When the new path exists only through case folding — on macOS or
Windows, `repo@v1.0` landing in the directory an earlier layout gave `repo@V1.0` — it is
another identity's workdir, and `WorkDir` refuses it (`ErrWorkDirCollision`) rather than
let one uninstall delete the other's files. The app layer answers it as a conflict (409):
installing, running or uninstalling that identity is refused until the identity
that owns the directory is removed; adding it works, since that needs no folder. `DeleteWorkDir` of the refused identity succeeds and
touches nothing (it owns no directory), so it can always be removed from the catalog. A
workdir the vault cannot give is fatal to every lifecycle method, and the wizard never
starts a `run` step without a workdir, so no step ever runs in the daemon's own working
directory. A `preinstalled:` probe, which runs before any workdir exists for its namespace,
gets a scratch directory of its own that is removed once it answered. A manifest cache entry written under the earlier filename is read
the same way and deleted with the current one.

`pathsafe.NamespaceOf` reverses either directory form when listing namespaces; a component that does
not decode predates the encoding and is kept verbatim. `namespacePath` additionally refuses
any namespace whose bare segments would resolve outside `namespacesPath`.

---

## 5. Data model

### 5.1 `ManifestFile`

| Field | Type | Description |
|-------|------|-------------|
| `Content` | `[]byte` | Raw manifest bytes — written verbatim, returned verbatim. |
| `Filename` | `string` | Source filename, used to pick the on-disk extension (`.yaml`, `.md`). Stored in the meta sidecar so the matching content file can be re-located on read. |
| `Ref`, `Commit` | `string` | The release the manifest was read at, when the writer knew it: an add, advance, staging or adoption records the target it read; discovery records the tag it filed a build under and, from the ref snapshot it reads first, that tag's commit (a branch build records no commit, since a branch moves under it). A reader reuses the bytes for that exact release only — same ref, same commit — so a moved tag, or another tag of the same commit, is read from the host again. |
| `Default` | `bool` | Set by a preview of a refless namespace on the manifest it settled on (`pkg@stable` for `pkg`). A later view of that namespace is answered from the entry carrying it, whatever its age, and re-checked behind the answer; entries without it (a build discovery filed under a tag) are not, since they name no channel. |

### 5.2 `VaultMetadata`

| Field | Type | Description |
|-------|------|-------------|
| `CachedAt` | `time.Time` | Wall-clock time at which `PutArrow` was called. Used to compute staleness against the configured TTL. |
| `Filename` | `string` | Original filename — required to reconstruct the manifest path on `Get`. |
| `Ref`, `Commit` | `string` | The release a manifest was read at (see `ManifestFile`); on a confirmed-absent marker, the commit the fetch found no manifest at. |
| `Default` | `bool` | See `ManifestFile`. |

`Source`, `EvictionTTL`, `OS` from the previous design are *not* present. TTL is a single global value from config, not per-entry. Source URL is reconstructible from the namespace via `Namespace.CloneURL()`.

### 5.3 `CollectionVaultEntry`

| Field | Type | Description |
|-------|------|-------------|
| `Collection` | `*domain.Collection` | The full collection aggregate (meta, members, follow timestamp, failed arrows). |
| `Metadata` | `VaultMetadata` | Only `CachedAt` is populated for collections — `Filename` is unused. |

On-disk representation (private to `manifest.go`):

| JSON field | Source |
|-----------|--------|
| `collection` | `*domain.Collection` marshalled directly |
| `cached_at` | clock at `PutCollection` time |

Collections do not carry a separate sidecar — the cached_at timestamp is part of the same `collection.json` file.

---

## 6. Caching semantics

### 6.1 TTL and staleness

| Value | Source |
|-------|--------|
| Default TTL | 24 h (hard-coded fallback in `New`) |
| Override | `vault.ttl` in `config.yaml` parsed via `time.ParseDuration` |
| Default sweep interval | 5 m (hard-coded fallback) |
| Sweep override | `vault.sweep_interval` in `config.yaml` |

`GetArrow` returns:

| Cache state | Returned `error` | Returned `ManifestFile` |
|-------------|------------------|-------------------------|
| Fresh hit (TTL not expired) | `nil` | populated |
| Stale (TTL expired but on-disk) | `ErrStale` | populated — caller may refresh or fall back |
| Miss (no meta or no manifest file) | `ErrNotCached` | zero value |
| Read error | wrapped error | zero value |
| Invalid namespace | `ErrInvalidNamespace` | zero value |

`GetCollection` mirrors this contract for the collection envelope.

The stale-but-still-returned shape is deliberate: callers (resolver, collection service) use the stale content as a graceful-degradation fallback when Manifold cannot reach the upstream repository.

### 6.2 Cache-first resolution sequence

The arrow store resolver lives at `internal/app/repositories/arrow/internal/store/resolver.go`. It is the canonical Vault + Manifold composition site for arrows. It serves namespaces the catalog has no row for (previews); a catalogued identity is answered from its row, so an expired entry is never refetched at a moving selector's current head.

```mermaid
sequenceDiagram
    participant Caller as ArrowStore.ResolveManifest
    participant Vault
    participant Manifold

    Caller->>Vault: GetArrow(ctx, ns)
    alt Fresh hit
        Vault-->>Caller: ManifestFile, nil
        Caller->>Manifold: ParseArrow(content)
        Manifold-->>Caller: *domain.Arrow
    else ErrStale
        Vault-->>Caller: ManifestFile, ErrStale
        Caller->>Manifold: ResolveArrow(ctx, ns)
        alt Manifold OK
            Manifold-->>Caller: arrow, rawBytes, filename
            Caller->>Vault: PutArrow(ctx, ns, {rawBytes, filename})
            Vault-->>Caller: nil
        else Manifold fails
            Caller->>Manifold: ParseArrow(staleContent)
            Manifold-->>Caller: *domain.Arrow (from stale)
        end
    else ErrNotCached
        Vault-->>Caller: zero, ErrNotCached
        Caller->>Manifold: ResolveArrow(ctx, ns)
        Manifold-->>Caller: arrow, rawBytes, filename
        Caller->>Vault: PutArrow(ctx, ns, {rawBytes, filename})
        Vault-->>Caller: nil
    end
```

Collections follow the same pattern in `internal/app/repositories/collection/collection.go` — the `Get` method first asks Asynx (followed collections live there), then falls back to `vault.GetCollection`, with identical fresh / stale / miss handling.

### 6.3 Sweep state

```mermaid
stateDiagram-v2
    [*] --> Idle: Start(ctx)
    Idle --> Sweeping: ticker fires (sweep_interval)
    Sweeping --> SweepingArrows: sweep()
    SweepingArrows --> SweepingCollections: read meta files in vaultPath
    SweepingCollections --> Idle: cached collections\nin namespacesPath
    Idle --> [*]: ctx.Done()
```

Per tick:

1. `sweepArrows` lists `vaultPath`, finds every `*.meta.json`, reads it, and calls `deleteArrow` for any whose `CachedAt + ttl` is in the past. Both manifest and meta files are removed; the encoded namespace is `url.PathUnescape`d to recover the key.
2. `sweepCollections` goes over the cached collections and deletes the envelopes past TTL. `cachedCollections` finds them, for `ListCachedCollections` too: a `collection.json` three or four folders deep that holds a `collection` and a `cached_at`, in the folder its collection has. It looks no deeper than a folder with an `@` in its name, which is a row's own. The sweep doesn't enter such a folder at all: a `collection.json` there may be a file of the arrow, whatever it looks like. So the envelope of a collection with a version stays after its TTL, which costs a little space, and `GetCollection` still answers it as stale.

Sweep ignores read errors silently. The sweep goroutine has no retry — the next tick reattempts.

---

## 7. Namespace workdir

`WorkDir(ctx, ns)` finds the row's folder (§7.1), records it when it isn't the one with the row's own name, and `MkdirAll`s it with mode `0o700`. It is called by:

- `assembler.Assemble` — sets `ResolvedExecution.WorkDir` for the runtime.
- `assembler/internal/variables.go` — sets the `WORKDIR` and per-dependency workdir variables for execution.

Caching a manifest makes no folder and records none, so adding, previewing and discovering an arrow work without the list of folders. What needs the folder fails when it can't be had, except a stop. It takes the folder and the variables the run it stops has recorded, so the arrow's stop steps still save what they save. Only when nothing is recorded, as for a process that outlived its Core (`detached`), the stop runs without them, and says so: `steps_skipped` in the answer, in the run and in its return ([http-api.md](http-api.md)). The program is asked to quit then, just as that of an arrow that has no stop steps.

`DeleteWorkDir` is wired to the arrow `OnForget` projection (`internal/app/repositories/arrow/internal/reactions.go`) so unfollowing an arrow tears down build artifacts. The cache files in `vaultPath` survive — re-installation does not need to re-fetch the manifest if the TTL has not expired.

Every folder the vault hands out or deletes passes `placeAt`: at least `host/user/repo`, spelled without `.` or `..`, inside `namespacesPath`, and never one of the record's own files. Anything else is `ErrInvalidNamespace`.

### 7.1 Which folder a row has

A row's folder has the row's own name (§4.1), with exceptions. The exceptions are in
`namespacesPath/folders.json`, one entry a row, with the folders that still have to go:

```json
{
  "version": 1,
  "revision": 4,
  "folders": {
    "github.com/u/r@nightly": {
      "folder": "github.com/u/r@stable",
      "moved_from": "github.com/u/r@stable"
    }
  },
  "removals": [
    {
      "folder": "github.com/u/r@beta",
      "row": "github.com/u/r@beta"
    }
  ]
}
```

`moved_from` says which row the folder was given from, so a repeated switch knows it is done.
`removals` holds the folders of removed rows until they are gone (§7.4). It is written before the
first file goes, so files a failed removal left behind don't count as files somebody keeps.
`revision` grows by one with every change.

A folder is looked for in this order:

1. the one `folders.json` gives the row, or the one that has to go since the row was removed: a
   row that comes back takes it off that list and has its files again;
2. the one with the row's name, or with a name of an earlier layout, unless `folders.json`
   gives it to another row, or to one inside it (§7.3). When the folder with the row's name
   belongs to another row, no earlier layout is tried: those files are more likely that row's;
3. when another row has it: the same name with `~2`, `~3` and so on, the first that no row has
   and that isn't on disk. It is recorded before the folder is made, so a row never changes
   folder. git forbids `~` in a ref, so such a name is never another row's own.

Two names are the same folder when the filesystem says so, which covers names that differ only
in case on macOS and Windows; for two folders that aren't on disk, names that differ only in
case count as the same.

**Writing it.** A change reads the list, writes a new one in full to a temporary file beside it,
flushes that, and puts it in place in one step; the folder is flushed too where the system can.
A stop in the middle leaves the earlier list and at most a `folders.json.*.tmp`, which the next
write removes; one that can't be removed is logged. `folders.json.lock` is held for the whole change, so two processes with one home
don't undo each other's. On Windows a file another program has open is tried again for a second,
and a read-only list is made writable.

**The copy.** `folders.json.bak` is a copy of the list. It holds the list as it was when the
list is replaced, and the new one right after. It never stays one change behind: put back, such
a copy would give the last switched arrow's folder to nobody.

When somebody puts an older list back, the copy beside it is the newer one. Before the next change
writes over such a copy, it is kept as `folders.json.bak.<revision>-<digest>`, and the log names
it. So is a copy of the same age that says something else, and one this build can't read. The next
list gets a higher `revision` than both.

**A list that can't be read** is `ErrFoldersUnreadable` for every folder: nothing is handed out,
made or deleted, because any answer could be the folder of another row. The error names both
files and says to put a good copy back and to delete neither. It is given when

- the file is gone and its copy isn't;
- it is damaged, or its `version` isn't one this build knows;
- a folder in it isn't the folder of one arrow (`github.com/u` would be every arrow of that
  user, and `github.com/u/r` may hold those of a group), or two rows name the same folder, in any
  case.

A home without either file has no such rows: that is every home before its first start with this
build. When both are lost later, a switched arrow gets a new, empty folder, and its files belong to
the row whose name the folder has. A folder that was moved can't be told from its old row's then: nothing on disk says so, and nothing can repair it. But `folders.json.lock` is still there
then, so the next change writes in the log that the list is gone.

### 7.2 Giving a folder to another version

`Rehome(from, to)` makes the folder of `from` the folder of `to`. Only `folders.json` changes:
the folder keeps its place and its name, so open files, a folder on another drive, and paths an
installer wrote down stay right. From then on `from` owns no folder, and removing it deletes
nothing.

| State | Answer |
|---|---|
| `to` has the folder of `from` already | Done, nothing changes. A stopped switch calls it again. |
| `to` has no folder, or an empty one | The folder is given; the empty one is removed, unless another row could own it (§7.4) or the catalog can't be read. |
| `to` isn't recorded, and a folder with its name has files | The folder is given. The other folder stays as it is: it is what an earlier removal couldn't delete. |
| `to` keeps files in a recorded folder | `ErrWorkDirTaken`, nothing changes. |
| The folder of `to` still has to go (§7.4) | The folder is given. What the removal left goes at a later start. |
| A folder or `folders.json` can't be read, or the new list can't be put in place | An error, nothing changes. |
| The new list is in place, but its folder can't be flushed or the copy can't be written | An error, though the folder is given. Calling it again finds it done and brings the copy up to date. |

`MovedFolders` lists every row that has the folder of another one, with the row it came from, so a
rename that was cut off can be found.

`Rehome(to, from)` undoes it, for as long as `from` was given no new files. A folder that isn't
on disk is given all the same, since its drive may only be away. An empty folder is removed only
when it is a real one: a link stays, and so does what it points at.

**An older Core.** A build from before `folders.json` looks for a folder by the row's name
alone, so after a switch it would start the arrow in an empty folder, and removing the other
version would delete the files. Going back to such a build after a switch isn't supported. Core's
own update can go back by itself: it puts the previous binary back when the new daemon doesn't
answer within 30 seconds (`cli/selfupdate`). That is safe for as long as no folder moves before
the daemon answers, so nothing may call `Rehome` while Core starts, and a switch that was
interrupted goes on only after the server listens. Between two builds that know `folders.json`,
one that meets a newer `version` refuses it.

### 7.3 Folders inside one another

An earlier layout made a folder of every `/` in a selector, so the folder of `r@release/1` is
inside the one of `r@release`. Nothing on disk tells such a folder from one that `r@release` made
for itself with the name `1`. The catalog does, but only for as long as both rows have been there
since then.

So `KeepFolders` writes them down, at every start of Core and before anything can delete a folder
([usecases.md](usecases.md) §7): first every row whose folder is inside another one, then every row
whose folder holds one of those. Every start and not only the first, because an older build may have
been used in between. With nothing new it reads the list, looks for the few rows with such a name,
and writes nothing.

It is given the rows that were ever used: installed or run once, or with a runtime now. A runtime
that says only that the software was found on the machine (`preinstalled:`) is no use, since no step
ran and no folder was made. A row the person only added counts too, unless its name is inside the one of another row in the catalog: then
the folder with its name may be one that arrow made for itself. Such a row isn't given the folder,
and §7.4 still keeps the folder from being deleted.

| Case | What happens |
|---|---|
| Both were used | Both are recorded and keep their folders. |
| The inner one is added later, or was never used | It gets a folder of its own, with the usual flat name. |
| The outer one is added later | The folder with its name holds a recorded one, so it counts as taken and the row gets `~2`. |
| One is given to another version | As always (§7.2). A recorded folder inside doesn't count as files of the outer one. |

A row with a `/` in its selector is recorded as soon as it gets a folder, whatever its name, so a
later start never takes it for a row of the earlier layout.

One row never stops the others. A row without a ref has the folder of the whole repository, which can't
be recorded for one arrow: it is left out, and the arrows inside that folder are recorded. A row of the
catalog that can't be decoded is left out of the catalog's list with a line in the log; its name still
counts as one that could own its folder. When it can't be read whether a row was used, or its folder can't be
looked into, the log says so and only that row gets `ErrFoldersNotKept`, until the next start. When
the list can't be read or written, that is the answer for every row whose folder is inside another
one. On a filesystem that tells upper from lower case, two rows whose nested folders differ only in
case can't both be recorded. The second gets a new folder, and the log names the old one.

### 7.4 Removing a folder

**Core never deletes a folder that another row in the catalog could own.** `remove_folder.go` is the
only place that answers this, for every folder that is removed. A row could own the folder it has in
`folders.json`, the one with its name, and the ones with the names earlier layouts gave it, whether
or not it was ever used and whether or not anything is recorded. Two paths are one folder when the
disk says so (`os.SameFile`), which covers another case and links; where the disk can't be asked, names
that differ only in case count as the same.

A removal has two steps:

1. `OrderRemoval`, before the catalog forgets the row: the row loses its entry, and its folder is written to `removals`. When that can't be written, the arrow isn't removed and the answer says why. So does a folder with the row's
   usual name that nobody has: the one a switch to that row left alone (§7.2).
2. `DeleteWorkDir`, after the catalog forgot the row: the catalog is read, and what nobody else could own is deleted.

| The folder | What happens |
|---|---|
| Nobody else could own it, or anything in it | It goes, and so does its line in `removals`. |
| Another row could own it | It stays, and so does its line. |
| Another row could own a folder inside it | Everything else in it goes. When that inner folder is recorded for its row, the removal is done: the rest goes with that row. Otherwise the line stays. |
| It isn't known to be the row's own, because the row had `ErrFoldersNotKept` | As above, and it also stays while it is inside the folder of another row. |
| Something can't be deleted, or the catalog can't be read | The error is returned, and the line stays. |

What stays is named in the log. `FinishRemovals` tries every line again at the next start, after
`KeepFolders`, so a folder goes once the last row that could own it is gone. The line of
a row that is in the catalog, because it was added again or because Core stopped before the catalog
forgot it, is dropped and the row has its folder again.

After a switch the row in `moved_from` has given its folder away, so its name doesn't keep the folder
from being removed. Only the last of several switches is known: after `a` → `b` → `c`, with `a` added
again, removing `c` leaves the folder until `a` is removed too.

What this leaves on disk: a subfolder that an arrow made for itself and that has the name of another
row in the catalog, until that row is removed.

A link on the way to such a folder is left alone.

---

## 8. Indirect dependencies

The previous spec carried `IndirectDependencies` as a field on `VaultEntry` and described a lifecycle around install / uninstall. The current implementation does not. There is no field for indirect deps in `ManifestFile`, `VaultMetadata`, or `CollectionVaultEntry`, and `PutArrow` accepts no such argument. Indirect-dependency knowledge lives only in DepTree's resolution output and in the Asynx `*domain.Arrow` aggregate (via `Edges`); Vault stores raw bytes and is never consulted to discover transitive dependencies.

---

## 9. Concurrency

| Lock | Scope | Acquired by |
|------|-------|-------------|
| `s.mu` (`sync.RWMutex`) | The map of per-namespace mutexes | `namespaceLock` getter/creator |
| Per-namespace `sync.Mutex` (lazy) | One per namespace key | All Get/Put/Delete operations on that namespace |
| `folders.json.lock`, a lock of the operating system | `folders.json`, between processes | Every change of the record; taken after `s.foldersMu` |
| Per-namespace folder `sync.Mutex` (lazy) | The folder of one row | `WorkDir`, `OrderRemoval`, `DeleteWorkDir`, `FinishRemovals`, and `Rehome` for both rows, in the order of their names |
| `folders.json.locks/<n>`, locks of the operating system | The folder of one row, between processes. 16 files, by a hash of the row's name, so there isn't one for every row there ever was | `OrderRemoval`, `DeleteWorkDir`, `FinishRemovals`, `Rehome`, and `WorkDir` when it makes or records the folder; taken after the mutexes, in the order of the files' names |
| `s.foldersMu` | `folders.json` | Every search for a folder and every change of the record; taken last |

Both reads (`GetArrow`, `GetCollection`) and writes (`PutArrow`, `PutCollection`, `DeleteArrow`, `DeleteCollection`) acquire the per-namespace mutex — there is no read/write distinction at the vault level. The shared `s.mu` is only used to serialise lazy creation of new per-namespace mutexes.

Every `Put*` writes to a temp file in the destination directory and `os.Rename`s into place — concurrent unlocked tools (e.g. an external process tailing the vault) observe an atomic switch rather than a partial write.

---

## 10. Lifecycle integration

| Trigger | Vault call | Site |
|---------|-----------|------|
| Arrow added (manifest fetched at the selector's target commit) | `DeleteArrow` → `PutArrow`, only when the identity has no row yet | `arrow/internal/store/selector.go` (`fetchAtCommit`) |
| Manifest read through the cache (not yet cached) | `PutArrow` | `arrow/internal/store/resolver.go` (`fetchAndCache`) |
| Manifest read from a stale cache hit | `PutArrow` after re-fetch | resolver `resolveStale` |
| Manifest adopted from raw bytes (seed, collection-local arrow, core self-registration) | `DeleteArrow` → `PutArrow` | `arrow.Adopt` (`replaceCachedManifest`) |
| Arrow proven by discovery (tagged or unmarked pass), at the search's default branch | `PutArrow` with `Meta` | `discovery.verifyOne` |
| Discovery candidate that definitively has no manifest (including one Fletcher refuses to build) | `PutArrowNotFound` | `discovery.verifyOne` |
| Arrow about to be removed | `OrderRemoval` | `Arrow.Remove` (`arrow/removal.go`) |
| Arrow removed (`Forget`) | `DeleteWorkDir` | `OnForget` projection in `arrow/internal/reactions.go` |
| Update staged / row advanced | `DeleteArrow(ns)` → `PutArrow(ns, manifest at target commit)` under the same identity | `arrow.StageTarget`, `arrow.Advance` |
| Collection followed / fetched | `PutCollection` | `collection.Get` (`fetchAndCache`, `resolveStale`) |
| Collection unfollowed | `DeleteCollection` | `collection.Unfollow` |
| Step assembly | `WorkDir` | `runtime/internal/assembler/assembler.go` |
| Variable resolution | `WorkDir` for self and dependency edges | `runtime/internal/assembler/internal/variables.go` |
| Engine startup | `Start(ctx)` to begin sweeping | `engine.Container.Start` |
| Start of Core | `KeepFolders` with every catalogued row that was ever used, then `FinishRemovals` with every catalogued row | `repositories.Container.KeepFolder` (`repositories/arrow/keepfolder`) |

Forget-as-a-Service (asynx v0.4.0) supplies the `OnForget` event that the arrow repository wires to `DeleteWorkDir`. The collection repository wires its own `OnForget` to `DeleteCollection` symmetrically. Vault has no Asynx import — all reaction wiring happens in the app layer.

**Confidence in the index.** The row of an auto-made arrow keeps its generator's name, its level, and the level on this machine (`host_confidence`), read from the generator's platforms when the row is written. Results show the same level as the arrow's page without reading the manifest again. The column is empty for a manifest made before Fletcher kept platforms apart.

**Columns of the index.** `AutoMigrate` only adds columns, so renaming one leaves the cached rows behind in the old name without an error. `TestOpenIndex_ColumnsAreStable` pins every column and its position, and only a deliberate change of the schema may edit its list.

**Searching the index.** Every word of the query is tested as a substring of the arrow's identity and texts. The full-text table takes part only when a word is long enough for a trigram, and then only ranks: it never leaves a row out. Its subquery is `MATERIALIZED`, or SQLite would scan and score it again for every row. The limit counts arrows, not refs, so one cached under many refs takes one place. An expired row is left out even before the sweep removed it.

**Tags in the index.** A tag written twice in a manifest is stored once: the three names of a tag row are its key, and a repeated one would fail the whole write.

**Closing the index.** A schema that can't be made closes the database before `Open` answers, because Windows can't remove a file that is still open. Every use of the index runs under one lock with `Close`, so no query gets a handle that is gone, and a sweep that comes after `Close` leaves the index alone.

**Extensions in the index.** `extends`, `extension_type` and `accepts` (the accepted types as JSON) are written from the manifest with the rest of `IndexMeta`; `IndexMetaOf(arrow)` takes from an arrow everything the vault can't read itself. A row has the first two or the last, never both. `IndexQuery.Extends` and `ExtensionType` keep the extensions of one arrow and of one type.

**A tag twice.** A manifest may repeat a tag, and the index writes it once: the tag is part of a key, and refusing the second would make the arrow impossible to find.

**Stars in the index.** Only a search learns stars, and its row expires with the index TTL. Caching the same `namespace@ref` again without a number (a manifest read, an install) keeps the newest number any ref of that namespace has, so a later write never forgets what a search found.

---

## 11. Errors

| Error | Cause | Caller behaviour |
|-------|-------|------------------|
| `ErrNotCached` | No meta file (or no manifest content) for the namespace | Fetch from Manifold and `PutArrow` / `PutCollection` |
| `ErrStale` | Meta exists, content exists, but `now - CachedAt > ttl` | Refresh from Manifold; if refresh fails, parse the stale content |
| `ErrFoldersUnreadable` | `folders.json` can't be trusted (§7.1) | Answer `folders_unreadable` with the paths of the list and its copy; a stop goes on with what the run recorded (§7) |
| `ErrFoldersNotKept` | The folder of this row is one of an earlier layout and couldn't be recorded (§7.3) | Answer `work_dir_unavailable`; the next start records them |
| `ErrWorkDirTaken` | The version a folder is given to keeps files of its own (§7.2) | Refuse the switch |
| `ErrInvalidNamespace` | `Namespace.Validate()` failed, or path traversal attempt detected by `acquireNamespace` | Treat as a programmer error; do not retry |

All other I/O failures (read, write, marshal, rename) propagate as wrapped errors using `fmt.Errorf("vault …: %w", err)`. Deletes are idempotent — `DeleteArrow` and `DeleteCollection` swallow `os.ErrNotExist`.

---

## 12. Constraints

- No network I/O.
- No manifest parsing — bytes in, bytes out.
- No knowledge of Asynx, the runtime, or the wizard.
- Sole owner of namespace workdir path resolution under `namespacesPath`.
- Sole owner of TTL evaluation for cached manifests.
- Idempotent `Delete*` operations.
- Not a data backup. Sweep evicts; callers must accept that any cached entry can vanish on the next tick.
