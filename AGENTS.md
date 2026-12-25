# quiver.core — Codebase Knowledge

> **How to use this file:** It describes concepts, patterns, and conventions — not current implementations. When you need exact method signatures or struct fields, read the actual source file. This file tells you WHERE to look and HOW things are wired, so you can derive the correct implementation from current code.

---

## 1. What Quiver Is

Quiver is a decentralised, event-sourced package manager. It installs and manages software through Git repositories. The `quiver.core` daemon exposes REST and WebSocket APIs for managing:

- **Arrows** — packages (manifests fetched from Git repos)
- **Collections** — curated catalogs of arrows
- **Runtimes** — execution contexts (install, run, stop, uninstall)

Module path: `github.com/rabbytesoftware/quiver.core`

---

## 2. Layer Architecture

Six layers under `internal/`, one binary at `cmd/quiver/`. **Dependencies flow strictly downward** — upper layers never import lower layers upward.

```
cmd/quiver/          ← Cobra CLI entry point
internal/internal.go ← DI wiring (New + Start)
internal/api/        ← HTTP + WebSocket delivery (Gin)
internal/app/        ← Orchestration: usecases, repositories, hub
internal/engine/     ← Stateless business engines
internal/adapter/    ← Storage backends (SQLite via Asynx + GORM)
internal/core/       ← Process singletons: config, metadata, selfmanifest, paths, logger, logring, fns, filelock, gateway, shutdown, starter, throttle, tick, turn
internal/domain/     ← Pure types and state machines (no I/O, no internal imports)
```

### Layer responsibilities

| Layer | Key rule |
|-------|----------|
| `domain/` | No I/O. No imports from other internal packages. Pure types + state machines. |
| `core/` | Config, embedded metadata, path resolution, logger, `logring` (the log ring the logger tees into), FetchNShare I/O, `selfmanifest` (Core's own manifest), `filelock` (a lock on a file that one process holds at a time), `gateway` (the listener the API is served on), `shutdown` (background work that is ended with Core), `starter` (who started this Core, out of `QUIVER_STARTED_BY`), `throttle` (how long a host asks to be left alone), `tick` (waiting for the next tick or the end of a context), `turn` (one at a time for each key). |
| `adapter/` | Asynx event store (SQLite) + generic `Store[T,K]` (sqlite/memory). |
| `engine/` | Manifold, Vault, Wizard, DepTree, Netbridge, Surface, Transcript. Each is independent — no engine imports another; manifold (and its Fletcher subengine) reaches `engine/provider` only through the `hosts.Host` interface wired in `engine/container.go`. |
| `app/` | Owns Asynx aggregates, composes engines + adapters into usecases, owns `WebSocketHub`. |
| `api/` | Gin routes, Gorilla WebSocket. Maps HTTP ↔ usecase calls ↔ DTOs. Knows nothing about Asynx/commands/projections. |

### quiver.core's own self-manifest

`ARROW.md` at the repo root is quiver.core's own arrow manifest — arrows
are resolved from `["ARROW.md", "arrow.yaml"]` at the root of any
namespace (`internal/engine/manifold/.../resolver.go`), so it has to live
there. The root package (`embed.go`) embeds it and `internal/core/selfmanifest.Raw()`
exposes it, so there is a single copy. `go:embed` cannot reach a file above its own
package directory, which is why that one `.go` file lives at the repo root.

Core updates itself through that manifest's ordinary `update:` steps: a `fetch` of the
release binary (`${REF}`, verified by `sha256sums:` against the release's `checksums.txt`) and
a `run` of **the new binary** with the hidden `quiver self-update` command
(`cmd/quiver/selfupdate.go`, logic in `internal/cli/selfupdate`). It detaches itself and exits,
then the detached copy calls `POST /v0/system/shutdown`, waits for the old daemon to die, swaps
the binary at the self path (the old one aside as `quiver.old-<n>`), starts the new daemon
with the recorded arguments and the `QUIVER_STARTED_BY` id the old one had, health-checks it (one that
answers `starting` is waited for as long as it says so) and rolls back on failure. The updater removes its own
aside once the new daemon is healthy (never earlier: it is the rollback), and stale ones at the
start of the next swap. Nothing else in the codebase is
specific to core's update; do not add runtime-aggregate fields or lifecycle special cases
for it. Only a switch of core's own row has a way of its own (`lifecycle/own_switcher.go`, which
asks `selfarrow.Follower`), and it ends in that ordinary update. See
`docs/spec/manifests/v0/versioning.md` §10.2 and §10.3.

### DI construction order (in `internal.New`)

```
engine.New(ctx)
adapter.New()
app.New(engines, adapters)
apiv0.New(appContainer)
api.New(appContainer.Hub, buildInfo, v0Container)
```

Read `internal/internal.go` for the current wiring. Before `engine.New` and until the API serves, `internal/notice.go` lends the listener to `api/v0/starting`, which answers `GET /v0/health` with `starting` and a reason and takes a local shutdown (`docs/spec/subscriptions.md` § What a starting Core says).

---

## 3. Domain Model

Read files under `internal/domain/` for current struct fields — they change without notice. Below are stable descriptions of what each type represents.

### 3.1 Namespace

A string type (`domain.Namespace`) in `domain/user/repo` format, optionally with `@ref` (for a catalog row: its selector, see §3.8) and optionally with a 4th segment for quiver-hosted arrows (`domain/user/repo/auid`). Key operations: strip ref, extract ref, replace ref, validate, extract segments (QUID = first 3, AUID = 4th), derive clone URL.

Read `internal/domain/namespace.go` for exact methods.

### 3.2 Arrow

The canonical catalog aggregate, keyed by `namespace@selector`. Holds the compiled manifest (name, description, variables, netbridge port definitions, per-OS targets — no version field) plus row state: the stored selector kind, what is installed (`Resolved`: ref, commit, fingerprint), what is ahead (`Available`, nil when current — "outdated" is derived from it), installation metadata (user-installed flag, install and last-used timestamps), and whether an app was placed (`AppPlaced`, nil when not known). `Arrow.StartBlock` is the one rule for `startable` and for refusing a start.

**ArrowState** is a string enum with the following valid transitions:

| From | Can transition to |
|------|------------------|
| `absent` | `ready` |
| `ready` | `running`, `installing`, `uninstalling`, `updating`, `outdated` |
| `running` | `stopping`, `detached` |
| `stopping` | `ready`, `draining`, `detached` |
| `draining` | `ready` |
| `detached` | `ready`, `stopping`, `running` |
| `installing` | `ready`, `absent` |
| `uninstalling` | `absent`, `ready` |
| `updating` | `ready` |
| `outdated` | `ready`, `running`, `uninstalling` |
| `removed` | (terminal) |

`IsActive()` returns true for: `running`, `stopping`, `draining`, `installing`, `updating`.

### 3.3 ArrowRuntime

Execution state for an arrow. Tracks current state, active execution (method being run, progress steps, PID, workdir, variables), and last return value (outcome, steps, variables). Lives in `internal/domain/runtime/`.

### 3.4 Collection

A followed catalog of arrows. Holds namespace, follow timestamp, list of arrows in the collection, and collection metadata.

### 3.5 Target

Per-OS entry inside an Arrow manifest. Contains hardware requirements, tool/service dependency edges, exported environment values, and a lifecycle map (`install`, `update`, `execute`, `stop`, `uninstall`, `preinstalled`, user-defined methods).

### 3.6 Lifecycle method constants

```
_install   _uninstall   _update   _execute   _stop
```

These are the names passed to `wizard.Start` and appear as method keys in Arrow.Targets.

### 3.7 OS identifiers

String enum covering: `linux/amd64`, `linux/arm64`, `windows/amd64`, `windows/arm64`, `darwin/amd64`, `darwin/arm64`. `domain.CurrentOS()` returns the running platform.

### 3.8 Versioning model

- **Identity is the selector.** A catalog row is `ns@selector`: a channel (`crowbar@stable`, `crowbar@nightly-latest`), a constraint (`crowbar@v1.*`), a pin (`crowbar@v1.2.0`) or a commit. The kind is classified once from a ref snapshot and stored on the row (zero value = pin). An update never changes it. A refless add is given the repository's default channel.
- **Version is state.** `Resolved` is what is installed, `Available` what a check found ahead. The resolved ref is the version and is what `${REF}` carries (the target ref during `_update`) — never the selector.
- **A switch renames.** `POST /v0/arrow/:ns/switch` makes an installed arrow follow another selector: the row, the runtime, the folder, the ports and the output go to the new name (`arrow.retargeted`, `runtime.inherited`), and the old name is forgotten. quiver.core's own row is switched by the setting `arrows.self_update_channel` instead (`selfarrow.Follower`), and then updated. Two rows are still two arrows, and a plain update still never changes what a row follows.
- **Drift is pure.** `manifold.Drift` compares `Resolved` with what the selector points at in one `RefSnapshot`; channel decisions stay tag-name heuristics (`resolvers/channel.go`).
- **One advance.** Every update moves the same aggregate in place (`arrow.advanced`); there are no successor rows. Only `POST /v0/runtime/:ns/update` and a switch run update steps; `PATCH /v0/arrow/:ns` only re-checks (and advances a row nothing is installed from).
- **Adoption.** `Arrow.Adopt` registers already-installed state offline — quiver.core's own row on boot, seeded manifests, collection-local arrows.

Full model: `docs/spec/manifests/v0/versioning.md`.

---

## 4. Event Sourcing — Asynx Pattern

The project uses `github.com/char2cs/asynx`. Every state change flows through a Command.

### 4.1 Command contract

Every command struct must implement five methods. Read any file under `internal/app/repositories/*/internal/commands/` to see current examples. The five methods:

- `AggregateID() string` — returns `namespace.String()`, identifies the aggregate instance
- `EventName() string` — format: `aggregate.action.<namespace>` (e.g. `arrow.added.github.com/u/r@v1`)
- `ShouldSnapshot() bool` — whether to write a snapshot row after this event; see §4.3 (under asynx v1 this is unconditionally `true`)
- `Validate(current *T) error` — pure; receives current aggregate state (nil = doesn't exist yet); returns `asynxModels.ErrValidation` wrapped in context
- `EmitEvent(current *T) T` — pure; returns next aggregate value; no I/O, no logging

### 4.2 Event naming convention

Pattern: `aggregate.action.<namespace>`

Subscriber patterns use wildcards:
- `arrow.added.*` — subscribe to all instances
- `runtime.ended.github.com/user/repo@v1.0.0` — subscribe to one instance

### 4.3 Snapshot policy

A snapshot is a single upserted row keyed by `aggregate_id` (asynx v1) — O(1) read, constant storage, not an appended row that every future read must scan past. There is no cost tier to optimize for anymore: `ShouldSnapshot()` returns `true` unconditionally, including on high-frequency commands (`AdvanceStep`, `RecordPID`, `AllocatePort`, `DeallocatePort`).

The reader's own auto-snapshot only fires `if result.DidUpcast` (on warm and cold path alike) — it never writes a snapshot on a plain read. With no upcasters registered and `schemaVersion` at 1, that path never triggers here. The only thing that ever writes a snapshot row is a command whose `ShouldSnapshot()` is `true`.

### 4.3.1 Event store schema (asynx v1)

asynx v1 needs its store to commit the event, receipt and delivery entry in one transaction, so the events database (`events.db`, `internal/adapter/eventstore/sqlite`) holds three tables: `events` (unchanged since v0.8 — stream ids are still `events:<aggregate>`), `receipts` and `deliveries`. The last two are created by `AutoMigrate` next to `events`; opening a database written by v0.8 only adds them, so an upgrade needs no data migration and a v0.8 binary still reads the file afterwards. `legacy_upgrade_test.go` builds the exact v0.8.1 layout (events and snapshots tables with real v0.8.1 event JSON, no receipts or deliveries) from SQL and boots v1 over it; no binary fixtures are committed. The package root exposes only the stores' interfaces, `Hosted`, `TxSession` and the sentinels; the GORM entries, the stores and their transaction live under `sqlite/internal/{entries,events,snapshots,conn}`. A change to the store must keep `storetest.Run` and `storetest.RunSnapshots` green (`conformance_test.go`).

Behaviours to know: a snapshot write failure no longer fails `Send` (it reaches the `WithSnapshotErrorHandler` hook only); same-aggregate commands no longer race into `ErrPipelineFailed` inside one process, so the only conflict comes from a second process on the same store. The runtime repository's `sendRetryingConflicts` retries that conflict alone; the `advance` write attempts and `BeginStop` retry any other `ErrPipelineFailed` (store, projection, enqueue) too; `Forget` on an aggregate already being forgotten fails with `ErrForgetInProgress`, which `apperrors.FromForget` maps to `ErrStateViolation`.

### 4.3.2 Read models: sync projections and durable subscribers

asynx v1 lets a read model commit **in the event's own transaction** (`WithSyncProjection`) and lets a subscriber be **durable** (`WithSubscriber`: retried with backoff, redelivered after a restart, ordered per aggregate, at-least-once). Both exist only on the Builder, and `Build()` starts redelivering at once, so `internal/app/bind` does the late binding: `bind.Build` finishes a Builder with one catch-all durable subscriber and one catch-all sync projection that forward to a router kept under `bind/internal/` (only `Build`, `OnEvent`, `Projection`, `Host`, `Erase`, `Bound`, `SyncFn` and `ErrNotBound` are public); repositories add routes while the container wires, and `app.New` calls `Ready()` on every instance when it is done (deliveries wait for it).

- `bind.OnEvent(ax, pattern, handler)` — a durable route on an app-container instance, a logged plain `Subscribe` on any other `asynx.Asynx` (tests). `pattern` is what `Subscribe` takes (wrap globs in `asynx.Topic`). A handler must be idempotent on `(AggregateID, Version)` and returns an error to be retried; the aggregate's later events wait behind it. Never use it for a reaction that must not run twice (`runtime.begun`, the update bracket's `runtime.ended`, which keep plain `Subscribe`).
- `bind.Projection(ax, pattern, fn)` — a sync route; `fn` writes through `eventstore.TxSession(ctx, db, tx)`, never through the pinned single connection directly (that deadlocks). It reports false on an instance that cannot host one, and the repository keeps a durable path.
- `bind.Erase(ax, id)` — deletes an aggregate nobody can decode, with its snapshot and deliveries; asynx's own `Forget` has to read it first.
- Hosted read models: **collections** (`collection.db`), **devices** (`device.db`) and **netbridge ports** (`netbridge.db`) keep their table in the aggregate's own events database (`bind.Host(ax)`, `eventstore.Hosted`). The row is readable the moment `Send` returns and a failed write drops the event. Rows an earlier release kept in `store/collections.db`, `store/device_store.db` and `store/netbridge_ports.db` are copied in on first boot (existing rows win) and the old file is kept as `<name>.migrated`; a downgrade to a release without hosted read models therefore starts with empty versions of them until that file is renamed back.
- The **arrow catalog** stays in `store/arrows.db` and is fed by a durable (not sync) route: its projection runs the dependency-graph reaction first, which reads the catalog and the manifest (network), so it cannot run inside a transaction holding the events database's one connection, and the row must not become readable before its edges exist (`reactions.project` in `repositories/arrow/internal/reactions.go`). A failed read-model write is now retried instead of dropped.
- Hub broadcasts and cross-repository callbacks (`OnRuntimeXxx` except `OnRuntimeEnded`, `OnCollectionFollowed`) are durable. So is `downloadqueue.OnChanged`, for the hub and for the job runner it wakes. `OnRuntimeEndedDurable` is the hub's; `OnRuntimeEnded` stays plain for the update bracket.
- Delivery failures reach `WithDeliveryErrorHandler` (logged with the attempt); an aggregate that exhausts its attempts is parked and redelivered by the next boot.
- A `SendWait` from a context derived from a handler's, to the aggregate that handler is handling, fails with `ErrSendWaitFromHandler`. `runtime.SetVersionOutdated` sends from `outsideHandler(ctx)` for that reason; only the integration suite catches the class (`make test-integration`).

### 4.4 Aggregate removal

Use `asynx.Forget(aggregateID)` — not a command. Triggers `OnForget` hooks for downstream cleanup.

### 4.5 Validation errors

Wrap `asynxModels.ErrValidation` with context. Never return `ErrValidation` bare.

### 4.6 Aggregate IDs are not unique across aggregate types

Arrow and Runtime commands both return `Namespace.String()` from `AggregateID()`. Their event streams stay separate *only* because each asynx instance (`internal/app/container.go: newAsynx`) has its own db file. Never point two asynx instances at the same store — their streams would interleave into one and corrupt both.

### 4.7 WorkersPerShard must stay above 1

`internal/app/container.go: newAsynx` sets `Shards: 8` and leaves `WorkersPerShard` at the asynx default. Do not drop it to 1: `DELETE /v0/arrow/:ns` → `axArrow.Forget` → the synchronous `OnArrowRemoved` cascade wired in `internal/app/repositories/container.go`, which calls `Graph.RemoveDependencies`, `Graph.UnlinkExtension` and then `Runtime.Forget` — the latter a blocking call into `axRuntime`, which contends with the wizard drain goroutine already running inside `axRuntime` for that same aggregate. Each aggregate gets its own asynx instance and shard pool, so this is a cross-instance circular wait, not two aggregates sharing a shard — restoring more workers only widens the window instead of closing it. The real fix (making the forget-cascade non-blocking, with a boot-time reconcile for cascades that never complete) is not yet implemented. Read the `WorkersPerShard` decision in `docs/spec/usecases.md` before touching this.

`.github/workflows/ci.yml` never runs the `integration` build tag, so this class of bug passes CI silently. Only `make pr-checks` (which runs `test-integration`) catches it — run it before any change to sharding or the forget cascade.

---

## 5. App Layer Patterns

Read `internal/app/` for current code.

### 5.1 Sentinel errors

<<<<<<< HEAD
All app-layer sentinel errors live in `internal/app/errors/errors.go`. The available sentinels are: `ErrNotFound`, `ErrAlreadyExists`, `ErrStateViolation`, `ErrMethodNotFound`, `ErrFetchFailed`, `ErrInvalidNamespace`, `ErrDependentsExist`, `ErrInvalidManifest`, `ErrPlatformNotSupported`, `ErrMissingVariable`, `ErrReservedVariable`, `ErrExecutionSuperseded`, `ErrInvalidConfig`, `ErrInvalidPairingCode`, `ErrUnauthorized`, `ErrChannelNotFound`, `ErrNoSurface`, `ErrNoApp`; for downloads `ErrDownloadNotFound`, `ErrDownloadAlreadyInstalling`, `ErrDownloadFinished`, `ErrDownloadNotFront`, `ErrDownloadFailed`, `ErrChecksumMismatch`, `ErrReleaseMoved`, `ErrStepFailed`, `ErrDependencyFailed`, `ErrInterrupted`; for extensions `ErrExtensionParentMissing`, `ErrExtensionNotAccepted`, `ErrExtensionRemovalFailed`; for running arrows `ErrVersionNeeded`, `ErrArrowRunning`, `ErrMethodRunning`, `ErrServiceFailed`, `ErrPortTaken`, `ErrOutputNotFound`, `ErrProgramLeft`, `ErrStateUnreadable`; and `ErrSearchWordsRequired`.
=======
All app-layer sentinel errors live in `internal/app/errors/errors.go`. The available sentinels are: `ErrNotFound`, `ErrAlreadyExists`, `ErrStateViolation`, `ErrMethodNotFound`, `ErrFetchFailed`, `ErrInvalidNamespace`, `ErrDependentsExist`, `ErrInvalidManifest`, `ErrPlatformNotSupported`, `ErrMissingVariable`, `ErrReservedVariable`, `ErrExecutionSuperseded`, `ErrInvalidConfig`, `ErrInvalidPairingCode`, `ErrUnauthorized`, `ErrChannelNotFound`, `ErrNoSurface`; for downloads `ErrDownloadNotFound`, `ErrDownloadAlreadyInstalling`, `ErrDownloadFinished`, `ErrDownloadNotFront`, `ErrDownloadFailed`, `ErrChecksumMismatch`, `ErrReleaseMoved`, `ErrStepFailed`, `ErrDependencyFailed`, `ErrInterrupted`; for extensions `ErrExtensionParentMissing`, `ErrExtensionNotAccepted`, `ErrExtensionRemovalFailed`; for running arrows `ErrVersionNeeded`, `ErrArrowRunning`, `ErrArrowInstalled`, `ErrMethodRunning`, `ErrServiceFailed`, `ErrPortTaken`, `ErrOutputNotFound`, `ErrProgramLeft`, `ErrStateUnreadable`; and `ErrSearchWordsRequired`.
>>>>>>> 0bde1c23

Every sentinel has exactly one row, with a code of its own, in the table in `describe.go` beside it; the codes are the constants in `codes.go`, which the table and `apierr` both use; a test reads this package and fails for one without a row. `apperrors.Describe(err)` gives the code, the sentence and the detail, to the API and to whatever the app layer writes down about a failure. The table's order is the only order: the first row that matches wins. An error about particular arrows is `apperrors.NewAffectedArrows(sentinel, namespaces)`. Any error with a `Detail() map[string]any` method puts that map in the answer's `detail`.

Always wrap with context: `fmt.Errorf("operation name: %w", apperrors.ErrXxx)`. Never create new sentinel errors in usecases or handlers — add to `errors.go` if a new one is truly needed.

### 5.2 Usecase interface pattern

Each usecase is an exported interface + unexported struct. Constructor is exported and returns the interface. The struct holds only injected dependencies. Example structure (read actual files for current signatures):

```
type FooUsecase interface { ... }
type fooUsecase struct { dep1 ..., dep2 ... }
func NewFooUsecase(dep1, dep2) FooUsecase { return &fooUsecase{...} }
```

A usecase is the thin last bridge before the API: validate input → one repository call → map the error. Orchestration (locks, goroutines, event subscriptions, multi-step flows) lives in a repository — the runtime verbs and the update bracket in `repositories/lifecycle`.

### 5.3 Error wrapping

Every call site wraps with context: `fmt.Errorf("operation: dep call %s: %w", ns, err)`. Chain reads outward from the error: `"install: add dep to catalog github.com/u/r@v1: not found"`.

### 5.4 Repository callback wiring

Cross-repository reactions wire in `repositories/container.go` via a `wireCallbacks()` helper. Pattern: `c.Arrow.OnArrowAdded(func(...) { c.Graph.SyncDependencies(...) })`. All wiring errors use the prefix `repositories: wire <EventName>: %w`. A repository never imports a sibling repository: one that needs others (`lifecycle`) declares the small interfaces it uses in its own package and is handed the concrete repositories by the container (`wireLifecycle` also starts its `runtime.ended` reaction and lets the arrow repository's version check hold a settling row's badge).

### 5.5 Hub broadcast registration

WebSocket broadcasts are registered in `repositories/hub_projections.go → RegisterHubProjections`. Pattern: subscribe to an `OnRuntimeXxx` callback (durable, see §4.3.2), call `hub.BroadcastXxx(data)` inside. Never call broadcasts from usecases.

### 5.6 Container struct pattern

Each layer (`engine`, `adapter`, `app`, `repositories`, `usecases`) has a `Container` struct with exported fields for sub-components and a `New(...)` constructor that returns `(*Container, error)`. Construction errors use prefix `<layer> container: <component>: %w`.

---

## 6. API Layer Patterns

Read `internal/api/v0/` for current code.

### 6.1 Handlers struct

Each endpoint group has a `Handlers` struct that holds the usecase interface and a `New(svc) *Handlers` constructor. Methods on the struct are the Gin handler functions.

### 6.2 Response helpers

All response writing goes through `internal/api/libs/`:
- `libs.WriteFailure(c, err, subject)` — an error, answered with its status, code, sentence and detail; a 5xx is logged with its whole chain, except `no_surface`, which is an expected state
- `libs.WriteUnauthorized(c, msg)` — a request without a usable token, with the code `unauthorized`
- `libs.WriteErr(c, status, msg, subject)` — a request refused by the handler itself, without a code
- `libs.WriteMutationOK(c, status, subject)` — write success (201/204)
- `libs.WriteQueryOK(c, data)` — read success (200)
- `apierr.FailureOf(err)` — what `apperrors.Describe` says, with the HTTP status of its code

### 6.3 HTTP/WebSocket dispatch

The `dispatch(rest, ws gin.HandlerFunc)` helper in routes files checks for the `Upgrade: websocket` header and routes accordingly. One `GET` route can serve both.

### 6.4 Swagger annotations

Every handler function has swagger doc comments. Format: `@Summary`, `@Description`, `@Tags`, `@Param`, `@Success`, `@Failure`, `@Router`. Read any existing handler for the exact format. Running `make build-docs` regenerates `docs/swagger/` — CI fails if it's stale.

### 6.5 The console

`GET /v0/console/logs`, `GET /v0/console/commands` and `POST /v0/console/exec` (`api/v0/endpoints/console`) let a client read the daemon's logs and run its own CLI tree (advertised as `console.v1` on `GET /versions`; contract in `docs/spec/console.md`).

- **Default-deny.** A CLI command runs from the console only if it and every ancestor below the root carry `clierr.AllowInConsole`. A new command is unreachable until opted in, and `TestAllowed_RealTree_ExposesExactlyTheApprovedCommands` pins the set.
- Lines are split on spaces and refused if they hold control or shell characters; nothing is quoted and no shell is involved. Commands run in a fresh tree with an injected `commands.Deps.Session` that dials the daemon's own address, so `--server`, `--context` and `--config` have no effect.
- Logs reach the console through `logring`, a `slog.Handler` wrapper that `core.New` builds and hands to `logger.Init`, exposed as `Core.Logs()`; sensitive attribute keys are redacted before storage. The per-call `exec` audit record is a deliberate handler log (nothing to return it to).

### 6.6 API versioning

Each version implements `Prefix() string`, `Register(*gin.RouterGroup)`, and `WSHandler() WSVersion`. New versions are passed to `api.New(...)` variadic — no changes to `api/container.go`.

---

## 7. Repository Internal Layout

```
repositories/<name>/
  <name>.go              ← public interface + constructor
  internal/
    commands/            ← one file per Asynx command
    store/               ← read-model store (GORM)
      internal/
        storage/         ← GORM models + view structs (arrow: one file per concern: loading, writing, parent row, search, deleting)
        projections/     ← Asynx projections → update read model
    upcasters/           ← Asynx event upcasters (schema migration)
    reactions.go         ← internal Asynx subscriptions
    hooks.go             ← public callback hooks (OnXxx)
    recovery.go          ← crash recovery (runtime only)
    mocks/               ← test doubles for this repository
```

<<<<<<< HEAD
`repositories/lifecycle/` owns no aggregate: it orchestrates the runtime verbs over the arrow, runtime, graph and download queue repositories. `lifecycle.go` holds the interface and the constructor; `arrow.go`, `runtime.go`, `graph.go` and `queue.go` what it asks of each repository; `folders.go` and `ports.go` what a switch asks of the vault and the netbridge; `enqueuer.go` installs and updates as jobs; `switcher.go` a switch as a job, or the rename of a row nothing is installed from; `own_switcher.go` a switch of core's own row, through what `own_row.go` asks of `selfarrow`; `entered_runtime.go` keeps services and cascades away from a held name; `update_end.go` who hears the end of an update's run, the switch that began it or the settling; `withdrawer.go` taking an arrow's job back; `turned_runtime.go` keeps a job from beginning a run while it is taken back, one turn at a time for each job (`internal/core/turn`); `internal/bracket/` the per-row bracket (remembered targets, the update bracket, the catalog advance), `internal/commits/` the detached update commits a shutdown drains, `internal/settle/` the settling of an ended update (commit or restore, the dependencies it dropped, badge holds), `internal/deps/` the dependencies an update adds or drops (`sync.go`), installs with their dependencies in its `internal/installation/` (`internal/order/` what is missing, `internal/awaiting/` the wait for the end of a run), the stop/uninstall cascades (`reactions.go`), what they may take (`unneeded.go`), who keeps a person from taking a version away (`needing.go`, `keepers.go`), the uninstall and the removal a person asks for (`leaving.go`) and, in `target_deps.go`, what another version adds or no longer needs and taking away what nobody needs, `internal/hold/` the names a switch holds, or lends while it waits for the app, and the dependencies it needs meanwhile, `internal/entrance/` the one answer to who may use, enter or need such a name, `internal/verb/` the parts of the `Lifecycle` interface by who uses them, `internal/plan/` what turns a target into a job, `internal/retarget/` the switch itself (`retarget.go` the job, `ending.go` recording it, ending it and taking it back, `internal/admission/` what refuses it, `internal/claim/` what its new version needs of other names, `internal/version/` the manifest of the new version, `internal/rest/` the wait until nothing of the arrow runs, which the job says to clients (`waiting_for`), `internal/moving/` the moves in their order, which of their errors can never pass, taking them back and the renames a start finishes, `internal/stepping/` the switches whose steps run, so a person can end one), `internal/service/` the services that run with an arrow, `internal/leftover/` whether a step of a job the last Core carried out still lives, `internal/jobrunner/` the goroutine that carries out the download queue (`fetcher.go` one download at a time, `sizer.go` the sizes, `carrier.go` each install on its own goroutine, `recovery.go` what a restart does with each job, `internal/conclusion/` how a job whose steps ended is finished, and `ledger.go` what is still open for a job: the changes the queue could not take yet, which are tried again, and the ends that wait for a step the last Core left), and `internal/holding/` the folders under `~/.quiver/downloads` the files wait in, with the manifests an update may need again (the one that is installed and the target's). An install and an update are each split in two: planning (`deps/internal/installation/planner.go`, `bracket/update_planner.go`) answers what would run and changes nothing, and carrying out runs it once the files are here. In the download queue repository, `internal/meter/` holds the bytes of the current download, which are in memory and never events, `internal/lookout/` the look whether it stalls, and `mocks/` opens a queue on a folder for the tests of other packages. In the arrow repository, `internal/advance/` holds adding a row, advancing, adoption, `Available` records and writing the row of the version an arrow is switched to (`retarget.go`), `internal/door/` who is asked before a row is written under a name, `internal/validation/` the answer about a manifest, `internal/versioncheck/` one version check with the outdated badge it leaves and the stars it asks for (`stars.go`), `internal/measuring/` the walks that count an arrow's folder, and `internal/watch/` the periodic version check. Its `internal/store/` answers through one folder per question under `store/internal/`: `listing/` the catalog's list, `catalogued/` the row a namespace names, `detail/` the detail view and the preview of what has no row, `uncatalogued/` the manifest of a namespace with no row, resolved once for everyone who asks at the same time, `search/` the catalog's search, and `versionclaim/` who may run the passive version check. `store/` itself keeps the interface, the vault and manifold resolution (`resolver.go`, `held.go`, `resolve_release.go`) and the selectors (`selector.go`).

In the runtime repository, `internal/launch/` holds the Begin* commands, the check that a run could begin and the errors they answer with, `internal/stopping/` the wait for a runtime that is stopping, `internal/ended/` the word that a run has left its row, `internal/siderun/` the method that runs beside a running arrow, `internal/printout/` what each run prints, kept through the transcript engine, `internal/appwatch/` finds installed apps that were opened outside Quiver and has them followed, `internal/prefetch/` what a run would fetch (`Prepare`, `Fetch`, `FetchSize`), `internal/jobrun/` the runs of a job and `internal/jobend/` their end together, `internal/heritage/` what the name an arrow was switched to takes over, `internal/rest/` whether anything of an arrow runs and the wait for its end, and `internal/assembler/` what a run is made of (`planned.go` adds the exposed entries and the ports it opens; a `Preview` makes no folder and reserves no port; `launch/` and `prefetch/` each declare what they ask of it), `internal/exposure/` keeps an arrow's open ports equal to its run, `internal/openport/` names the ports a run opens, `internal/methodlist/` lists what an arrow can do, `internal/savednumber/` finds when the number of a process was saved, and `internal/runlist/` finds the services that run for another arrow and what runs for a download job, `internal/readfault/` tells a row nobody can decode from a store that can't be read just now, `internal/remnant/` whether a program that couldn't be ended still runs, which refuses every order (`launch.Guarded`, which first has recovery settle a row it had put off), and `internal/later/` holds what recovery does only once every row was looked at, and what recovery or a run couldn't read or write yet; `drain.go` turns a run's events into commands, stamps the catalog when it succeeded and tells `internal/placement/`, which decides what to record of the arrow's app, that it ended, as recovery does for a run the last Core left.
=======
`repositories/lifecycle/` owns no aggregate: it orchestrates the runtime verbs over the arrow, runtime, graph and download queue repositories. `lifecycle.go` holds the interface and the constructor; `arrow.go`, `runtime.go`, `graph.go`, `queue.go` and `library.go` what it asks of each repository; `enqueuer.go` installs and updates as jobs; `withdrawer.go` taking an arrow's job back; `open_jobs.go` which open job answers a request; `job_mover.go` where a job goes that has to wait; `turned_runtime.go` keeps a job from beginning a run while it is taken back; `internal/bracket/` the per-row bracket (remembered targets, the update bracket, the catalog advance), `internal/commits/` the detached update commits a shutdown drains, `internal/settle/` the settling of an ended update (commit or restore, badge holds), `internal/deps/` installs with their dependencies, dependency sync and removing dependencies nobody needs, `internal/service/` the services that run with an arrow, `internal/dropping/` the dependencies an update drops or brings: marked on their rows, the dropped ones let go once it is recorded, their names given back and the brought ones let go when it fails, for extensions `internal/admission/` (which installed version of its parent one joins with which release, and whether a parent's update would strand one), `internal/removal/` (their stop and uninstall before the parent's, and taking away a dependency nobody needs once its family is free), `internal/keeping/` (what marks a parent as wanted, and the one rule whether anything needs an arrow) and `internal/parentturn/` (the turn of a parent: an uninstall takes it or is refused, and the job runner takes it for the updates and extension installs, which wait in the queue meanwhile), `internal/leftover/` whether a step of a job the last Core carried out still lives, `internal/jobrunner/` the goroutine that carries out the download queue (`fetcher.go` one download at a time, `sizer.go` the sizes, `carrier.go` each install on its own goroutine, `recovery.go` what a restart does with each job, `ledger.go` what is still open for a job: the changes the queue could not take yet, which are tried again, and the ends that wait for a step the last Core left, `internal/gate/` which jobs have to wait for the family of their arrow, and `internal/conclusion/` the end of a job that went well), and `internal/holding/` the folders under `~/.quiver/downloads` the files wait in, with the manifests an update may need again (the one that is installed and the target's). An install and an update are each split in two: planning (`deps/install_planner.go`, `bracket/update_planner.go`) answers what would run and changes nothing but the release and the parent of an extension, and those only when the run can be prepared, and carrying out runs it once the files are here. In the download queue repository, `internal/meter/` holds the bytes of the current download, which are in memory and never events, `internal/lookout/` the look whether it stalls, and `mocks/` opens a queue on a folder for the tests of other packages. In the arrow repository, `internal/advance/` holds advancing, adoption and `Available` records, `internal/acceptance/` whether the arrow an extension extends accepts a manifest before it is written, `internal/cataloguing/` adding and removing a row, marking it as asked for by the user, and the mark on a dependency an update drops with its end when an installed arrow names it (`dropping.go`), `internal/validation/` the answer about a manifest, `internal/versioncheck/` one version check and the outdated badge it leaves, `internal/starcheck/` the stars of a repository and when they are asked for again, `internal/measuring/` the walks that count an arrow's folder, and `internal/watch/` the periodic version check. Its `internal/store/` answers through one folder per question under `store/internal/`: `listing/` the catalog's list, `catalogued/` the row a namespace names, `detail/` the detail view and the preview of what has no row, `uncatalogued/` the manifest of a namespace with no row, resolved once for everyone who asks at the same time, `search/` the catalog's search, and `versionclaim/` who may run the passive version check. `store/` itself keeps the interface, the vault and manifold resolution (`resolver.go`, `held.go`) and the selectors (`selector.go`).

In the runtime repository, `internal/launch/` holds the Begin* commands, the check that a run could begin and the errors they answer with, `internal/stopping/` the wait for a runtime that is stopping, `internal/ended/` the word that a run has left its row, `internal/siderun/` the method that runs beside a running arrow, `internal/printout/` what each run prints, kept through the transcript engine, `internal/appwatch/` finds installed apps that were opened outside Quiver and has them followed, `internal/prefetch/` what a run would fetch (`Prepare`, `Fetch`, `FetchSize`), and `internal/assembler/` what a run is made of (`planned.go` adds the exposed entries and the ports it opens; a `Preview` makes no folder and reserves no port; `launch/` and `prefetch/` each declare what they ask of it), `internal/exposure/` keeps an arrow's open ports equal to its run, `internal/openport/` names the ports a run opens, `internal/methodlist/` lists what an arrow can do, `internal/naming/` lets an arrow give up its commands and app entries and take them back, `internal/savednumber/` finds when the number of a process was saved, and `internal/runlist/` finds the services that run for another arrow and what runs for a download job, `internal/readfault/` tells a row nobody can decode from a store that can't be read just now, `internal/remnant/` whether a program that couldn't be ended still runs, which refuses every order (`launch.Guarded`, which first has recovery settle a row it had put off), and `internal/later/` holds what recovery does only once every row was looked at, and what recovery or a run couldn't read or write yet; `drain.go` turns a run's events into commands and stamps the catalog when it succeeded.
>>>>>>> 0bde1c23

What serves one repository lies with it: `arrow/keep_usage.go` measures an arrow's folder after a run that changed it, `arrow/preinstalled_probe.go` asks the wizard whether an arrow is already installed, `arrow/removal.go` takes a row away and first writes the removal of its folder down, `arrow/keepfolder/` records, at every start and before anything can delete a folder, the folders an earlier layout put inside one another, and finishes the removals an earlier run left, `graph/keep_edge.go` writes the dependency edges of every row from the catalog at each start, `runtime/refresh/` refreshes a row's manifest before a run, and the version an arrow is being switched to, and `recommendation/config_from.go` turns the shelf settings into what that repository takes. Beside the container, `repositories/lookup.go` holds the catalog questions other repositories ask and `arrow_options.go` what the arrow repository gets of the wizard and the runtime. Whether a command lost a write race and can be sent again is `sqlite.IsLostRace` of the event store.

<<<<<<< HEAD
Outside the repositories, in `engine/manifold`, `internal/parser/` turns manifest bytes into arrows and collections, `internal/draft/` tells whether a draft was built from another release than the ref asked, and gives the error for it, and `internal/published/` answers what a repository has released; `translator/arrow/v0/internal/` splits target selection into `basechain/`, `osmatch/` and `steplist/`. In `engine/wizard`, `internal/runner/` runs the steps of an execution, `internal/probe/` those of a probe and `internal/stopping/` those of a stop; `admission.go` says which runs end with Core, and `Attach` in `wizard.go` follows a program this wizard didn't start. In `internal/runtime/internal/`, `process/` is what a step started, `program/` everybody who belongs to it (`Look` reads anew, `Left`, `Rest` and `Present` answer from the last look), `browser/` the person's default browser, `command/` the words of a command that launch something, `proclist/` and `job/` what the system says about processes. In `engine/transcript`, `internal/archive/` says which run is the newest and when a run's files go, `internal/recording/` holds the two halves of one run and who may still print into it, `internal/reading/` follows it, `internal/note/` writes the small files beside them, and `internal/filename/` turns a name into one every system can hold.
=======
Outside the repositories: `app/internal/legacydevice/` opens the device database of an earlier release and sets it aside once it is copied, and `app/internal/readmodel/` closes the read-model databases. In `engine/manifold`, `internal/parser/` turns manifest bytes into arrows and collections, `internal/draft/` tells whether a draft was built from another release than the ref asked, and gives the error for it, and `internal/published/` answers what a repository has released; `ruleset/arrow/internal/extensionrule/` holds the rules about `extends:` and `extensions:`; `translator/arrow/v0/internal/` splits target selection into `basechain/`, `osmatch/` and `steplist/`. In `engine/wizard`, `internal/runner/` runs the steps of an execution, `internal/probe/` those of a probe and `internal/stopping/` those of a stop; `admission.go` says which runs end with Core, and `Attach` in `wizard.go` follows a program this wizard didn't start. In `internal/runtime/internal/`, `process/` is what a step started, `program/` everybody who belongs to it (`Look` reads anew, `Left`, `Rest` and `Present` answer from the last look), `browser/` the person's default browser, `command/` the words of a command that launch something, `proclist/` and `job/` what the system says about processes. In `engine/transcript`, `internal/archive/` says which run is the newest and when a run's files go, `internal/recording/` holds the two halves of one run and who may still print into it, `internal/reading/` follows it, `internal/note/` writes the small files beside them, and `internal/filename/` turns a name into one every system can hold.
>>>>>>> 0bde1c23

---

## 8. Go Coding Patterns

### 8.1 Error handling

- Always wrap: `fmt.Errorf("operation: %w", err)`
- Sentinel errors in `app/errors/errors.go` — check with `errors.Is`
- `isNotFound(err)` helper in repository files compares Asynx not-found by message string
- Never return bare errors from upper layers

### 8.2 Naming conventions

| Element | Pattern | Example |
|---------|---------|---------|
| Exported type | PascalCase | `ArrowState`, `TargetLifecycle` |
| Unexported struct | camelCase | `arrowUsecase`, `runtimeRepo` |
| Interface | PascalCase, no I/suffix | `ArrowUsecase`, `WebSocketHub` |
| Domain constants | descriptive PascalCase | `ArrowStateReady`, `MethodInstall` |
| Test functions | `TestType_Method_Desc` | `TestArrowState_IsActive_Running` |
| Package aliases | short camelCase | `apperrors`, `apphub`, `domainRuntime` |

### 8.3 Package aliasing

When two packages would collide on the last path segment or when the last segment is generic, alias to a short camelCase name. Common aliases: `apperrors`, `apphub`, `domainRuntime`, `domainStep`, `repoarrow`, `wizardPkg`.

### 8.4 Context propagation

`context.Context` is always the first parameter of every function that does I/O. Never store context in structs.

### 8.5 Struct construction

- Constructor: `func New(...) (*T, error)` — return nil + error on failure
- No global state mutated after process start
- Small structs: direct literal `return &Foo{field: val}`

### 8.6 Method receivers

- Pointer receiver `*T` when method mutates state or returns errors from struct fields
- Value receiver for pure computations on value types

### 8.7 JSON + YAML tags

All domain structs that cross a serialization boundary need both `yaml` and `json` tags on every field. Steps and other polymorphic types use a private `wire` struct inside `MarshalJSON`/`UnmarshalJSON` to control field naming.

### 8.8 Early returns

Prefer guard clauses over nested ifs. Validate inputs at the top, return errors early, happy path at the bottom.

---

## 9. Test Patterns

### 9.1 Test file naming and package

`<filename>_test.go` in the same directory. Domain tests: same package. API/integration tests: external package (`package foo_test`).

### 9.2 Test function naming

`TestType_Method_Description` — describes the subject, operation, and expected outcome. Examples: `TestArrowState_IsActive_RunningReturnsTrue`, `TestNamespace_Validate_EmptyReturnsError`.

### 9.3 Table-driven tests

Preferred for functions with multiple input/output cases. Variable named `testCases`, type `[]struct{ name string; ... }`. Each case has a `name` string, inputs, expected outputs. Inner `t.Run(tc.name, ...)`. Use `require` for fatal assertions (test can't proceed), `assert` for non-fatal.

### 9.4 Stubs and mocks

Simple struct implementations of interfaces — either inline in the test file or in a `mocks/` subdirectory. The project does NOT use mock-generation tools (mockery, etc.). Write stubs by hand.

### 9.5 TestMain for setup

API/Gin tests use `TestMain` to call `gin.SetMode(gin.TestMode)` before running.

### 9.6 Coverage requirement

**Every new implementation must have ≥ 95% unit test coverage.** Test all branches, all error paths, all state transitions, all edge cases (empty input, nil pointers, boundary values). CI gate is 90% total; per-implementation target is 95%.

---

## 10. Engine Interfaces

Each engine is an interface received through DI. Read the interface definitions in their respective packages for current method signatures. Summary of responsibilities:

| Engine | Package | What it does |
|--------|---------|-------------|
| `Manifold` | `engine/manifold` | Fetch + parse + compile arrow/collection manifests from namespaces |
| `Vault` | `engine/vault` | Cache manifests to disk; manage workdirs; TTL sweep |
| `Wizard` | `engine/wizard` | Spawn and supervise processes for lifecycle steps; expose an arrow's `expose` entries on the OS (CLI commands, desktop entries) as part of its `_install`/`_update`/`_uninstall` runs; report and set up `PATH` |
| `DepTree` | `engine/deptree` | Topological sort of dependency graphs |
| `Netbridge` | `engine/netbridge` | Reserve port numbers for arrows, and open them on the router while a run needs them (see `docs/spec/netbridge.md`) |
| `Transcript` | `engine/transcript` | Keep what a run prints, up to `output.max_bytes`, read and follow it; the files of a run stay while a program noted with `NoteWriters` still prints into them |
| `Surface` | `engine/surface` | Provision the unix socket an arrow serves its interface on, probe readiness, and build the handlers behind `/v0/ui/:ns/*path` (see `docs/spec/surface.md`) |

---

## 11. Manifest Schema (arrow@v0)

The manifest format is described in `docs/` and embedded in the binary via `metadata.yaml`. The top-level keys are `metadata`, `variables`, `netbridge`, `extends`, `extensions`, and `targets`. Each target key is an OS string (`linux/amd64`, etc.) and contains `requirements`, `tools`, `services`, `exports`, `lifecycle`, and optional `methods`. Check `docs/` for the authoritative schema — it evolves with new manifest versions.

---

## 12. Key Flows

These describe the general call chain for major operations. Read the actual code for current details.

### Add arrow (POST /v0/arrow/:ns)

Handler validates namespace → ArrowUsecase.Add → arrow repository adds: reads a ref snapshot, classifies the selector (refless → default channel), fetches the manifest at the target commit via manifold — or reuses the vault copy recorded for that exact ref and commit, such as discovery's Fletcher build filed at its release tag, so a discovered arrow is never drafted again — caches it to vault under the identity, sends `AddArrow` (selector kind + `Resolved`) → the single arrow-topic subscriber runs the callbacks (dependency graph sync), writes the read model, then broadcasts to WS clients.

### Adopt installed arrow (POST /v0/arrow/:ns/adopt)

Handler validates namespace + `{"resolved_ref"}` → ArrowUsecase.AdoptInstalled → arrow repository `AdoptInstalled`: store `ResolveAdoption` settles the identity as Add does, admits the ref against a fresh snapshot (`manifold.Admit`: 404 unknown, 400 outside the selector), fetches the manifest at its commit → existing `Adopt` (create / advance in place / no-op); runtime untouched.

### Install arrow (POST /v0/runtime/:ns/install)

RuntimeUsecase.Install → lifecycle.Install: an absent row with a release ahead is re-checked and advanced to the freshest target → an extension is linked to the installed version of its parent that accepts it → `Runtime.Prepare` answers whether it could start → the arrow is marked as asked for → `DownloadQueue.Enqueue`, answered 202 with the job. The job runner takes it: `Runtime.Fetch` for each missing dependency and for the arrow, into the holding folder → `Advance(installing)` → catalogue every dep that has no row yet (`AddDependency`, deps named by their declared selector, in topological order) → for each dep: begin install, wait for completion → begin install on target arrow → reaction starts wizard → wizard spawns process → step advance/PID events flow back → end execution event → arrow marked installed → `DownloadQueue.Finish`.

### Update arrow (advance)

`PATCH /v0/arrow/:ns` → ArrowUsecase.Update → lifecycle.Recheck: re-resolve against a fresh snapshot, record `Available`; advance in place only if nothing is installed. `POST /v0/runtime/:ns/update` → RuntimeUsecase.Update → lifecycle.Update: re-resolve + record `Available` (nothing ahead → no-op, answered 200 instead of 202, no runtime events) → `FetchTarget` (reads the target manifest, the row untouched) → `Prepare` (refuse a missing value or a port number that can't be had) → `DownloadQueue.Enqueue`, 202 with the job. The app runs while its files download. Then the job opens a per-row bracket: `FetchTarget` and `Prepare` once more → stop if running → wait until the router closed the ports → mark what the target drops → `StageTarget` (`RefreshManifest`) → install what it gained → `BeginUpdate` (target's `update:` steps). On `runtime.ended`: re-resolve, and only if the target ref still stands at the target commit, `Advance` + clear the runtime badge + let go of what was marked; otherwise stamp nothing and put the installed manifest back, which ends the marks. quiver.core's own row settles like any other (its update ends by handing over to `quiver self-update`, §2); a rolled-back swap is corrected by the old build adopting itself on boot.

### Switch arrow (POST /v0/arrow/:ns/switch)

Handler → ArrowUsecase.Switch → lifecycle.Switch: `FetchVersion` settles the new name and reads its manifest → admission (running, busy, another arrow needs this version, the name is taken, `Prepare`) → `DownloadQueue.Enqueue`, 202 with the job. The job holds both names, asks admission again, installs what the new version adds, runs its `update:` (or `install:`) steps under the old name, then moves: `Rehome`, `Reassign`, `RenameOutput`, `Inherit`, `Retarget` and `Remove`, `Retire`. While the arrow's app is open nothing is moved: the job waits for its end and the old name is free meanwhile. That the steps ended well is on the job (`Stepped`), and from then on it only goes forward. Each move does nothing when it is done, so a job that Core's end cut off starts again from the first. A move that can never succeed takes the others back and ends the job; `DELETE /v0/download/:job` ends a switch whose steps run. The order and the crash table are in `docs/spec/usecases.md` §8.2.

### Runtime reaction flow

The runtime repository subscribes to `runtime.begun.*`. On receipt: starts wizard, drains WizardEvent channel in a goroutine, translates events to Asynx commands (StepAdvanced, RecordPID, EndExecution) and notes with the transcript who prints into the run (`pid` and `left` events). On successful install: calls arrow.MarkInstalled. An `_install` or `_update` run that fails on a checksum mismatch (`wizard.ErrChecksumMismatch` on its `step.failed` event) gets exactly one retry from the same drain goroutine: the manifest of the release the run builds (the row's `Resolved` for an install, the target the update began toward, `Lifecycle.UpdateTarget`, remembered for every row including quiver.core's own, for an update) is fetched again at its commit and staged on the row (`refresh.ManifestRefresh` → `arrow.RefreshToTarget`; while an arrow is switched, `Lifecycle.RefreshSwitch` reads the new version again and the row stays as it is), the steps are re-assembled with the answers the run was given, and `RestartExecution` swaps them into the running execution before `wizard.Start` runs them again. An identical re-assembled run, a failed refresh or any other failure is not retried.

### WebSocket broadcast

Any Asynx projection fires a hub broadcast → Hub fans out to all Subscribers (one per API version's WS handler) → each subscriber writes to connected clients filtered by namespace glob + query params.

---

## 13. File Naming and Package Layout

- One Asynx command per file in `commands/` (e.g., `add.go`, `begin_install.go`)
- Subdirectory `internal/` inside each repository hides implementation details
- Mock interfaces in `mocks/mocks.go` (single file, multiple stubs)
- API DTOs in packages by subject, `api/v0/dto/<subject>/<name>.go`: `disk`, `download`, `extension`, `method`, `output`, `platform`, `switching`. A type doesn't repeat its package's name (`method.DTO`, `platform.InferenceDTO`). The older ones are in `api/v0/dto/<name>.go`, and that folder doesn't grow
- An example of each body and live message of the Atlantis contract in `api/v0/dto/testdata/contract/`; each DTO's test compares with its example through `tests/contractexample`, and `UPDATE_CONTRACT_EXAMPLES=1 go test ./internal/api/...` writes them again
- Handler files: `endpoints/<resource>/handlers/handlers.go`
- Routes file: `endpoints/<resource>/routes.go`

---

## 14. Dependencies (key ones)

| Package | Version | Purpose |
|---------|---------|---------|
| `github.com/char2cs/asynx` | v1.1.x | Event sourcing kernel |
| `github.com/gin-gonic/gin` | v1.12.x | HTTP framework |
| `github.com/glebarez/sqlite` | v1.11.x | SQLite (CGo-free) |
| `github.com/gorilla/websocket` | v1.5.x | WebSocket |
| `github.com/stretchr/testify` | v1.11.x | `assert` + `require` |
| `github.com/spf13/cobra` | v1.10.x | CLI |
| `github.com/google/uuid` | v1.6.x | UUIDs |
| `gopkg.in/yaml.v3` | v3.0.x | YAML parsing |
| `gorm.io/gorm` | v1.31.x | ORM for read models |

Read `go.mod` for current versions.

---

## 15. When to Use What — Component Reference

### 15.1 Logging — `log/slog`

`logger.Init` is called once at process start (`core.New` passes it a `logring` wrapper so the console can replay records). After that, call `slog` directly — no wrapper. Always use `*Context` variants (`slog.InfoContext`, `slog.WarnContext`, `slog.ErrorContext`) so logs carry the request trace. Key-value pairs as positional args after the message string (`"ns", ns, "err", err`). Only log in background goroutines and fire-and-forget callbacks where the error cannot be returned. Never log in domain types, commands, or `EmitEvent`.

**Do NOT:** create a custom logger struct, use `fmt.Println` / `log.Printf`, use third-party logging libraries.

### 15.2 Config — `internal/core/config`

Call `config.GetAPI()`, `config.GetManifold()`, `config.GetVault()`, `config.GetLogger()`, `config.GetNetbridge()`, `config.GetArrows()` at construction time. The package uses `sync.Once` — first call reads `default.yaml` (embedded) overlaid with `~/.quiver/config.yaml`. Store the resolved value in the struct; don't call `config.GetXxx()` in hot paths.

**Do NOT:** read `~/.quiver/config.yaml` manually, use `os.Getenv` for Quiver-specific config, pass config structs through layers.

### 15.3 Paths — `internal/core/paths`

Call `paths.Events()`, `paths.Store()`, `paths.Namespaces()`, `paths.Downloads()`, `paths.Logs()` to get directories. Each call runs `os.MkdirAll` with a per-path mutex (safe for concurrent first-time creation). Test-safe variants `paths.EventsAt(homeDir)`, `paths.StoreAt(homeDir)` etc. accept a temp dir.

**Do NOT:** string-concatenate `~/.quiver/...` paths manually, call `os.MkdirAll` directly.

### 15.4 Product identity + platform metadata — `internal/core/metadata`

`metadata.GetVersion()`, `metadata.GetVersionCodename()`, `metadata.GetPlatforms()` (raw URL templates per git host), `metadata.GetVaultPath()`. Platform base URLs for GitHub, GitLab etc. come from `metadata.GetPlatforms()` — never hardcode `raw.githubusercontent.com` or similar.

**Do NOT:** hardcode git platform raw-file URLs.

quiver.core's own self-manifest follows the same "embed once, expose via a
`Get`-style accessor" convention: `internal/core/selfmanifest.Raw()`
returns `ARROW.md`'s embedded bytes (see "quiver.core's own self-manifest"
in §2).

### 15.5 File + HTTP I/O — `internal/core/fns`

Single API for local files and HTTP/HTTPS. `fns.Read`, `fns.Write`, `fns.Fetch`, `fns.Download`, `fns.DownloadStream`, `fns.MkdirAll`, `fns.Remove`, `fns.Copy`, `fns.Rename`, `fns.List`, `fns.Resume` (a download that continues a partial file), `fns.Size` (how big a file is, without reading it), `fns.Footprint` (what a folder takes), `fns.Entries` (what lies in a folder; a file in its place is an error, never "not there", also on Windows). Strategy dispatches automatically — file path → local strategy, `http://`/`https://` → remote strategy.

**Do NOT:** use `os.ReadFile`, `os.WriteFile`, or `http.Get` directly.

### 15.6 Manifest resolution — `engine/manifold`

<<<<<<< HEAD
Injected via DI. Use `manifold.ResolveArrow(ctx, ns)` for the full fetch+parse+compile+validate pipeline (`ResolveArrowAtCommit` to read it at a commit), for what a person named; what nobody named goes through `ResolveFoundArrow`, which never clones. Use `manifold.ResolveCollection(ctx, ns)` for collections. Use `manifold.ParseArrow(data)` for raw bytes. Use `Snapshot` / `FreshSnapshot` for a repository's refs, and the package's pure functions over a snapshot (`ClassifySelector`, `Target`, `Drift`, `ChannelsOf`, `DefaultChannel`) for version decisions. Read the interface in `internal/engine/manifold/` for current method signatures.
=======
Injected via DI. Use `manifold.ResolveArrow(ctx, ns)` for the full fetch+parse+compile+validate pipeline (`ResolveArrowAtCommit` to read it at a commit). Use `manifold.ResolveCollection(ctx, ns)` for collections. Use `manifold.ParseArrow(data)` for raw bytes. Use `Snapshot` / `FreshSnapshot` for a repository's refs, and the package's pure functions over a snapshot (`ClassifySelector`, `Target`, `Releases`, `Drift`, `ChannelsOf`, `DefaultChannel`) for version decisions. Read the interface in `internal/engine/manifold/` for current method signatures.
>>>>>>> 0bde1c23

**Fletcher** (`engine/manifold/fletcher`) is manifold's subengine that synthesizes an `arrow@v0` manifest from a repository's release assets when it ships no `ARROW.md`/`arrow.yaml`. Its root is only the public API — `fletcher.go` (`Fletcher.Recover`, `Releases` — the struct of release-question functions manifold fills: `Channels` with its own `ListChannels`, `LatestStable` and `DefaultBranch` from `manifold/internal/published`, `New`) and `errors.go` (`NotFletchableError`, reasons, `ErrNotFletchable`); the implementation lives in `fletcher/internal/{fallback,gather,confidence,picker,readme,forge,media,models}` (`fallback` holds the trigger, ref/tag policy and error mapping). Manifold builds it itself with `manifold.WithFletcher(enabled)` from its own host lookup and fetch timeout; `engine/container.go` passes only `config.manifold.fletcher.enabled` (default `false`). It runs only inside `ResolveArrow`, only on `resolver.ErrManifestNotFound` (every fetcher definitively reported absence — never on a transport or rate-limit error). Its output is manifest bytes that go through the normal pipeline; origin and confidence travel as `metadata.generator`, as data exposed for debugging — no code outside Fletcher branches on them. Fletcher refuses a low-confidence build itself (not fletchable, reason `low_confidence`), and every not-fletchable outcome leaves `ResolveArrow` as `resolver.ErrManifestNotFound` — to the app layer, exactly a repository without a manifest. There is one Fletcher build: search results, details and adds all come from it and are cached by Vault like any other manifest — the arrow store's resolver reads the vault first, else calls `ResolveArrow` and `PutArrow`s the result; discovery calls `ResolveFoundArrow` at the default branch the search response named, then `PutArrow`s it. `Recover` also returns the ref it drafted from and `ResolveArrow` stamps it on the arrow's `Namespace` when it differs from the ref asked; discovery files an arrow under that ref (a release tag, not the default branch it asked for), which is the ref details, add and install resolve to, so none of them builds a discovered arrow again. See `docs/spec/manifold.md` §4.1.

**Versioning** (`engine/manifold/versioning`) is manifold's subengine for ref snapshots, selectors, drift and admission, with the same thin root as Fletcher — `versioning.go` + `errors.go` over `versioning/internal/{snapshot,selector,drift,admit}` — built by manifold, which only delegates to it (`manifold.Drift`, `ClassifySelector`, `Snapshot`, … are re-exports), and importing neither the manifold root nor Fletcher. See `docs/spec/manifold.md` §2.1.

**Do NOT:** fetch manifests via `fns` directly, parse YAML manifest structs manually, call Fletcher directly from the app layer, build a Fletcher anywhere but inside manifold (the engine container and `tests/kit` pass only the enabled flag and a host lookup) or import `fletcher/internal/...` from outside the fletcher tree, make any metered API request from Fletcher (the description comes from the repo page's Open Graph tags, the icon from raw files and the unmetered owner avatar) — everything it fetches is an unmetered page or raw file named by `hosts.Host` (GitLab's anonymous public REST API, 500/min, is allowed inside the GitLab provider), hardcode a host's raw/blob/page/API URLs in Fletcher — use `hosts.Host.RawFileURL`, `BlobFileURL`, `RepoPageURL` and `OwnerAvatarURL`, parse README images for media (the icon is probed from a table of raw-file paths, then the unmetered `OwnerAvatarURL`), parse a repo page with host-specific rules — Fletcher reads its Open Graph tags generically.

### 15.7 Manifest cache + workdirs — `engine/vault`

Injected via DI. Use vault to: store resolved manifests, retrieve cached manifests, allocate workdirs for executions, give a workdir to another version of its arrow (`Rehome`; `MovedFolders` lists those that were given), delete workdirs after uninstall, list cached versions. Never build a workdir path from a namespace: `folders.json` may give the row another folder (`docs/spec/vault.md` §7.1). `internal/engine/vault/internal/folderrecord/` reads and replaces that file. Never delete a folder under `namespacesPath` anywhere but in `remove_folder.go`: it asks whether another row could own it (§7.4). `order_removal.go` writes a removal down before the catalog forgets the row, and `internal/claim/` leaves what one could. `internal/index/` is the searchable index of what was cached. `vault.Start(ctx)` must be called (done by `engine.Container.Start`). Read the interface in `internal/engine/vault/` for current method signatures.

**Do NOT:** write files to `~/.quiver/vault/` directly, create workdirs manually.

### 15.8 Running steps — `engine/wizard`

Injected via DI. Call `Start` from inside the `runtime` repository's reaction goroutine ONLY — never from usecases or handlers; the one usecase that holds the wizard is `PathUsecase`, and only for `PathStatus`/`SetupPath`. `wizard.Start(ctx, RunRequest)` returns a channel of WizardEvents. Drain the channel: step progress → AdvanceStep command, PID → RecordPID command, `left` (who goes on when a program is over) → the transcript's note, `unended` (a program that outlived its kill) → RecordUnended command, outcome → EndExecution command. Read `internal/engine/wizard/` for current types.

`wizard.Fetch(ctx, RunRequest, report)` downloads the files of a run before it starts, and `wizard.FetchSize` asks how big they are. The runtime repository calls both.

**Do NOT:** call wizard lifecycle methods from usecases, check process state via `os.FindProcess`.

### 15.9 Dependency graph — `app/repositories/graph`

<<<<<<< HEAD
From usecases, always use the app-layer `graph.Graph` (not `engine/deptree` directly). Methods: `Resolve(ctx, ns)` for topological order, `GetDependents(ctx, ns)` for who needs this version, `GetVersionDependents(ctx, ns)` for who names it, `DiffDeps(current, next)` by full name, `Declared(arrow)` for the rows a manifest names on this platform. Always ask with the row's version: a bare name answers for every version (`docs/spec/usecases.md` §2.4). Read the interface in `internal/app/repositories/graph/`.
=======
From usecases, always use the app-layer `graph.Graph` (not `engine/deptree` directly). Methods: `Resolve(ctx, ns)` for topological order, `HasDependents(ctx, ns, exclude)`, `GetDependents(ctx, ns)`, `DiffDeps(current, next)`, and beside the dependencies the link of an extension to the row it is installed in: `LinkExtension`, `UnlinkExtension`, `ExtensionsOf`, `ParentOf`. Read the interface in `internal/app/repositories/graph/`.
>>>>>>> 0bde1c23

**Do NOT:** call `deptree.DepTree` directly from usecases, implement your own topological sort.

### 15.10 Port allocation — `engine/netbridge`

Called only by the runtime repository: the variable assembler reserves the ports a method uses (`Reserve`, `Ports`), and `runtime/internal/exposure` opens and closes them as runs begin and end (`Expose`), with the ports `runtime/internal/openport` names for a run. Which ports a method uses is `methodports.MethodPorts`, the one answer for reserving, opening and consent. New features needing ports should declare them as `netbridge` entries in the manifest.

**Do NOT:** open or close a port anywhere else, wait for a router while an arrow starts or while a lock is held, tell a run another number than the one it holds, decide which ports a method uses a second time, reach a real router from a test (`internal/mocks.Netbridge`, or `WithStrategies` fakes inside the engine).

### 15.11 OS exposure + PATH — inside `engine/wizard`

Exposing an arrow's `expose` entries is a side effect of running its lifecycle, so it lives in the wizard (`engine/wizard/internal/shelf`, bridged by `internal/step/expose`). `wizard.Plan` (applied by the runtime repository's `plannedAssembler`, in `runtime/internal/assembler/planned.go`, to every assembled run, so the steps are recorded like any other) appends one synthetic, never-fatal `expose` step per entry to `_install`/`_update` and prepends one `unexpose` step to `_uninstall`; the wizard applies a run's `expose` steps in one pass after the lifecycle steps and reports each entry as its own step result (a refusal fails its step, never the run; an `auto` entry that resolves to nothing completes its step with an additive optional `note` — `nothing exposed: <reason>` — and an info log, since one of a `cli`/`desktop` pair being absent is normal), and `unexpose` removes only the entries pointing into that run's workdir (plus same-namespace entries whose workdir is gone). A run with a `yield` step sets an arrow's entries aside in its own workdir, one with a `regain` step puts them back (`shelf/internal/yielding`). Non-fatal step failures (an `expose` refusal, an `unexpose` failure) are logged with `slog` and never fail the run; an uninstall stays non-fatal. `auto` discovery (`shelf/internal/discover`) scans the workdir skipping helper files (`chrome-sandbox`, crashpad handlers, shared libraries) and helper directories (`node_modules`, `resources`, `lib`, `lib64`, `locales`); a desktop `auto` entry on Windows/Linux falls back to the sole executable when none matches by name (named from the entry's `name`; several unmatched keep the skip), and a `.app` is also found one wrapper directory deep (bundles stay opaque).

The shelf root (`shelf.go`) only orchestrates; each OS is a strategy composed once in `shelf/internal/platform` (`ForOS`, the shelf's only GOOS switch; `darwin.go`/`linux.go`/`windows.go` are plain, untagged compositions, so every OS is unit-tested everywhere): a CLI and a desktop `models.Exposer` (`Find` for `auto`, `Place`, `Remove`), a `models.PathManager` and a name rule. macOS/Linux: CLI = symlink in `~/.quiver/bin` (`cli/symlink.go`, ad-hoc `codesign` on darwin/arm64 only); desktop = `.app` moved to Applications (`desktop/bundle`) / `.desktop` file (`desktop/xdg`); `PATH` = shell rc block (`pathenv/rc.go`). Windows: CLI = the folder of the entry's `.exe` appended to the user `Path` (`HKCU\Environment\Path`, winget-style; `cli/pathdir.go`), so the command is the executable's own name; desktop = Start Menu `.lnk` written and read by a pure-Go [MS-SHLLINK] codec (`desktop/lnk/shelllink.go`); `PATH` = the same user `Path`; names Windows cannot hold (reserved device names, trailing `.`/space) are refused. Every user-`Path` edit goes through one `userpath.Editor` (serialized, append-only, broadcasts `WM_SETTINGCHANGE`); only the registry and `user32` calls sit behind build tags (`userpath_windows.go`, like the darwin xattr in `ownership/xattr_darwin.go`). Ownership lives on each entry itself (symlink target, `.desktop` marker lines with namespace + workdir, `.lnk` description, bundle xattr, a user-`Path` entry lying inside the namespaces dir), so there is no store. `wizard.PathStatus`/`SetupPath` back `PathUsecase` (`/v0/system/path`). The app, usecase and API layers never see the shelf: no exposure types cross the wizard boundary. Tests build the wizard with `wizard.WithSandboxHome(t.TempDir())` (the engine container does this for `WithHomeDir`), which also swaps the user `Path` for a file in that home; the bin dir comes from `paths.Bin()` / `paths.BinAt(home)`.

**Do NOT:** import `wizard/internal/shelf` from outside the wizard, add exposure results to `Return`/DTOs (they are step results), place or remove entries outside a wizard run, overwrite or delete an entry Quiver does not own, branch on GOOS anywhere in the shelf but `platform.ForOS`, edit `PATH` except through `SetupPath` (explicit user action only) or a Windows CLI `expose`/`unexpose` step of the arrow's own run (append only, never prepend; remove only Quiver-owned entries), touch the real home, `/Applications`, registry or user `Path` from tests.

### 15.12 Arrow catalog — `app/repositories/arrow`

<<<<<<< HEAD
Injected into usecases. Methods include: `Get`, `Exists`, `List`, `GetDetail`, `ResolveManifest`, `ResolveFoundManifest` (for a member of a collection, never clones), `ResolveCatalogued`, `Add` (resolves the selector via manifold), `AddDependency`, `Adopt`, `AdoptInstalled` (declared installed state, admitted against the selector), `Remove`, `Retarget` (the row of another version, from a `models.Release`), `FetchVersion` (the manifest and the release of another version, nothing written), `RefetchVersion` (that manifest once more from the host), `GuardNames` (who is asked before a row is written), `ListRepository`, `ListRows` (every name, also of a row that can't be decoded), `CheckAvailable`, `TargetUnmoved`, `FetchTarget`, `StageTarget`, `RefreshToTarget`, `Advance`, `MarkInstalled` / `MarkUninstalled` / `MarkLastUsed`, `RecordApp` (whether an app was placed), `MeasureUsage` (counts the arrow's folder, stores nothing) / `RecordUsage` (counts and stores), `HoldBadgeWhile`, `CheckInstalledVersions`, `WatchVersions` / `StopWatchingVersions` (the periodic version check, `arrows.version_check_interval`, started by `app.Container.Start` and stopped first on shutdown), and event hooks (`OnArrowAdded`, `OnArrowUpdated`, `OnArrowRemoved`). Read the interface in `internal/app/repositories/arrow/arrow.go`.
=======
Injected into usecases. Methods include: `Get`, `Exists`, `List`, `GetDetail`, `ResolveManifest`, `ResolveCatalogued`, `Add` (resolves the selector via manifold), `AddDependency`, `Adopt`, `AdoptInstalled` (declared installed state, admitted against the selector), `Remove`, `CheckAvailable`, `TargetUnmoved`, `FetchTarget`, `StageTarget`, `RefreshToTarget`, `Advance`, `MarkInstalled` / `MarkUninstalled` / `MarkLastUsed`, `ParentVersions` and `HeldManifest` (what this computer has of an arrow, without asking a host), `NewestAccepted` (the newest release of an extension that fits), `MeasureUsage` (counts the arrow's folder, stores nothing) / `RecordUsage` (counts and stores), `HoldBadgeWhile`, `CheckInstalledVersions`, `WatchVersions` / `StopWatchingVersions` (the periodic version check, `arrows.version_check_interval`, started by `app.Container.Start` and stopped first on shutdown), and event hooks (`OnArrowAdded`, `OnArrowUpdated`, `OnArrowRemoved`). Read the interface in `internal/app/repositories/arrow/arrow.go`.
>>>>>>> 0bde1c23

**Do NOT:** call `asynx.Send` directly from usecases, read `domain.Arrow` from Asynx directly.

### 15.13 Runtime execution state — `app/repositories/runtime`

<<<<<<< HEAD
Injected into usecases. Methods include: `GetState`, `GetRuntime`, `Prepare` (whether an order could run: the arrow's state, its platform, the values and the port numbers a person gave; it reserves nothing and makes no folder), `Fetch`, `FetchSize`, `BeginInstall`, `BeginExecution`, `CheckExecution` (whether its run could be assembled, without beginning it), `BeginService` (the same start, recorded as made for another arrow), `AwaitStopped`, `SettlePorts` (waits, for a bounded time, until the router answered for the ports of an arrow), `ServiceRuns`, `Methods`, `BeginStop`, `BeginUninstall`, `BeginUpdate`, `MarkOutdated`, `SettleDepSync`, `Inherit` (the state of an arrow goes to the name it was switched to), `RenameOutput`, `EndRuns` (ends every run of a job and waits for them), `IsAtRest` / `AwaitRest` (whether anything of an arrow runs, and the wait for its end), `LeaveApps` (looks for opened apps once more and then leaves these arrows alone), `ListenEnded`, `ReconcileVersionBadge`, `ResumeRecovery` (settles the rows recovery had put off, at each wake of the job runner), `TakeNeeds` (what an uninstalled arrow needed is taken away), and event hooks. Read the interface in `internal/app/repositories/runtime/runtime.go`.
=======
Injected into usecases. Methods include: `GetState`, `GetRuntime`, `Prepare` (whether an order could run: the arrow's state, its platform, the values and the port numbers a person gave; it reserves nothing and makes no folder), `Fetch`, `FetchSize`, `BeginInstall`, `BeginExecution`, `CheckExecution` (whether its run could be assembled, without beginning it), `BeginService` (the same start, recorded as made for another arrow), `AwaitStopped`, `AwaitUninstalled`, `SettlePorts` (waits, for a bounded time, until the router answered for the ports of an arrow), `ServiceRuns`, `Methods`, `BeginStop`, `BeginUninstall`, `BeginUpdate`, `MarkOutdated`, `ListenEnded`, `ReconcileVersionBadge`, `ResumeRecovery` (settles the rows recovery had put off, at each wake of the job runner), `TakeNeeds` (what an uninstalled arrow needed is taken away), and event hooks. `runtime.NewNames` stands beside it: `YieldNames` / `RegainNames` (what an arrow exposes, while an update may take it over). Read the interface in `internal/app/repositories/runtime/runtime.go`.
>>>>>>> 0bde1c23

**Do NOT:** check process state via `os.FindProcess`, subscribe to Asynx topics for runtime events from usecases.

### 15.14 Runtime verbs + update bracket — `app/repositories/lifecycle`

<<<<<<< HEAD
Injected into usecases. Methods: `Install`, `Update` and `Switch` (all answer with a download job; a switch of a row nothing is installed from is done at once), `Uninstall`, `Remove`, `Dependents` (who keeps a version from leaving), `Execute`, `Stop`, `Reset`, `Recheck` (PATCH re-check / catalog advance), `Methods` (what an arrow can do, with the consent each needs), `StopUnneededServices`, `OnEndedLate` (a process the last Core left has ended: its arrow's job can be concluded), `Settling`, `HoldBadge`, `EnterName`, `UseName` and `EnterNeeds` (a request enters a name, uses it, or writes a row that names it, unless a switch holds it), `Drain`, `RetireLeft` (takes away what an update or a switch couldn't yet), `RecoverJobs`, `StartJobs`, `GoOnWithJobs` (finishes the renames and the switches an earlier run left, once the server listens), `CancelJob` (takes a job back, or ends the steps of a switch), `RefreshSwitch`, `Start` (subscribes its `runtime.ended` reaction; called by `repositories.New` through `wireLifecycle`). Read the interface in `internal/app/repositories/lifecycle/lifecycle.go`.
=======
Injected into usecases. Methods: `Install` and `Update` (both answer with a download job), `Uninstall` (an arrow's extensions first), `Execute`, `Stop`, `Reset`, `Recheck` (PATCH re-check / catalog advance), `Methods` (what an arrow can do, with the consent each needs), `StopUnneededServices`, `OnEndedLate` (a process the last Core left has ended: its arrow's job can be concluded), `Settling`, `HoldBadge`, `Drain`, `Start` (subscribes its `runtime.ended` reaction; called by `repositories.New` through `wireLifecycle`). Read the interface in `internal/app/repositories/lifecycle/lifecycle.go`.
>>>>>>> 0bde1c23

Services start with the arrow that needs them and stop when nothing running needs them; `internal/service/services.go` is the only place that starts or stops one.

**Do NOT:** start a service at install, update or switch, stop one a person started, orchestrate runtime verbs, take per-row locks or start goroutines in usecases; import the arrow, runtime, graph or download queue repository packages from `lifecycle` (declare the interface it needs in the `arrow.go`, `runtime.go`, `graph.go` or `queue.go` beside `lifecycle.go`).

### 15.15 WebSocket broadcasts — `app/hub`

Injected into repositories. Fire-and-forget. Four broadcast methods, each accepting a typed event wrapper. `CatalogUpserted` = add/update, `CatalogRemoved` = delete/unfollow. Registered in `repositories/hub_projections.go → RegisterHubProjections`.

**Do NOT:** write to WS connections directly from repositories or usecases, call broadcasts from usecases.

### 15.16 Error type → HTTP status and code — `api/libs/apierr`

`apperrors.Describe(err)` gives an app-layer error its stable code, sentence and detail, and `apierr.FailureOf(err)` adds the HTTP status. A code without a status in `apierr` is 500. Handlers reach it through `libs.WriteFailure` — don't hard-code status codes for an error that came from a usecase. Clients read the code, so a code never changes once released; the sentence may. Read `internal/app/errors/codes.go` for the codes and `internal/api/libs/apierr/mapper.go` for the statuses.

### 15.17 Summary table

| Task | Package |
|------|---------|
| Structured logging | `log/slog` (stdlib) |
| Read config values | `internal/core/config` |
| Resolve named directories | `internal/core/paths` |
| Product identity / platform URLs | `internal/core/metadata` |
| File + HTTP I/O | `internal/core/fns` |
| Parse + compile arrow manifest | `internal/engine/manifold` |
| Cache manifest / workdir | `internal/engine/vault` |
| Run lifecycle steps | `internal/engine/wizard` (runtime repo only) |
| Topological dep sort | `internal/app/repositories/graph` |
| Port allocation | `internal/engine/netbridge` (via assembler) |
| Whether an arrow accepts an extension | `internal/domain/extensionfit` |
| Synthesize a manifest for a repo without one | `internal/engine/manifold` (Fletcher, via `ResolveArrow`) |
| Expose entries / `PATH` setup | `internal/engine/wizard` (`expose`/`unexpose` steps from `wizard.Plan`, per-OS strategies in `shelf/internal/platform`; `PathStatus`/`SetupPath` from `PathUsecase` only) |
| Read/write arrow catalog | `internal/app/repositories/arrow` |
| Read/write runtime state | `internal/app/repositories/runtime` |
| Order, pause and stages of the download queue | `internal/app/repositories/downloadqueue` |
| Lost write race, can it be sent again | `sqlite.IsLostRace`, `internal/adapter/eventstore/sqlite` |
| Install/update/stop orchestration, carrying out download jobs, update bracket | `internal/app/repositories/lifecycle` |
| Broadcast to WS clients | `internal/app/hub` |
| Error type → code and sentence | `internal/app/errors` |
| Error code → HTTP status | `internal/api/libs/apierr` |

---

## 16. Code Style and Formatting

### 16.1 Formatters (mandatory, enforced by CI)

Two formatters run via `make fmt`:

1. **`gofumpt`** with `extra-rules: true` — stricter than `gofmt`. Enforces blank lines between top-level declarations, grouped blocks, removes unnecessary blank lines inside functions.
2. **`goimports`** with `local-prefixes: github.com/rabbytesoftware/quiver` — groups imports into three blocks: (1) stdlib, (2) third-party, (3) internal. **Never manually re-order imports.** Always run `make fmt`.

### 16.2 Linter rules (golangci-lint)

| Linter | What it enforces |
|--------|-----------------|
| `errcheck` | All error return values must be checked |
| `exhaustive` | Switch on named types must cover all values; `default` does NOT count |
| `funlen` | Max 100 lines / 50 statements per function |
| `gochecknoinits` | `init()` functions are banned |
| `gocyclo` | Cyclomatic complexity ≤ 15 |
| `gosec` | Security patterns (except G404) |
| `nestif` | Nested `if` complexity ≤ 2 |
| `revive/early-return` | Prefer early returns over deep nesting |
| `staticcheck` | Go static analysis |
| `unused` | No unexported unused symbols |
| `whitespace` | No unnecessary blank lines |

Test files are exempt from `funlen`, `gocyclo`, `errcheck`, `gosec`. A finding that is wrong for one file is excluded for that file and that check in `.golangci.yml`, never with `//nolint` or `#nosec`. `make security` runs gosec by itself, which doesn't read `.golangci.yml`, so a gosec finding is excluded in each of the two that report it: `.golangci.yml` for golangci-lint, and `GOSEC_EXCLUSIONS` in the Makefile for `make security`.

### 16.3 No `init()` functions

`gochecknoinits` bans `init()`. **Why:** `init()` creates hidden global state causing non-deterministic tests. Use constructors + functional options instead. Every component receives its config through `New(...)`.

### 16.4 No mutable package-level variables

Only allowed at package level: `errors.New(...)` sentinel errors, typed constants, compile-time interface checks (`var _ Interface = (*Impl)(nil)`). Never declare mutable state at package level — it causes test interference.

### 16.5 Functional options pattern

Used to make constructors testable without coupling to the process environment. Pattern: `type Option func(*opts)` + `func WithHomeDir(dir string) Option`. Allows tests to pass a temp dir: `engine.New(ctx, engine.WithHomeDir(t.TempDir()))`. Every layer has its own `Option` type.

### 16.6 Comment style

- No comments in new or moved code: no doc comments, no inline comments, no TODO/FIXME, no commented-out code. This holds for Go, YAML and SQL. If something needs an explanation, it gets a better name or a function of its own.
- Reasons and contracts are written in `docs/spec`.
- Lines a machine reads stay: `//go:build`, `//go:embed`, `//go:generate`, `// Output:` in an example test, the C lines above `import "C"`, and every `// @…` line the API docs are generated from. The sentence above those `// @…` lines isn't written. Generated files stay as the tool writes them.
- Code that moves, and a function that changes, loses its comments. What one of them explains and the code can't say goes to the document about it in the same pull request. Comments on code a change doesn't touch stay.
- English only. No Spanish in source files.

### 16.7 Function length

Hard limits: 100 lines / 50 statements. When over the limit, extract a private helper.

### 16.8 Switch exhaustiveness

`default-signifies-exhaustive: false` — a `default` case does NOT satisfy the `exhaustive` linter. Cover all cases explicitly.

### 16.9 Error message format

Lowercase first letter, no trailing period, colon-separated context chain: `"outer operation: inner call: leaf error"`. Wrap with `%w` to preserve the sentinel chain. Never expose internal types or stack traces in user-facing errors.

### 16.10 Asynx error mapping

Always map Asynx errors to app-layer sentinels before returning. `asynxModels.ErrValidation` and `ErrPipelineFailed` → `apperrors.ErrStateViolation`. Never let raw Asynx errors propagate to the API layer.

---

## 17. Makefile Commands

Run from `quiver.core/` root.

### Build

| Command | What it does |
|---------|-------------|
| `make build` | clean + deps + fmt + vet → binary at `bin/quiver` with CGO_ENABLED=0 and version/buildID ldflags |
| `make run` | `go run ./cmd/quiver daemon` — no binary |
| `make clean` | Delete `bin/` and `coverage/` |

### Dependencies

| Command | What it does |
|---------|-------------|
| `make deps` | `go mod download` + verify + tidy |
| `make setup` | `go mod download` + verify + create `bin/` |
| `make install-tools` | Install dev tools: golangci-lint, gofumpt, goimports, swag, asyncapi-cli |

### Quality

| Command | What it does |
|---------|-------------|
| `make fmt` | Run gofumpt then goimports. Run before every commit. |
| `make vet` | `go vet ./...` |
| `make lint` | `golangci-lint run ./...` |
| `make security` | Install + run gosec with the exclusions in `GOSEC_EXCLUSIONS`; CI runs it too |

### Testing

| Command | What it does |
|---------|-------------|
| `make test` | All unit tests with race detector |
| `make test-coverage` | Unit tests + write coverage.out + HTML report + per-function stdout |
| `make test-integration` | Integration tests (live system, slower) |
| `make test-all` | Both test and test-integration |
| `make test-docker` | Full suite in golang-alpine container (clean-room check) |
| `make bench` | Integration benchmarks with regression check vs baseline.json (1.25× threshold) |
| `make bench-update` | Regenerate benchmark baseline |

### Coverage helpers

| Command | What it does |
|---------|-------------|
| `make missing-tests` | List source files with no `_test.go` companion |
| `make coverage-files COVERAGE_BELOW=40` | List files with coverage below N% |
| `make coverage-funcs COVERAGE_BELOW=40` | Same, per-function granularity |

### Docs + CI

| Command | What it does |
|---------|-------------|
| `make build-docs` | Regenerate docs/swagger/ + validate asyncapi.yaml |
| `make pr-checks` | Full gate: validate-branch + clean + deps + fmt + vet + lint + security + build + build-docs + test-coverage + test-integration + bench |
| `make validate-branch` | Fail if branch name doesn't match convention |

### asdf + Go tools note

asdf sets `GOBIN` to a version-specific path that differs from `GOPATH/bin`. The Makefile uses `$(go env GOPATH)/bin`. If `make fmt` or `make build` fail with "No such file or directory" for gofumpt or goimports:

```bash
GOBIN=$(go env GOPATH)/bin make install-tools
```

This only affects the current Go version's packages directory. Re-run when switching Go versions.

---

## 18. Branch Naming and PR Process

### Branch naming

| Prefix | Use for | PR target |
|--------|---------|-----------|
| `feature/<name>` | New functionality | `develop` |
| `enhancement/<name>` | Improvement to existing | `develop` |
| `fix/<name>` | Bug fix | `develop` |
| `refactor/<name>` | Refactor, no behaviour change | `develop` |
| `hotfix/<name>` | Urgent production fix | `master` |
| `release/<name>` | Release cut | `develop` → `master` |
| `dependabot/<name>` | Automated dep bumps | `develop` |

**Format:** `kebab-case` — all lowercase, hyphens only. No camelCase, no underscores, no username prefix.

`make validate-branch` enforces this. CI adds two extra accepted prefixes not in the Makefile: `beta/<version>` (pre-release) and `backport/<name>` (backport).

### PR process

1. Run `make pr-checks` locally before opening the PR
2. Do NOT open as draft — CI skips draft PRs
3. Fill the PR template (Description, Type, Related Issues, Changes, Breaking Changes, Checklist)
4. CI pipeline: `validate-branch` → `code-quality` + `test-coverage` + `build` → `test-multi-platform`
5. **Coverage gate:** 90% total. **Format gate:** any `make fmt` diff fails CI. **Swagger gate:** any `make build-docs` diff fails CI.

---

## 19. Common Pitfalls

1. Never import a higher layer from a lower one. `domain` imports nothing internal.
2. Never bypass Asynx. State changes must go through commands → `asynx.Send()`.
3. Never put business logic in commands. `Validate` and `EmitEvent` are pure; I/O happens before `asynx.Send()`.
4. Don't use `asynx.Forget` for state transitions — only for permanent removal.
5. Don't create new sentinel errors in usecases/handlers — add to `app/errors/errors.go` only.
6. Always propagate `context.Context` cancellation. Check `ctx.Done()` in blocking selects.
7. Always validate that a namespace has a ref (`ns.Ref() == ""`) before operations that require a versioned namespace.
8. Both `yaml` and `json` tags required on all fields of types that cross serialization boundaries.
9. Test coverage ≥ 95% per new implementation. No exceptions.
10. Error messages: lowercase first letter, no trailing punctuation.
11. No `init()` functions.
12. No mutable package-level variables.
13. Map Asynx errors to app sentinels before returning.
14. Run `make fmt` before every commit. Run `make build-docs` before pushing if any handler or swagger annotation changed.
15. Never suppress a linter with `//nolint` or `#nosec`. Exclude the finding as §16.2 says.
16. Don't write comments, doc comments included (§16.6).
