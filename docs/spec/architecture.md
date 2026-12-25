# Quiver — Architecture Overview

## Purpose

This document is a living architectural map of the `quiver.core` repository. It describes how the codebase is organized today: which packages own what, how dependencies flow between layers, and how a request travels from the wire down to domain aggregates and back. It is descriptive, not prescriptive — when the code changes, this file changes with it.

For domain semantics, manifest schemas, and operational behaviour, follow the cross-references at the bottom of each section.

---

## 1. Layer Map

The codebase is organized into six layers under `internal/`, with one binary entry point — `cmd/quiver` — that wires them together. Each layer has a single, narrow responsibility and depends only on layers below it.

```mermaid
flowchart TD
    cmd["cmd/quiver<br/>cobra root + daemon"]
    internal["internal/internal.go<br/>DI container"]
    api["api/<br/>HTTP + WebSocket delivery"]
    app["app/<br/>orchestration: usecases + repositories + hub"]
    engine["engine/<br/>business engines: manifold, vault, wizard, transcript, deptree, netbridge, requirements"]
    adapter["adapter/<br/>event store + read-model store backends"]
    core["core/<br/>config, paths, metadata, logger, fns"]
    domain["domain/<br/>pure types and state machines"]

    cmd --> internal
    internal --> api
    internal --> app
    internal --> engine
    internal --> adapter
    api --> app
    app --> engine
    app --> adapter
    app --> domain
    engine --> adapter
    engine --> core
    engine --> domain
    adapter --> core
    adapter --> domain
    core --> domain
```

| Layer | Path | Responsibility |
|-------|------|---------------|
| `domain/` | `internal/domain/` | Pure types and state machines. No I/O, no imports from other internal packages. |
| `core/` | `internal/core/` | Process-wide singletons and primitives — config, embedded metadata, paths, logger, filesystem/HTTP I/O (`fns`). |
| `adapter/` | `internal/adapter/` | Pluggable storage backends. Event-store and read-model-store implementations (SQLite, in-memory). |
| `engine/` | `internal/engine/` | Stateful business engines. Each is independently constructible and exposes a narrow interface. No engine imports another. |
| `app/` | `internal/app/` | Orchestration. Owns Asynx aggregates, composes engines and adapters into usecases, owns the broadcast hub. |
| `api/` | `internal/api/` | Delivery. Maps HTTP and WebSocket frames to usecase calls and back to DTOs. Knows nothing about Asynx, commands, or domain projections. |

The dependency direction is enforced by the order of construction in `internal.New`: engines and adapters are built first, then app, then api versions are wired into the api container.

---

## 2. Engine Catalog

Engines are independent business components. The `engine.Container` holds one instance of each; the app layer composes them into orchestration flows.

| Engine | Owns | Spec |
|--------|------|------|
| `manifold` | Resolves remote namespaces — fetches raw manifests, translates, compiles per-OS targets, validates against the ruleset. | [manifold.md](manifold.md) |
| `vault` | Per-namespace workdir allocation and TTL-bounded manifest cache on disk. Sweeps stale entries. | [vault.md](vault.md) |
| `wizard` | Sequential step execution (run, fetch, extract, portable, signal, dependencies) with event emission and graceful shutdown; places and removes an arrow's `expose` entries on the OS as the `expose`/`unexpose` steps of its runs, and reports/sets up `PATH`. | [wizard.md](wizard.md), [runtime.md](runtime.md) |
| `transcript` | Keeps what each method of an arrow prints: its newest run, no bigger than `output.max_bytes`, and reads, follows, renames and removes it. Knows nothing about arrow states. | [below](#where-output-lives) |
| `deptree` | DFS topological sort over a transitive dependency graph with cycle detection. | [deptree.md](deptree.md) |
| `netbridge` | Asynx-backed dynamic port allocation with best-effort UPnP/NAT-PMP forwarding. | [netbridge.md](netbridge.md) |
| `requirements` | OS, CPU, memory, and disk validation against an arrow's declared requirement block. **TODO — package exists but is not wired into the engine container or any usecase yet.** | — |

Engines that need event sourcing (`netbridge`) hold their own private Asynx aggregate inside their `internal/` subtree. The other engines are stateless, save for what `vault` and `transcript` keep on disk.

### Where output lives

`~/.quiver/output/<encoded namespace>/<method>/`, one folder for each method. The files in it are named by the run they belong to:

| File | What it is |
|------|------------|
| `latest.json` | Which run is the newest one. It is written aside and renamed over the old one, so it is always whole |
| `<run>.log` | What the run printed last. The program itself writes to it, opened for appending |
| `<run>.old` | The older half. It is there, if empty, as soon as text was removed, so that alone says that the output is cut |
| `<run>.old-<count>-<place>` | The end of `<run>.log` from its byte `<place>` on, copied before the file is emptied |
| `<run>.tmp` | The beginning of such a copy |
| `<run>.json` | Who may still print into the run: the processes of its program, by number and birth |

When `<run>.log` holds half of `output.max_bytes` (10 MB by default), a new half begins, in one order: the end of it is copied to `<run>.tmp`, that is renamed to `<run>.old-<count>-<place>`, what was printed meanwhile is added, pass by pass until nothing new is there, but at most sixteen passes of half the limit each and one more when no more than that is left, the file is emptied, because the program goes on writing to the same one, and `<run>.old-<count>-<place>` is renamed to `<run>.old`. What is printed while the end is copied comes on top of the limit until the next half begins. Reading joins the older half and the file. Those who read wait only from the adding on.

The names tell a start how far Core came. A `<run>.tmp` is removed. When `<run>.log` ends before the end of a `<run>.old-<count>-<place>`, it was emptied, and that becomes the older half. When it doesn't, nobody can tell whether it was emptied and filled again since, so the file stays as it is and an empty older half says that the output is cut. That is so on the next tick at the latest, because such a file is always over its half. The count is one more than the highest that is there, and the place is where the copy begins in the file. Among several copies the one with the highest count is the newest, whatever the clock says, and any of them is newer than `<run>.old`: nothing gets that name as long as an earlier copy couldn't be removed. The newest is read under its own name until then.

When the end can't be copied, all of it stays and the next tick tries again: too many open files, or a scanner that holds the new file, pass. Only when a file has reached the whole limit and the tick before, with the file still over its half, failed too, it is emptied all the same, on a full disk for example. An empty `<run>.old-<count>-<place>` takes the place of the copy then, so that the output says that it is cut. When not even that can be made, or the file can't be emptied, everything stays: text is never removed without a sign of it, but for what is printed in the instant below.

On macOS and Linux a program can empty its output itself. It is its standard output and its standard error, and on Linux a script that writes to `/dev/stderr` or `/dev/stdout` opens the file anew, which empties it. On Windows a program can only add to what it was given, so there its output is emptied only by somebody who opens the file by its path. When the file is shorter than it was at the last look or the last read, the output is marked as cut and those who follow go on from its beginning. The places of the text before it stay what they were, so the older half still belongs to the steps that printed it. What was emptied before anybody looked isn't noticed: at the beginning, between two looks when the file has grown past its old length again, and while Core is away.

What fails on a tick is tried again on the next. A copy that can't be removed, or an older half that can't get its name, keeps no later trim from its work. A failure is logged once until a trim or a note has worked in between.

**A run owns its files.** A new run of the method gets files of its own and becomes the newest one. The files of the run before it are removed when its last reader is done, so somebody who still reads it reads it to its end, and Windows, which refuses to remove a file that is open, has nothing to refuse. What couldn't be removed is tried again with every tick, and a start of a method removes every run that `latest.json` doesn't name.

**A run whose program still prints stays until it stops.** A program that a step left behind, or a browser that is left alone, goes on writing to the file of its run. Unlinking that file wouldn't stop it, and on macOS and Linux it would fill the disk where nobody sees it. So the runtime repository notes the processes of a run with the engine as they become known (`NoteWriters`), and a run that was replaced or whose arrow was removed is only leaving while one of them still runs: every tick keeps it to `output.max_bytes`, and it is deleted once its last reader is done and its last writer has ended. The note is in the run's own `<run>.json`, so this goes on after a restart of Core too. It holds for a process that Core has noted: one that Core never saw, because whoever started it had ended before Core looked, for example, is in no note, and the files of the run then go as if nobody printed into them.

**A run is moved with its arrow.** Where the disk can, its files are linked under the new name before the old names go, so a program goes on writing into the same file. When Core ends in between, one run is under both names. The next start knows it by its file (`os.SameFile`), drops the name that has fewer of its files, and the move goes on from there, also while the program still writes (`recording/halfway.go`, `archive/halfway.go`).

What is printed between the last look at the file and its emptying is lost. When a program prints so fast that more than half the limit is left after the sixteenth pass, that rest is lost too, but Core knows of it: whoever follows is cut off without `ended` and connects again. Only a program that prints more than half the limit in one run can meet this. While Core is away nothing keeps the limit; it is kept again from the moment the run is followed.

`transcript.go` holds the interface, `internal/archive/` which run is the newest one and when a run's files go, `internal/recording/` the two halves of one run, `internal/reading/` following it, and `internal/note/` the small files beside them. Only the runtime repository holds the engine.

`manifold` decomposes internally into resolver (remote fetch), translator (YAML/markdown → typed model), compiler (OS target compilation), ruleset (validation), the ref lister behind ref snapshots, and two subengines with a thin public root each: `versioning` (the ref-snapshot cache and pure selector / channel / drift / admission functions over a snapshot) and `fletcher` (manifests synthesized from release assets). `wizard` decomposes into a runtime layer (starting processes, naming them, ending them), per-step-type handlers, and the shelf (OS entry placement and `PATH`), reached only through its `expose`/`unexpose` steps and `PathStatus`/`SetupPath`.

---

## 3. Application Layer

The app layer is where engines, adapters, and the read/write API meet. It is split into five sibling packages under `internal/app/`.

```mermaid
flowchart LR
    api["api layer"]
    usecases["usecases/<br/>Arrow / Runtime / Collection"]
    repositories["repositories/<br/>arrow / runtime / collection / downloadqueue / graph"]
    hub["hub/<br/>WebSocketHub fan-out"]
    models["models/<br/>views, DTOs, mappers"]
    appErrors["errors/<br/>shared sentinels"]
    engines["engines"]
    adapters["adapters"]

    api --> usecases
    api --> hub
    usecases --> repositories
    usecases --> models
    usecases --> appErrors
    repositories --> engines
    repositories --> adapters
    repositories --> hub
    repositories --> models
```

### 3.1 Usecases

`usecases/` exposes the public surface the api layer consumes. Each usecase — `ArrowUsecase`, `RuntimeUsecase`, `CollectionUsecase` and the rest — is the thin last bridge before the API: it validates its input, makes one repository call and maps the error. It holds no locks, starts no goroutines and subscribes to nothing. Workflows that span repositories live in `repositories/lifecycle` (§3.2).

### 3.2 Repositories

`repositories/` is the only place that owns Asynx aggregate handles. Five repositories sit side by side:

| Repository | Asynx aggregate | Backing store |
|------------|-----------------|---------------|
| `arrow` | `Asynx[domain.Arrow]` | event store (SQLite) + GORM read model |
| `runtime` | `Asynx[domainRuntime.ArrowRuntime]` | event store (SQLite); transient state recovered on Start |
| `collection` | `Asynx[domain.Collection]` | event store (SQLite) + dedicated read-model SQLite DB |
| `downloadqueue` | `Asynx[downloadjob.Queue]` | event store (SQLite, `downloads.db`); bytes in memory |
| `graph` | none — derived projection | dependency-edge SQLite table |

Each repository's `internal/` subtree holds its commands, upcasters, store schema, and reactions. The graph repository is special: it has no aggregate of its own — it subscribes to arrow events and rebuilds the dep-edge table as a projection.

`lifecycle` owns no aggregate either: it orchestrates the runtime verbs (installs with their dependencies, uninstalls, stops, executions) and the update bracket over the arrow, runtime, graph and download queue repositories, which it reaches only through the interfaces its `arrow.go`, `runtime.go`, `graph.go` and `queue.go` declare. Its `internal/` splits the per-row bracket (`bracket/`), the detached commits a shutdown drains (`commits/`), the settling of an ended update (`settle/`), the dependency work and cascades (`deps/`), the switch to another version and the names it holds (`retarget/`, `hold/`), the goroutine that carries out the download queue (`jobrunner/`) and the folders the files wait in (`holding/`). Installs and updates are split in two: planning answers what would run and changes nothing, and carrying out runs it once the files are here. The repositories container builds it, lets the arrow repository's version check ask it whether to hold a settling row's badge, and starts its `runtime.ended` reaction.

### 3.3 Hub

`hub/` defines the `WebSocketHub` interface and a `Subscriber`-fan-out implementation. Repositories register projections that broadcast arrow, runtime, and collection mutations. The api container registers each api-version's WS handler as a subscriber.

### 3.4 Models

`models/` holds app-layer view types and DTO definitions consumed by both usecases and tests. The `mappers/` subpackage converts between domain aggregates and DTOs without leaking domain mutability across the api boundary. `manifest/` is a manifest that was fetched and isn't staged yet, as the arrow and lifecycle repositories hand it to each other.

### 3.5 Errors

`errors/` defines the small sentinel set (`ErrNotFound`, `ErrAlreadyExists`, `ErrStateViolation`, `ErrDependentsExist`, `ErrInvalidNamespace`, `ErrInvalidManifest`, `ErrPlatformNotSupported`, `ErrMissingVariable`, `ErrMethodNotFound`, `ErrFetchFailed`) so usecases and repositories agree on error semantics.

For the per-method usecase contract see [usecases.md](usecases.md). For command names and event projections see [commands.md](commands.md).

---

## 4. Orchestration Story — Where Asynx Lives

Asynx is the event-sourcing kernel. These are the Asynx aggregates of a running daemon that the app layer and netbridge own:

| Aggregate | Owner | Stream |
|-----------|-------|--------|
| `Asynx[Arrow]` | `app/repositories/arrow` | `arrow.*` |
| `Asynx[ArrowRuntime]` | `app/repositories/runtime` | `runtime.*` |
| `Asynx[Collection]` | `app/repositories/collection` | `collection.*` |
| `Asynx[downloadjob.Queue]` | `app/repositories/downloadqueue` | `download.*` |
| `Asynx[PortAllocation]` | `engine/netbridge/internal` | `port.*` |

A user-facing mutation flows like this:

```mermaid
sequenceDiagram
    autonumber
    participant Client as HTTP client
    participant Handler as api/v0/.../handlers
    participant Usecase as app/usecases
    participant Repo as app/repositories/<aggregate>
    participant Asynx as Asynx[T]
    participant Engines as engines (manifold/vault/wizard)
    participant Hub as app/hub
    participant WS as api/v0/ws

    Client->>Handler: POST /v0/arrow/:ns
    Handler->>Usecase: Add(ctx, ns)
    Usecase->>Repo: Add(ctx, ns)
    Repo->>Engines: ResolveArrow / Vault.PutArrow
    Repo->>Asynx: Send(AddArrow command)
    Asynx-->>Repo: event projected → read model + reactions
    Repo->>Hub: BroadcastArrow(arrow)
    Hub->>WS: Subscriber.PushArrow(arrow)
    WS-->>Client: WebSocket frame (other connected clients)
    Repo-->>Usecase: nil
    Usecase-->>Handler: nil
    Handler-->>Client: 201 Created
```

Reactions inside the runtime repository drive the long-running work: when `BeginInstall` lands, an Asynx subscription kicks off the wizard execution in a background goroutine, emits `runtime.*` events as steps progress, and the goroutine completes with `runtime.ended` on success or failure. See [subscriptions.md](subscriptions.md) for the full subscription topology.

---

## 5. Delivery Story — HTTP + WebSocket

The api layer is versioned. The shared `api.Container` owns the Gin engine and the connection-fan-out hub. Each `api.Version` — `api/v0` is the only one mounted today — implements `Prefix() / Register() / WSHandler()` and is passed to `api.New` for mounting.

```mermaid
flowchart LR
    Gin["api.Container<br/>gin.Engine"]
    Hub["app/hub<br/>WebSocketHub"]
    V0["api/v0/Container"]
    Routes["api/v0/routes.go"]
    Endpoints["endpoints/{arrows,runtime,collections,health,system}"]
    WSV0["api/v0/ws<br/>handler + per-aggregate broadcasters"]
    WSCore["api/ws<br/>broadcaster + client + filter"]
    AppHub["Hub.Register(WSHandler())"]

    Gin --> Routes
    Routes --> Endpoints
    Endpoints --> V0
    V0 --> WSV0
    WSV0 --> WSCore
    Hub --> AppHub
    AppHub --> WSV0
```

REST and WebSocket on the same path are dispatched at route-time: `ws.Dispatch(rest, live)` in `internal/api/ws` checks the `Upgrade` header. Plain `GET /v0/arrow` returns JSON; `Upgrade: websocket` upgrades to a stream filtered by query parameters.

The `api/ws` package contains a generic `Broadcaster[T]` plus client and filter primitives reused across arrow, runtime, and collection streams. Each api version's WS handler holds one broadcaster per aggregate type and receives broadcasts via the `Subscriber` interface.

Middleware is shared across versions: a request logger, request timer, and panic recovery wrap every route. The Gorilla WebSocket upgrader allows all origins (v0 — no auth surface yet).

For the REST endpoint catalog see [http-api.md](http-api.md). For WebSocket framing and filtering rules see [websocket.md](websocket.md).

---

## 6. Domain Layer

`internal/domain/` holds the canonical types every other layer references:

| Group | Types |
|-------|-------|
| Identity | `Namespace`, `Method` |
| Aggregates | `Arrow` (with `ArrowMeta`, `ArrowState`, transitions), `Collection`, `CollectionArrow`, `CollectionArrowEntry` |
| Manifest fragments | `Variable`, `VariableType`, `Requirement`, `Target`, `TargetLifecycle` |
| Runtime sub-tree | `domain/runtime`: `ArrowRuntime`, `Execution`, `ExecutionOutcome`, `StepProgress` and the typed `step/` hierarchy (`Step`, `RunStep`, `FetchStep`, `ExtractStep`, `PortableStep`, `SignalStep`, `DependenciesStep`, and the `UIOptions` value a `RunStep` may carry) |
| Disk usage | `domain/diskusage` — `Usage`, the bytes and files of an arrow's folder and when they were counted |
| Auto-made arrows | `domain/assessment` — `Assessment`, the level and warnings of one platform |
| Networking | `domain/netbridge` — `Protocol`, `PortDef` |
| Misc | `OS`, `Credit`, `DependencyEdge` |

The `ArrowState` machine and the runtime `Execution` lifecycle are pure domain logic — their transition tables live in `arrow.go` and `runtime/`. Every layer above consults these tables; nothing else may grow knowledge of valid transitions.

For the full type catalog see [domain.md](domain.md). For namespaces and `namespace@selector` identities see [entities.md](entities.md) and [manifests/v0/versioning.md](manifests/v0/versioning.md).

---

## 7. Core Layer

`internal/core/` holds process-singleton primitives. None of them carry business logic.

| Package | Owns |
|---------|------|
| `core/config` | YAML config loader. Embedded `default.yaml` overlaid by `~/.quiver/config.yaml`. Exposes `GetAPI()`, `GetManifold()`, `GetVault()`, `GetNetbridge()`, `GetLogger()`, `GetArrows()`. |
| `core/metadata` | Embedded `metadata.yaml` with version, paths template (`{{home}}/state/events`, etc.), and platform table for resolving raw URLs (GitHub, GitLab, Bitbucket). |
| `core/paths` | Concrete on-disk path resolution with per-path mutex on `MkdirAll`. Bridges metadata templates to absolute paths (`Events()`, `Store()`, `Namespaces()`, `Logs()`, plus `*At(homeDir)` variants for tests). |
| `core/logger` | `slog` initialization. Stderr-only when disabled; rotating file under `logs/Quiver.log` plus stdout when enabled. Each goes on without the other: the file when nobody reads stdout any more, stdout when the disk is full. The file is written first. Stdout never holds anybody up: up to 256 lines wait for a reader that is slow, and what doesn't fit is dropped. What is logged after it was closed goes nowhere, so nothing opens the file again. |
| `core/filelock` | An exclusive lock on a file that the system lets go of when its process ends. The file names who held it last. |
| `core/throttle` | How long a host asks to be left alone, read out of a 429 or a 403. |
| `core/tick` | Waiting for the next tick or for a length of time, until a context ends. |
| `core/shutdown` | Bounded release of what a process holds: `Sequence` and `Split` run ordered phases, and one that fails or overruns never keeps the ones after it from running. `Sequence` gives each its own time. `Split` divides the time a context has left by the phases that are left, each time one begins, so what a phase doesn't need goes to those after it and all of them end within the deadline. A context without a deadline bounds none, and one that is over starts none. `Share` is a part of the time a context has left, and `Group` owns background work, so a stop refuses more of it, cancels what runs and waits for it. Work started with `Linger` gets half of the time a stop has before it is cancelled. `Wait` refuses more too, but lets what runs finish. |
| `core/starter` | Who started this Core: reads the id out of `QUIVER_STARTED_BY`, takes the variable out of the environment at once, and makes the environment that hands it on to the Core an update starts. |
| `core/tick` | Waiting for the next tick or for a length of time, until a context ends. |
| `core/filelock` | An exclusive lock on a file that the system lets go of when its process ends. The file names who held it last. |
| `core/turn` | `Turn[K]` lets work on one key wait for the work before it on the same key, for as long as its context allows. Work on two keys never waits for each other. |
| `core/fns` | FetchNShare — strategy-dispatched filesystem and HTTP I/O (`Read`, `Write`, `Download`, `Fetch`, `Copy`, etc.). Local strategy for paths, remote strategy for `http://` and `https://` URLs. |

`core.Core` (in `core.go`) is a thin façade combining metadata and config; it is not the DI container — `internal.Container` is.

---

## 8. Adapter Layer

`internal/adapter/` holds pluggable storage backends.

| Package | Provides |
|---------|----------|
| `adapter/eventstore/sqlite` | `asynxModels.Store` — SQLite-backed Asynx event log. Used by every Asynx aggregate (`arrow.db`, `runtime.db`, `collection.db`, `downloads.db`, `netbridge.db`). |
| `adapter/store` | Generic `Store[T, K]` interface with `sqlite/` and `memory/` implementations. Used by repositories that need a queryable read model independent of Asynx (e.g. collection store, dep-edge store). |

`adapter.Container` constructs the event-store handles of the app layer (arrow, runtime, collection, downloads and the two of pairing) and tracks them as `io.Closer`s for shutdown. The netbridge event store is constructed inside `engine.New` because it is engine-private.

---

## 9. Binary Layout

```mermaid
flowchart LR
    Main["cmd/quiver/main.go<br/>newRootCmd()"]
    Daemon["cmd/quiver/daemon.go<br/>quiver daemon"]
    Swagger["cmd/quiver/swagger.go<br/>swag annotations"]
    Internal["internal.New(ctx)"]
    Engines["engine.New"]
    Adapters["adapter.New"]
    App["app.New"]
    APIv0["apiv0.New"]
    API["api.New"]
    Run["container.Start(ctx, host, port)"]

    Main --> Daemon
    Daemon --> Internal
    Internal --> Engines
    Internal --> Adapters
    Internal --> App
    Internal --> APIv0
    Internal --> API
    Internal --> Run
    Swagger -.-> APIv0
```

The binary is a single Cobra command tree. `quiver daemon` is the only subcommand; it builds the container, logs a startup line, and blocks on `Run(host, port)`. `version` (the release ref), `commit`, `channel` (the release channel the build is published under) and `buildID` are injected at build time via `-ldflags`; the daemon registers its own catalog row from them (see [manifests/v0/versioning.md §10.2](manifests/v0/versioning.md)). `swagger.go` carries top-level swag annotations consumed by the `swag` generator — the resulting `swagger.json`/`swagger.yaml` are written to `docs/swagger/` for distribution alongside the binary.

`internal.New` is the wiring point — it returns a `Container` exposing each layer and a `Start(ctx, host, port)` method that brings up engines, runs app projections, and serves HTTP. Two fields of the v0 container are set after it is built. `AuthGate` is flipped by `Start` once the scheme of the listener is known, and that still reaches every route already in the router. `ConsoleLogs` is the ring the log stream reads; `New` sets it before the router is built, since the console's routes are mounted only when it is there. Tests construct partial containers via the `WithHomeDir` option on `engine.New`, `adapter.New`, and `app.New` to isolate filesystem state.

---

## 10. Configuration & Metadata Story

Configuration sources are layered:

1. `internal/core/metadata/metadata.yaml` is embedded at compile time. It declares paths templates (`{{home}}/state/events`, `{{home}}/vault`, etc.), platform raw-URL templates, and product identity. The `home` field has an OS-aware default (`~/.quiver` on Unix, `{{PROFILE}}\Documents\.quiver` on Windows).
2. `internal/core/config/default.yaml` is also embedded — it provides defaults for `api.host`, `api.port`, `manifold.fetch_timeout`, `vault.sweep_interval`, `vault.ttl`, `netbridge`, `logger`, `arrows`, `arrows.app_watch_interval` (how often Core looks for apps opened outside Quiver; `5s`, and `0s` turns it off) and `output.max_bytes` (the most Core keeps of what one method prints; `10485760`).
3. At process start, `config.Get()` overlays any present fields from `~/.quiver/config.yaml` (resolved via `metadata.GetConfigPath()`) onto the embedded defaults. Missing fields keep their embedded values.

Path resolution is centralized in `core/paths`. Every component asks `paths.Events()`, `paths.Store()`, `paths.Namespaces()`, etc. — never `os.MkdirAll` or string concatenation. Per-path mutexes serialize concurrent first-time creation across goroutines.

CLI flags on `quiver daemon` (`--host`, `--port`) override config values via `api.buildAddr` — empty/zero means "use config".

---

## 11. Cross-References

| Topic | Spec |
|-------|------|
| Namespaces and `namespace@selector` identities | [entities.md](entities.md) |
| Domain types and state transitions | [domain.md](domain.md) |
| Manifold, resolver, ruleset, compiler | [manifold.md](manifold.md) |
| Vault on-disk layout and TTL sweep | [vault.md](vault.md) |
| Dependency graph topology | [deptree.md](deptree.md) |
| Netbridge port allocation and forwarding | [netbridge.md](netbridge.md) |
| Wizard step execution and signalling | [wizard.md](wizard.md) |
| Process runtime — spawn, signal, alive checks | [runtime.md](runtime.md) |
| Usecase contracts (per method) | [usecases.md](usecases.md) |
| Asynx commands, events, projections | [commands.md](commands.md) |
| Subscription topology | [subscriptions.md](subscriptions.md) |
| REST endpoint catalog | [http-api.md](http-api.md) |
| WebSocket framing and filtering | [websocket.md](websocket.md) |
| Arrow manifest schema (v0) | [manifests/v0/arrow.md](manifests/v0/arrow.md) |
| Arrow versioning rules (v0) | [manifests/v0/versioning.md](manifests/v0/versioning.md) |
| Collection manifest schema (v0) | [manifests/v0/collection.md](manifests/v0/collection.md) |
