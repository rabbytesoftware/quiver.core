# Quiver — App / Use-Case Layer

## Overview

The app layer is the **orchestration layer** of Quiver core. It is the only layer that composes multiple engines (`vault`, `manifold`, `wizard`, `deptree`, `netbridge`) and the `domain` package together. Engines are independent capabilities: the app layer wires them into the higher-level workflows that the API and CLI consume.

It exposes the top-level use cases `ArrowUsecase`, `RuntimeUsecase`, `OutputUsecase` and `CollectionUsecase`, backed by four repositories that own the Asynx event-sourced aggregates and the projection-derived storage.

Related specs: [architecture.md](architecture.md), [domain.md](domain.md), [commands.md](commands.md), [subscriptions.md](subscriptions.md), [runtime.md](runtime.md), [wizard.md](wizard.md), [vault.md](vault.md), [manifold.md](manifold.md), [deptree.md](deptree.md), [netbridge.md](netbridge.md), [manifests/v0/arrow.md](manifests/v0/arrow.md), [manifests/v0/collection.md](manifests/v0/collection.md), [http-api.md](http-api.md), [websocket.md](websocket.md).

---

## 1. Module Layout

The full package is `internal/app/`:

| Subdir | Role |
|--------|------|
| `usecases/` | Top-level use case interfaces — the public contract the API/CLI calls. Compose repositories. |
| `repositories/` | One repository per Asynx aggregate (Arrow, Runtime, Collection) plus a `Graph` repository that owns the dependency-edge projection. Each repository owns command construction, projection registration, store wiring, and reactive callbacks. |
| `models/` | DTOs returned by use cases — version-agnostic shapes carried across the API boundary. Includes `mappers/` for view→DTO conversion. |
| `hub/` | `WebSocketHub` interface plus a default `Hub` fan-out implementation. Defined in the app layer so app builders can broadcast without importing `internal/api/`. |
| `errors/` | Shared sentinel errors (`ErrNotFound`, `ErrAlreadyExists`, `ErrStateViolation`, `ErrDependentsExist`, `ErrInvalidNamespace`, `ErrInvalidManifest`, `ErrPlatformNotSupported`, `ErrMissingVariable`, `ErrMethodNotFound`, `ErrFetchFailed`). The HTTP layer maps these to status codes. |
| `mocks/` | Cross-cutting test doubles (Asynx aggregates, hub). |
| `container.go` | Top-level dependency-injection wiring (engines + adapters → repositories → use cases). It closes the `arrows.db` handle it opened on shutdown, and when `New` fails after opening it, so a half-built container leaves no file open. |
| `option.go` | The `With*` options `New` takes. |

Inside each repository the layout is:

| Path | Purpose |
|------|---------|
| `<repo>.go` | Public interface, constructor, and direct delegations to internal packages. |
| `internal/commands/*.go` | One file per Asynx `Command` (`AggregateID`, `EventName`, `ShouldSnapshot`, `Validate`, `EmitEvent`). |
| `internal/store/` | View-model storage and projection-driven reader queries. |
| `internal/upcasters/` | Event schema migrations (currently empty placeholders). |
| `internal/<reactions, recovery, hooks, assembler, ...>` | Repository-specific orchestration helpers. |

---

## 2. Repositories

Each repository owns exactly one Asynx aggregate (or in `Graph`'s case, a derived projection over `Asynx[Arrow]`). All commands flow through these repositories — the use case layer never sends to Asynx directly.

| Repository | Aggregate / store | Engines used | Owns |
|------------|-------------------|--------------|------|
| `repositories/arrow.Arrow` | `Asynx[domain.Arrow]` + GORM view-model store (`arrows.db`) | `vault`, `manifold` | Catalog CRUD, selector resolution, version checks, in-place advance, adoption, manifest validation, install/uninstall/last-used stamps. |
| `repositories/runtime.Runtime` | `Asynx[domainRuntime.ArrowRuntime]` | `wizard`, `vault`, `netbridge` (via assembler) | Begin* commands, drain goroutine that consumes wizard events, crash recovery, drain-tracking shutdown. |
| `repositories/collection.Collection` | `Asynx[domain.Collection]` + Bolt store at `collections.db` | `vault`, `manifold` | Follow / Unfollow lifecycle, vault fallback for unfollowed-but-cached collections. |
| `repositories/downloadqueue.DownloadQueue` | `Asynx[downloadjob.Queue]` (`downloads.db`) | — | The queue of installs and updates: order, pause, stages, the finished list, and the bytes of the current download in memory. |
| `repositories/graph.Graph` | Derived dep-edge table on the shared GORM DB | `manifold`, `deptree` | Topological resolution, reverse-dependency lookup, dep diffing. Kept in sync through the arrow repository's `OnArrowAdded` / `OnArrowUpdated` / `OnArrowRemoved` callbacks. |
| `repositories/recommendation.Recommendation` | Derived snapshot tables on the shared GORM DB (`recommendation_shelves`, `recommendation_entries`); no aggregate | `discovery` (and through it `manifold`, `vault`, the providers), `vault` index | The query-less shelves the desktop home shows: refresh through `discovery.Browse`, atomic per-shelf swap, single-flight scheduler, snapshot reads. Exists only when discovery does. |

### 2.1 Arrow repository

Public methods (selected): `Add`, `Retarget`, `AddDependency`, `Adopt`, `AdoptInstalled`, `Remove`, `Forget`, `Get`, `Exists`, `List`, `GetDetail`, `GetManifest`, `ResolveManifest`, `ResolveFoundManifest`, `ResolveCatalogued`, `ListRepository`, `Search`, `CheckAvailable`, `CheckVersionNow`, `TargetUnmoved`, `FetchTarget`, `FetchVersion`, `GuardNames`, `InstalledManifest`, `StageTarget`, `RefreshToTarget`, `Advance`, `ValidateManifest`, `MarkInstalled`, `MarkUninstalled`, `MarkLastUsed`, `RecordApp`, `MeasureUsage`, `RecordUsage`, `ListChannels`, `Shutdown`, plus the `OnArrowAdded` / `OnArrowUpdated` / `OnArrowRemoved` callbacks.

Commands sent (one file each in `internal/commands/`; see [commands.md](commands.md)):

| Command | Event | Notes |
|---------|-------|-------|
| `AddArrow` | `arrow.added.<ns>` | Carries the full manifest plus `DirectInstall` (UserInstalled), `SelectorKind` and the initial `Resolved`. Validation rejects if the aggregate already exists. |
<<<<<<< HEAD
| `Retarget` | `arrow.retargeted.<ns>` | Writes the row of another version, with what is carried over from the old one. |
| `ForgetSwitch` | `arrow.switch_forgotten.<ns>` | Clears `SwitchedFrom` when the old name is given to another arrow. |
| `SetUserInstalled` | `arrow.user_installed.<ns>` | Promotes an existing dep-installed arrow to user-installed when the user explicitly adds or adopts it. |
=======
| `SetUserInstalled` | `arrow.user_installed.<ns>` | Promotes an existing dep-installed arrow to user-installed when the user explicitly adds, installs or adopts it. Ends `Dropped`. |
| `MarkDropped` | `arrow.dropped.<ns>` | An update dropped this dependency (`Dropped`). A row the user asked for isn't marked. |
| `MarkNeeded` | `arrow.needed.<ns>` | Ends `Dropped`. |
>>>>>>> 0bde1c23
| `MarkInstalled` / `MarkUninstalled` | `arrow.installed.<ns>` / `arrow.uninstalled.<ns>` | Stamp / clear `InstalledAt`, sent from the runtime projection after `_install` / `_uninstall` succeeds. |
| `MarkLastUsed` | `arrow.last_used.<ns>` | Stamps `LastUsedAt` after a successful `_execute`. |
| `RecordAvailable` | `arrow.available_checked.<ns>` | Records what a version check found ahead (`Available`), guarded by the `Resolved` it was judged against. |
| `RecordStars` | `arrow.stars_checked.<ns>` | Records what a star check learned, for every row of the repository. |
| `RecordUsage` | `arrow.measured.<ns>` | Records what the arrow's folder takes, when the number changed. |
| `RecordApp` | `arrow.app_recorded.<ns>` | Records whether the arrow has an app that can be started, when the answer changed. |
| `RefreshManifest` | `arrow.manifest_refreshed.<ns>` | Replaces the manifest fields, leaving `Resolved` / `Available` alone. Stages the target manifest for an update. |
| `AdvanceArrow` | `arrow.advanced.<ns>` | Moves `Resolved` to the target, replaces the manifest with the target's, clears `Available`. The only way a row changes version. |

`Add` resolves the request through `ResolveInstall`: a refless namespace gets its repository's default channel as its selector; any other keeps its ref as the selector, classified once against a ref snapshot and stored as `SelectorKind`. The manifest is fetched at the target commit and cached under the identity, `UserInstalled` is set, and then either `AddArrow` or — if the row already exists — `SetUserInstalled` is sent. `AddDependency` resolves a dependency declaration the same way without setting `UserInstalled`, and leaves an existing row untouched.

`FetchVersion` is for a switch: it asks the host for the refs, because a list that is held can still name the previous release, and settles the name of another version as `Add` does and returns its manifest and release, and writes nothing. `RefetchVersion` reads the manifest of a release that is known already once more, past every copy. `GuardNames` registers who is asked before `Add`, `AddDependency`, `Adopt` and `AdoptInstalled` write a row. A name that a switch holds is refused with `ErrStateViolation` (`internal/door`).

`Remove` calls `axArrow.Forget(ns)` — the `OnForget` projection deletes the work-dir from Vault.

`CheckAvailable` re-resolves a row against a fresh snapshot (`manifold.Drift`), records the answer with `RecordAvailable` and reconciles the runtime's version badge from the row. `Advance` takes the manifest that is cached for the target commit, or else the one its caller knows, and `RefreshToTarget` always fetches it (`manifold.ResolveArrowAtCommit`), as `Advance` does when there is neither. Both replace the vault cache before sending `AdvanceArrow` / `RefreshManifest`. `RefreshToTarget` is `FetchTarget`, which only reads, followed by `StageTarget`: an update calls the two apart, one before it stops the arrow and one after (`models/manifest.Fetched` goes from one to the other). `FetchTarget` asks the host first and takes the manifest that is known (the one the update kept, or the cached one) when the host doesn't answer within 10 seconds. `InstalledManifest` is the manifest on the row with the file that is cached for it, for an update to keep. `TargetUnmoved` reports whether a target ref still stands at its commit on the remote, and also gives the host 10 seconds. `Adopt` registers manifest bytes the caller holds as already-installed state, offline (see [manifests/v0/versioning.md §10](manifests/v0/versioning.md)). `AdoptInstalled` is its networked front: the store's `ResolveAdoption` settles the identity (sharing `ResolveInstall`'s classification), admits the declared ref against a fresh snapshot (`manifold.Admit`) and fetches the manifest at its commit, then `Adopt` writes it.

<<<<<<< HEAD
`ResolveManifest` answers a catalogued identity (or a refless namespace with a catalogued row) from the row itself: the manifest that row installed, never one refetched at wherever its selector points now. Only an uncatalogued namespace is resolved live, layered: Vault first, then Manifold on `ErrNotCached` / `ErrStale`. Stale entries return cached content if Manifold is unreachable. A selector identity no host serves as a ref (`pkg@stable`, `pkg@v1.*`) falls back to reading the manifest at the selector's current target commit. `ResolveFoundManifest` answers the same way for a namespace nobody named, a member of a collection: it reads raw files only and never clones. `ResolveCatalogued` maps a refless namespace onto the catalogued row it names, so every runtime verb accepts a bare namespace.

What the arrow store (`internal/store/`) promises beyond its method names:

| Method | Promise |
|---|---|
| `ResolveInstall` | A refless namespace follows its repository's default channel; any other keeps its ref as the selector. The manifest is cached only for an identity without a row. |
| `ResolveRelease` | The row of a release from bytes the caller holds. The bytes become the vault's copy. No request. |
| `ListRepository` | Every row of the repository, of every arrow in it. |
| `CachedAtCommit` | A copy the vault holds for that exact ref and commit, under the identity or under the ref. No request. |
| `KnownAbsent`, `RecordAbsent` | Whether a fetch already found no manifest at that commit, and recording it, so a version check stops offering a release nothing can be installed from. |
| Every method that caches | The manifest is filed under the row's identity, not the ref it resolved to, because every later lookup asks for the identity. The cache of an installed identity belongs to the commit its row records, and only an update moves it. |
| `CheckDrift` | Reads the remote live, since its callers are limited to one check per TTL already. When the remote can't answer, nothing may be recorded. |
| `NeedsVersionCheck` | Claims the TTL slot in one step. Staleness is judged in memory first, so most calls never touch the database. An unknown or recently checked row is false, not an error. |
| `HeldChannels` | The channels filed with the default manifest, at any age, while the host is asked behind the answer. |
| `Project`, `ProjectForget` | Make an arrow readable, and take it out again. The caller decides when, because the order against the callbacks keeps the read model honest. |
| `Wait`, `Stop` | Wait for the background rechecks; cancel them and wait. A shutdown leaves none writing to the vault. |
=======
**Extensions.** Before a manifest is written on a row, `internal/acceptance` asks whether the arrow it extends accepts it (`extensionfit.ClosestFit` over the versions in the library; nothing is asked when there are none). The parent of an installed extension is the only version asked. A new row is asked about before it is probed. The manifest of a refused one stays in the vault, like that of any arrow that was only looked at. For a row that is there, the arrow the row extends counts, so a new manifest can't get out of the check by extending nothing; a manifest equal to the one on the row isn't new and isn't asked about. `FetchTarget` asks too, so an update that would be refused is refused before the app stops. `StageTarget` doesn't ask about the installed release: that is an update being taken back. A refusal is `ErrExtensionNotAccepted` with `namespaces` and `problems`, and the row and its cached file stay as they were. An adoption asks nobody: it records what already runs.

`ParentVersions` is the versions of an arrow in the library or, without any, the manifest the vault keeps of it, and `HeldManifest` the manifest the vault holds at one exact ref. Neither asks a host, so the search can use both.

An advance waits for the projections, because it can change the dependency edges and its caller reads them back. An adoption that names the row's own ref without a commit isn't an advance: the row keeps the commit it learned.

`ResolveManifest` answers a catalogued identity (or a refless namespace with a catalogued row) from the row itself: the manifest that row installed, never one refetched at wherever its selector points now. Only an uncatalogued namespace is resolved live, layered: Vault first, then Manifold on `ErrNotCached` / `ErrStale`. Stale entries return cached content if Manifold is unreachable. A selector identity no host serves as a ref (`pkg@stable`, `pkg@v1.*`) falls back to reading the manifest at the selector's current target commit. `ResolveCatalogued` maps a refless namespace onto the catalogued row it names, so every runtime verb accepts a bare namespace.
>>>>>>> 0bde1c23

Callers that ask for the same uncatalogued namespace at once share one resolution: a page opens its detail, manifest, readme and dependencies together. It keeps running when the caller that started it leaves, a caller that leaves doesn't wait for it, and each caller gets its own copy. `GetDetail` previews an uncatalogued namespace the same way and names the selector kind an add would record; when the remote's refs cannot be listed, the preview keeps the kind it was resolved with.

**The catalog's read model** (`internal/store/internal/storage`). Each row of a repository is one version row, and the repository's own row (name, tags, provenance, search entry) is derived from its preferred version: user-installed first, then the most recently installed, then the highest ref, so a tie is stable. What a caller sets in those derived fields before a save is ignored. Writing one version rebuilds that row from SQL in the same transaction, so writers of two refs cannot lose each other's update. Its provenance is `installed` or `dependency`; `collection` needs the collection read model and is not written here. `last_version_check_at` is the throttle of the passive version check. Writing one version (`SaveVersion`, what every projected add, advance and stamp goes through) leaves it alone, since resetting it there would defeat it. Removing one of several versions does not: the projection saves the remaining ones again through `Save`, which clears the version rows and writes them without that column, so their check time starts over and each may be checked again at its next read. The TTL is checked against the row the caller just read before the database is asked, and the claim itself is one conditional update, so of two readers only one checks; a row that is gone or was checked too recently is not claimed, which is no failure. The catalog's search takes the text as one literal phrase, whatever FTS5 would read into its punctuation. A version row holds the whole arrow as JSON, because nothing asks about its targets in SQL; what it extends and as which type are columns beside it, so an arrow is found by any of its versions.

Four methods watch the versions of installed rows:

- **`CheckInstalledVersions`** checks every installed row, one at a time and under the same claim a detail read takes, so a row checked recently is skipped. It returns when all were checked or its context ends.
- **`WatchVersions`** runs that soon after it is called and then every `arrows.version_check_interval`, until `StopWatchingVersions` or its context ends.
- **`StopWatchingVersions`** waits for a check in progress, so none writes to a store a shutdown is about to close.
- **`HoldBadgeWhile`** registers when a check must leave a row's runtime badge alone. While an update settles, the row still names the target it is about to stamp, and the update re-derives the badge itself once its commit landed.

`CheckAvailable` answers nil when the row is current. `MarkUserInstalled` does nothing when the row already is user-installed; it is what keeps the orphan clean-up of a parent's uninstall away from an arrow somebody asked for. `OnArrowUpdated` hands over the whole arrow, so the dependency graph can be synced without reading it again.

<<<<<<< HEAD
`MeasureUsage` counts an installed arrow's folder and stores nothing, and clients that ask at the same time share one count. `RecordUsage` counts by itself and stores the number when it changed. The container has it called after an `_install` or `_update` that succeeded (`arrow.KeepUsage`).

**What the store answers about a host** (`internal/store`):

- `CheckDrift` reads the refs live and not from the snapshot cache, since whoever calls it is already limited to one check per `arrows.version_check_ttl`. When the host can't answer it says so (`ok` is false), and nothing may be recorded then.
- `NeedsVersionCheck` answers false, and no error, when the arrow has no row or was checked within that time.
- `KnownAbsent` and `RecordAbsent` keep that a release has no manifest at a commit, so a version check stops offering it. `KnownAbsent` never asks the host.
- `HeldChannels` and a view that answers from the vault ask the host behind the answer. `Stop` cancels those requests and waits for them, so none writes to the vault after a shutdown; `Wait` only waits.
- `ResolveInstall` caches a manifest only when it is asked to (`CacheWhenAbsent`) and the identity has no row yet; `ResolveAdoption` caches nothing.
=======
`MeasureUsage` counts an installed arrow's folder and stores nothing, and clients that ask at the same time share one count. `RecordUsage` counts by itself and stores the number when it changed. The container has it called after an adoption that stamped `InstalledAt` and after an `_install` or `_update` that succeeded (`internal/keepusage`).
>>>>>>> 0bde1c23

### 2.2 Runtime repository

Public methods: `Prepare`, `Fetch`, `FetchSize`, `BeginInstall`, `BeginExecution`, `BeginStop`, `BeginUninstall`, `BeginUpdate`, `RuntimeExists`, `GetState`, `GetRuntime`, `ListenEnded`, `MarkOutdated`, `SettleDepSync`, `Inherit`, `EndRuns`, `Forget`, `Start`, `Shutdown`, plus `WatchApps`, `StopWatchingApps`, `LookForApps`, `ReadOutput`, `FollowOutput`, `RenameOutput`, `OnSideChanged` and the `OnRuntime*` callbacks (`Begun`, `Ended`, `Inherited`, `Recovered`, `Detached`, `PIDRecorded`, `Outdated`, `OutdatedCleared`, `StepAdvanced`).

Commands (one file each in `internal/commands/`; what stops a run is in `commands/stop`, what runs beside an arrow in `commands/side`, what is known about a newer version and pending dependencies in `commands/badge`, the interface it serves in `commands/surface`, and what they share about a row in `commands/internal/row`):

| Command | Event | Emits state | Validate guard |
|---------|-------|-------------|----------------|
| `BeginInstall` | `runtime.begun.<ns>` | `installing` | Only from `absent`/`removed` (or no aggregate) when `Execution == nil`. |
| `BeginExecution` | `runtime.begun.<ns>` | `running` | Honours `AvailableIn` from manifest; defaults to requiring `ready`. Rejects if execution already active. A custom method on a running arrow is sent as `side.Begin` instead. |
| `stop.Begin` | `runtime.begun.<ns>` | `stopping` | Allowed from `running` or `detached`. Tried up to 5× on `ErrPipelineFailed`. The only conflict comes from a second process writing to the same store; any other pipeline failure is retried too. |
| `BeginUninstall` | `runtime.begun.<ns>` | `uninstalling` | Only from `ready` or `outdated` with no active execution and no method beside the arrow. |
| `BeginUpdate` | `runtime.begun.<ns>` | `updating` | Allowed from `ready` or `outdated`; keeps the names in `PendingDepSync` to look at afterwards. |
| `MarkOutdated` | `runtime.outdated.<ns>` | `outdated` | Only from `ready` or `outdated`; sets `PendingDepSync`. |
| `SettleDepSync` | `runtime.deps_settled.<ns>` | unchanged | Clears `PendingDepSync` once an update or a switch is settled, but for what couldn't be taken away. |
| `InheritState` | `runtime.inherited.<new ns>` | `ready` | Only from a row that is installed and at rest, to a name with nothing installed. |
| `AdvanceStep` | `runtime.step_advanced.<ns>` | unchanged | Sent by the drain goroutine for each wizard step event. |
| `RecordPID` | `runtime.pid_recorded.<ns>` | unchanged | Sent on `EventKindPID` from the wizard, with the identity of the process. |
| `side.Begin` | `runtime.side_begun.<ns>` | unchanged | Only from `running`, one at a time (`ErrMethodRunning`). |
| `side.Advance` | `runtime.side_advanced.<ns>` | unchanged | Sent by the run beside the arrow for each step event and for its PID. |
| `side.End` | `runtime.side_ended.<ns>` | unchanged | Sent when that run ends. |
| `AdoptProcess` | `runtime.begun.<ns>` | `running` | Only from a resting state. Sent for an app opened outside Quiver. |
| `stop.TakeBack` | `runtime.recovered.<ns>` | `running` | Only from `stopping`. Sent during recovery when the arrow's process still runs. |
| `stop.EndRun` | `runtime.stopped.<ns>` | unchanged | The run that a stop ends is over. |
| `EndExecution` | `runtime.ended.<ns>` | per-method state machine (`stateAfterEnd`), or `running` again after a stop that failed (`detached` when nobody knows whose the number is) | Sent after the wizard execution finishes. |
| `RecordDetached` | `runtime.detached.<ns>` | `detached` | Sent during recovery for a row that was saved without a birth and whose number is in use by a program that isn't recognised as the arrow's. |
| `RecoverInterrupted` | `runtime.recovered.<ns>` | `absent` or `ready` (see [commands.md](commands.md)) | Resets transient states after a crash. |

What the runtime repository promises beyond its method names:

| Method | Promise |
|---|---|
| `BeginUpdate` | The steps run with `${REF}` set to the ref the update began toward. Without one, `${REF}` stays at the installed ref. |
| `OnRuntimeEndedDurable` | `OnRuntimeEnded`, delivered durably, for observers that only pass the event on. |
| `ClearVersionBadge` | Takes the version badge away once an advance landed. An arrow that waits for dependencies, or in any other state, is left alone. |
| `ReconcileVersionBadge` | Derives the badge from the catalog row as it stands: `outdated` with something available, `ready` without. |
| `MarkReady` | `ready` without an install having run, as for an arrow found already installed. |
| `SettleDepSync` | Does nothing when there is nothing to clear and nothing to remember. |
| `Inherit` | The runtime of `from` becomes the one of `to`, and `from` is forgotten. Asked again, it does what is left of it. |
| `EndRuns` | Every run of a job is ended and waited for. A run of that job that begins later ends at once. An arrow whose runtime can't be read is skipped with a line in the log. |

Every Begin* method follows the same pattern: call `Assemble(ctx, order)` to produce `ResolvedExecution` (steps, vars, AvailableIn, work dir), then `axRuntime.Send` the corresponding command. They live in `internal/launch`. The assembler they use is wrapped by `internal/assembler/planned.go`, which adds the steps the wizard plans. Validation errors are mapped to `apperrors.ErrStateViolation`, naming the operation and the state the arrow is in.

#### Before a run: `Prepare`, `Fetch`, `FetchSize`

All three take the `domainRuntime.RunOrder` that `BeginInstall` and `BeginUpdate` take, and build the same request.

- **`Prepare`** answers whether the run could start (state, a method that runs beside the arrow, variables, platform). It changes nothing and reserves no port.
- **`Fetch`** hands the request to the wizard's `Fetch`, which downloads its files into the order's holding folder.
- **`FetchSize`** asks how big those files are.

An order can carry a manifest that isn't on the row yet, which is how the files of an update are read before the row changes.

#### Runtimes that need no install

`MarkPreinstalled` and `ForgetPreinstalled` (`preinstalled.go`) are functions over the aggregate and not methods of `Runtime`, because the arrow repository needs them before `runtime.New` can be called.

- **`MarkPreinstalled`** lands the runtime at `ready` for an arrow already present on the machine. It can be repeated. It waits for the write, because `Add` must not write the catalog row until the runtime reads `ready`. Waiting is safe: `Add` runs on its caller's goroutine and not on an Asynx worker.
- **`ForgetPreinstalled`** clears the runtime when a probe finds nothing for an arrow that is not catalogued. An `Add` that died between the two writes leaves a `ready` runtime with no row, and nothing else would ever look at it again.
- **`MarkReady`** sends the same command from a built `Runtime`.

#### Drain goroutine — Wizard ⇄ Asynx bridge

Registered in `internal/reactions.go`:

1. On every `runtime.begun.*` event, the runtime repository opens the file for the run's output and calls `wizard.Start(ctx, RunRequest{...})`, or `wizard.Attach` for a process that was adopted. Both return an `Execution` value with an event channel.
2. The repository's `shutdown.Group` (`drains`) admits the goroutine and, at a shutdown, waits for it when the run ends with Core (`wizard.EndsWithCore`: a one-shot method, a run that holds a surface), when it runs beside the arrow, or when it follows a process Core didn't start. The drain of a run that outlives Core stops listening at that moment and records nothing more. If shutdown has already started the goroutine never runs.
3. The drain in `internal/drain.go` reads `exec.Events()` and translates each wizard event:
   - `EventKindStepStarted/Completed/Failed` → `AdvanceStep`, with the last lines of what that step printed when it failed
   - `EventKindPID` → `RecordPID`
   - `EventKindEnded` → loop exits
4. After the loop, `onEnd` reads `exec.Outcome()`. For `MethodInstall + Success` it calls the injected `markInstalledFn` (which sends `MarkInstalled` to `Asynx[Arrow]`). Then it sends `EndExecution` with the outcome and what a stop left running, or `stop.EndRun` when a stop holds the row by then.

5. **Checksum retry.** `internal/retry.go` wraps the drain. A run of `_install` or `_update` whose outcome is `failed` and one of whose `step.failed` events carried `wizard.ErrChecksumMismatch` (checked with `errors.Is`, never on the message) is retried once, under the same execution, before `EndExecution` is sent: the injected `RefreshManifest` hook re-reads, from the host, the manifest of the release the run is building — the row's `Resolved` for `_install`; for `_update` the target the update began toward, the same ref and commit its `${REF}` names, which the lifecycle remembers (`Lifecycle.UpdateTarget`) — never the row's `Available`, which a check may have moved to a newer release during the run — and stages it with `arrow.RefreshToTarget`, which replaces the vault copy, the `Reassemble` hook re-runs the assembler and `wizard.Plan` with the values the run was given (the ones Quiver computed are left out, so that they are computed again), and `RestartExecution` swaps the new steps in. The retry only starts when the re-assembled steps differ from the ones that failed: a manifest identical to the failing one describes an asset that is genuinely corrupt, so the run fails with its real error. A failed refresh or reassembly, a cancelled context or outcome, a superseded execution and every failure that is not a checksum mismatch also fail normally, and a second mismatch is never retried. The rolling-tag case this exists for: a host re-publishes an asset after the manifest pinning its digest was cached.

This decouples Wizard from event sourcing: the wizard only emits events; the runtime repository converts them into commands.

#### Crash recovery — `RecoverTransients`

Invoked from `Start(ctx)` (called by the container's `Start` hook). Walks every arrow version produced by the injected `listArrows` callback, preloads each runtime aggregate, and decides by state and by the process on record. `internal/recoverer.go` walks and `internal/recoverer_row.go` holds the rows of the table, which is in [runtime.md § After a restart](runtime.md#after-a-restart). The commands each row sends are in [subscriptions.md § Crash Recovery](subscriptions.md#crash-recovery).

#### A method beside a running arrow

`BeginExecution` with a custom method on a running arrow sends `side.Begin`. `internal/siderun` reacts to it, runs the steps with `RunRequest.Beside` and records them in `SideRun` and `LastSideReturn`. The arrow stays `running`, and its own run, its ports and its `LastReturn` are untouched. One such method runs at a time: a second one is refused with `ErrMethodRunning`, and so is one with an interface, as a state violation. If the arrow stops first, the method is left to finish or fail.

#### Apps opened outside Quiver

`internal/appwatch` compares the programs that run with the ones installed arrows put on the machine (`wizard.Detect`). `WatchApps` does it at start, after recovery, and then every `arrows.app_watch_interval` (default 5 s; `0s` turns it off). `LookForApps` does it once, and the lifecycle calls it before Execute, Update and Uninstall, so an app that was opened a moment ago isn't started twice or removed while it runs. What it finds is recorded with `AdoptProcess`. Only arrows that are at rest and offer a desktop app are looked for.

`Stop` for an arrow without stop steps gets one step from Core, which asks the program to quit. `stop.Begin` itself adds it, so it goes by what the row knows when the stop is recorded.

#### A stop that doesn't end the arrow

A stop waits for the program and never ends it by force ([wizard.md § Stopping an arrow](wizard.md#stopping-an-arrow)). When the program goes on, the row is `running` again, `LastReturn` is a failed `_stop` with the reason on its last step, and the drain follows the program again. `quiver stop` ends with a failure and shows that reason. `Update` needs a stopped arrow and is refused with `ErrStateViolation`.

#### Output

`internal/printout` is the only owner of the transcript engine. It opens a file before a run, closes it before the row says that the run is over, takes it up again after a restart, and removes the arrow's files when it is uninstalled or forgotten. A step that failed keeps the last lines of what it printed itself: the wizard notes where the output stood before and after each step, so the lines of an earlier step never stand under a later one. `ReadOutput` and `FollowOutput` are what `OutputUsecase` calls. A file that can't be opened costs a line in Core's log and never the run.

#### Shutdown

`runtime.Shutdown(ctx)` (1) calls `wizard.Shutdown`, which cancels what ends with Core and leaves every running arrow alone, (2) stops the group of drains so no new drain goroutines start, (3) waits for the outstanding drain goroutines of runs that end with Core, of methods beside an arrow and of attached processes, within its share of the context, so all in-flight `EndExecution` / `AdvanceStep` events flush, (4) shuts down the Asynx instance.

### 2.3 Collection repository

Public methods: `Follow`, `Unfollow`, `List`, `Get`, `IsFollowed`, `OnCollectionFollowed`, `OnCollectionUnfollowed`.

Commands (one file each in `internal/commands/`):

| Command | Event | Notes |
|---------|-------|-------|
| `FollowCollection` | `collection.followed` | Stamps `FollowedAt`. Validate rejects if already followed. |

`Unfollow` uses `axCollection.Forget(ns)` and additionally calls `vault.DeleteCollection(ctx, ns)` so the cache is consistent.

`Get` is layered:
1. `axCollection.Get` for followed collections.
2. `vault.GetCollection` for unfollowed-but-cached collections, with `ErrStale` triggering a manifold refresh and `ErrNotCached` triggering a full fetch.
3. Manifold fetches are persisted back to Vault via `vault.PutCollection`.

A projection on `collection.followed` mirrors the aggregate into a Bolt store (`collections.db`) that powers `List` without scanning Asynx.

### 2.4 Graph repository

<<<<<<< HEAD
Public methods: `Resolve`, `GetDependents`, `GetVersionDependents`, `Services`, `ServiceDependents`, `SyncDependencies`, `RemoveDependencies`, `DiffDeps`, `Declared`.
=======
Public methods: `Resolve`, `Unplan`, `HasDependents`, `Orphans`, `GetDependents`, `Services`, `ServiceDependents`, `SyncDependencies`, `RemoveDependencies`, `DiffDeps`, `LinkExtension`, `UnlinkExtension`, `ExtensionsOf`, `ParentOf`.
>>>>>>> 0bde1c23

`Services` gives the services an arrow names, in the order of its manifest. `ServiceDependents` gives the arrows that name this one as a service, with this version or with none.

Owns the `graph_dep_edges` table, keyed by (from\_namespace, from\_version, to\_namespace, to\_version), with the constraint and the type beside it; both versions are selectors. An arrow may need several versions of one repository, and has an edge to each. An edge without a version is a need for every version of the repository. `SyncDependencies` upserts an arrow's edges and `RemoveDependencies` deletes them; the repositories container calls them from the arrow repository's `OnArrowAdded` / `OnArrowUpdated` (added and advanced or refreshed rows) and `OnArrowRemoved` callbacks.

Beside it is the `graph_extension_links` table: an extension's row and the row, with its version, of the arrow it is installed in. A link isn't an edge. `SyncDependencies` never touches it, and it is in no answer about dependents. It goes when the extension's row leaves the library.

`Resolve` walks the `deptree.DepTree` engine using a resolver callback that:
1. Calls the injected `resolveManifest` (Asynx-first, Manifold fallback) to get the dependency manifest.
2. Selects the OS-specific `Target` and emits both `Tools` and `Services` as children, tagging each with `domain.ToolDep` or `domain.ServiceDep`.
3. Names each child by the selector its dependent declared (`bare@<Constraint>`), never by the ref it resolves to today; a bare declaration stays bare until it is first catalogued.

The result is a `Plan = []PlanEntry{Namespace, Type}` in topological order with the root excluded.

<<<<<<< HEAD
**Whether a version is needed.** `GetDependents` lists who needs a version: an arrow that names it, or that names the repository without a version. Such a name stands for every version, because nothing says which one the arrow uses. `GetVersionDependents` lists only who names this one. Asked about a bare name, `GetDependents` answers for every version.

| Who asks | What counts |
|---|---|
| A person who uninstalls or removes a version (`lifecycle.Dependents`) | Who names it, and whose `KeptDeps` ([commands.md](commands.md)) name it while that arrow is installed. A name without a version counts only when no other version of the arrow is installed, so all but the last one can go. |
| The cascades after a stop or an uninstall | Who names it, with or without a version, and is installed. Every version stays: an unused one costs space and no data. |
| Taking away what an update or a switch dropped (`Retire`) | Who names it, with or without a version, and what the manifest and the `KeptDeps` of the arrow itself still name. |

`GET /arrow/{ns}/dependents` answers `lifecycle.Dependents` for the row `{ns}` names, so a client that asks first is told what an uninstall or a removal would answer.

**What a cascade and `Retire` may take** is decided in one place for both, `unneeded.go` in `repositories/lifecycle/internal/deps`. They take only a dependency that nothing above needs and that isn't in the `KeptDeps` of another installed arrow. An arrow whose state nobody can decode (`state_unreadable`) keeps nothing that way: it can't run, only be removed, and it doesn't stand in the way of the others. Services are stopped elsewhere ([Services](#services)). `Retire` and the cascade after an uninstall leave what a person asked for (`UserInstalled`) as it is, running or not. A running one they may take is stopped first, and the end of that stop uninstalls it.

`DiffDeps` compares what two manifests declare by full name, so another version of the same dependency is one added and one removed.

**The table of an earlier build** has a key without `to_version`, and so one version for each repository. `keyByVersion` finds such a key when the store opens, and in one transaction reads the rows, makes the table again and writes them back. Stopped in the middle, the old table is still whole. The second version an arrow needs was never written there, so the container's `KeepEdge` then writes the edges of every row from the manifests in the catalog, which needs no network. It does so at every start and writes only what differs: a database an older Core used in the meantime is completed too, and there is no mark that could be wrong.
=======
`HasDependents` and `GetDependents` ask `dep_edges` for the arrows that mean this row: by its selector, or without one. A namespace without a ref asks for every version. `HasDependents` can leave one arrow out. `Orphans` re-runs `Resolve` and filters to entries with no other dependents. `DiffDeps` compares two manifests' edge sets and returns added / removed / constraint-changed lists; an update treats a changed selector as one lost and one gained (`DepDiff.Lost`, `ConstrainedDep`).
>>>>>>> 0bde1c23

### 2.5 Recommendation repository

`repositories/recommendation` keeps the home screen populated without a query. Layout follows §1: `recommendation.go` is the public interface (`Home`, `Refresh`, `Refreshing`, `Start`, `Shutdown`, `OnHomeRefreshed`) and `internal/` holds `store/` (snapshot read model), `refresher.go`, `scheduler.go` and `hooks.go`. It is not an Asynx aggregate: a snapshot is a derived read model, so there are no commands and no events.

**Configuration** (`recommendation.*`, read once at construction through `config.GetRecommendation()`): `enabled`, `refresh_interval`, `candidate_budget`, `min_entries`, and a list of `shelves`, each a `title`, a `limit` and a list of `sources` (`host`, `sort`, `min_stars`, `max_stars`, `pushed_within`; `max_stars` of 0 is unbounded and, when set, must be at least `min_stars`; GitHub turns the pair into a `stars:MIN..MAX` range, GitLab ignores `max_stars`). Hosts live only here, never in the API. A shelf that fails validation is skipped with a warning; it never stops the daemon starting. Shelves are edited in the configuration file: the settings API addresses scalar fields only, and saving the file preserves shelves that differ from the defaults.

**Refresh, per shelf.** One `discovery.Browse` call carries the shelf's sources (each asking its host for a full page of 100 candidates, whatever the shelf limit), `candidate_budget` and a `Want` equal to the shelf `limit`. Browse searches every source in parallel, merges and dedupes by bare namespace, drops candidates the vault records as confirmed-absent, answers vault-fresh candidates from the cached manifest without a host request, resolves the rest in search order, at most `candidate_budget` of them (default 30, a hard cap) and none once vault-fresh hits plus newly verified arrows reach `Want` (resolves already in flight finish, so the count can overshoot slightly; a `Want` of 0 resolves up to the budget), and reports the surviving candidates in search order in `Outcome.Order`. The refresher keeps those that verified or were vault-fresh, truncates to the shelf `limit`, pads from the shelf's previous snapshot up to `min_entries`, and replaces the shelf in one transaction. A pass that fails, is cancelled, or in which no provider answered leaves the previous snapshot in place; a pass that finds nothing for a shelf that already has a snapshot leaves it untouched.

<<<<<<< HEAD
**A host that asks to wait.** A 429, or a 403 with a time or a used-up budget (`core/throttle` reads both), from the search, the refs or the raw files means that host isn't asked for the remaining candidates of the pass; `Outcome.Waits` names it with its time. The refresher keeps the shelf as it was, or shows what it found where the shelf was empty, skips every later shelf that names the same host, and ends with `HostsBusyError`. The scheduler refreshes again once that time is over, after a minute at least, and at the next interval when the host named none. A 403 to git carries no time here, because go-git drops the answer's headers.
=======
**A discovery pass.** `discovery.verifyOne` reads the ref snapshot before the manifest, so the commit it files is never newer than what was built. A discovered arrow lives at the branch the search named, except one that manifold drafted from a release tag: that one names the tag itself, where details, add and install look for it. The catalog and the vault are asked, the vault for the exact ref, before the arrow is indexed, or every candidate would find itself there. `Browse` stops starting candidates once it has as many as it wants; those that are running finish, so it can end with a few more. A candidate is counted before its place is given to the next one, or the next would start though enough were found. `internal/counting` holds the counts, and `stream` sends one result at a time and knows which arrows the pass wants. `verifyOne` neither indexes nor sends any other: every arrow is wanted, except in `DiscoverExtensions`, which looks for one topic (`extension_search.go`).

**The order of what a search finds** (`usecases/internal/ranking`). The catalog and the vault index are two corpora, so the scores they rank by can't be compared. Each list is spread over 0 to 1 by the places in it, first to last, and a list of one is 1. Then three things are added: 2 when the arrow's name is what was searched for, which is more than all the rest together; 0.5 when a followed collection has it, also when only the vault knows the arrow; and up to 0.3 for its stars, which is reached at 100,000. So a name that was typed goes first, a curated arrow before a popular one, and stars only part what is close. Because a place in a short list is worth more, a followed collection moves little there. Equal scores are ordered by namespace. Whether an arrow is installed, where it came from and its versions don't count.

**Offline search.** The vault may answer with arrows the catalog already answered for, and those are dropped, so the vault is asked for as many more as the catalog found. For the extensions of one arrow the library and the vault are each asked for up to 500, because those that arrow doesn't accept are dropped before the limit counts.

**Negative cache.** Discovery's `verifyOne` records a definitive not-found (`resolver.ErrNotFound`, which is also what a repository Fletcher refuses to build leaves `ResolveArrow` as) through `vault.PutArrowNotFound`, the same confirmed-absent marker the arrow store's resolver already writes. The marker lives for the vault TTL (24h by default), shorter than the 30-day index TTL, so a repository that later ships a release is retried. Nothing new is stored. Transient failures are never recorded.
>>>>>>> 0bde1c23

**Verifying one candidate.** `verifyOne` reads the ref snapshot before the manifest, so the commit it files is never newer than what was built; a tag's commit is what lets an add reuse the build. The manifest is read from the branch the search named, through `ResolveFoundArrow`, which never clones ([manifold.md §4](manifold.md#4-resolver)). A draft made from a release tag names that tag, and is filed there. The catalog and the vault are asked before the arrow is indexed, since indexing writes it to the vault.

**Negative cache.** Discovery's `verifyOne` records a definitive not-found (`resolver.ErrNotFound`, which is also what a repository Fletcher refuses to build leaves `ResolveFoundArrow` as) through `vault.PutArrowNotFound`, the same confirmed-absent marker the arrow store's resolver already writes. The marker lives for the vault TTL (24h by default), shorter than the 30-day index TTL, so a repository that later ships a release is retried. Nothing new is stored. Transient failures are never recorded.

**Scheduler.** `Start(ctx)` is called from `internal.Container.Start` through `app.Container.StartRecommendation`, and only when the container was built with `internal.WithRecommendations()`, which `cmd/quiver`'s daemon command passes. It is deliberately neither part of `app.Container.Start` nor on by default, so a container built for a test or a command never reaches a git host on its own. It refreshes once at start when any shelf is missing, empty or older than `refresh_interval`, then every interval, until `ctx` is cancelled. One refresh runs at a time; a manual `Refresh` during a running one joins it. `Shutdown` cancels a refresh in flight and is the first phase of `repositories.Container.Shutdown`, since the refresh reads through discovery and the vault.

**Reads.** `Home` reads the snapshot and the vault index, never a host. Arrow metadata comes from the index (30-day sliding TTL, re-saved on every refresh), not from manifest bytes, which the vault sweep deletes after 24h; an entry whose index row is gone is skipped. The catalog flag is computed at read time.

---

## 3. Use cases

### 3.1 ArrowUsecase — `usecases/arrow.go`

Read/write surface over the catalog. Composes `arrow` + `graph` + `runtime` repositories.

| Method | Calls | Behaviour | Errors |
|--------|-------|-----------|--------|
| `Add(ctx, ns)` | `arrow.Add` | Resolves the selector (a refless namespace gets the repository's default channel), fetches the manifest at the target commit, writes the row as `UserInstalled = true`. | `ErrInvalidNamespace`, `ErrNotFound`, `ErrAlreadyExists`, `ErrFetchFailed`. |
| `AdoptInstalled(ctx, ns, resolvedRef)` | `arrow.AdoptInstalled` | Settles `ns`'s identity as `Add` does, admits `resolvedRef` against a fresh snapshot as a ref the selector could resolve to, fetches the manifest at its commit and hands it to `arrow.Adopt`: a new user-installed row, an in-place advance, or nothing. The runtime is not touched. | `ErrInvalidNamespace`, `ErrNotFound`, `ErrInvalidManifest`, `ErrFetchFailed`, `ErrStateViolation`. |
<<<<<<< HEAD
| `Remove(ctx, ns)` | `lifecycle.Remove` → `runtime.GetState`, `lifecycle.Dependents`, `arrow.Remove` | Refuses if state is active (`ArrowState.IsActive()`), any other arrow needs this version or keeps it for its files (§2.4), or the removal of its folder can't be written down ([vault.md](vault.md) §7.4). | `ErrStateViolation`, `ErrDependentsExist`, `ErrNotFound`, `ErrWorkDirUnavailable`, `vault.ErrFoldersUnreadable`. |
| `Switch(ctx, ns, selector, userVars)` | `lifecycle.Switch` | Rejects reserved variables. Puts the switch in the queue and answers with the job, or renames a row nothing is installed from (§8.2). | `ErrInvalidNamespace`, `ErrNotFound`, `ErrAlreadyExists`, `ErrArrowRunning`, `ErrMethodRunning`, `ErrStateViolation`, `ErrVersionNeeded`, `ErrFetchFailed`, and those of an update. |
=======
| `Remove(ctx, ns)` | `graph.ExtensionsOf`, `arrow.List` → `runtime.GetState` → `graph.HasDependents` → `lifecycle.Withdraw` → `arrow.Remove` | Refuses if state is active (`ArrowState.IsActive()`), if the arrow or an extension of it is installed, or if any other arrow depends on this one. An installed arrow whose last run is a failed uninstall may go. With the last version of the arrow in the library, the row of everything that extends it is removed first, linked or not. While another version stays, no extension goes, and those that were linked to this one lose their link (`usecases/internal/rowremoval`). | `ErrStateViolation`, `ErrArrowInstalled`, `ErrDependentsExist`, `ErrNotFound`. |
>>>>>>> 0bde1c23
| `Update(ctx, ns)` | `lifecycle.Recheck` → `arrow.ResolveCatalogued`, `arrow.Get`, `arrow.CheckAvailable`, `runtime.GetState`, `arrow.Advance`, `graph.DiffDeps` | Re-resolves the selector and records `Available`. Nothing ahead: empty result. An installed row stays where it is and the result carries `Available` — only the runtime update runs update steps. A row nothing is installed from is advanced at once and the result is the dep diff `UpdateResult{AddedDeps, RemovedFromManifest, ConstrainedDeps}`. | `ErrNotFound`, `ErrFetchFailed`, `ErrStateViolation`. |
| `List(ctx, userInstalled)` | `arrow.List` → `runtime.GetState` per version | Hydrates each version's `State` from the runtime aggregate. Each entry also says which platforms its targets cover, sorted, and the stars its row holds. | — |
| `Get(ctx, ns)` | `arrow.Get` | Bare metadata fetch of the row `ns` names: exactly that identity when it carries a ref (another row of the same repository is never substituted), the preferred row when it has none. | `ErrNotFound`. |
| `GetDetail(ctx, ns)` | `arrow.GetDetail` → `runtime.GetRuntime` → `lifecycle.Methods` | Merges runtime state, active execution, last return and what the arrow can do into the detail view. The runtime is read with the namespace of the row that was found, never with the caller's: a caller may leave out the ref, and a runtime is only known by its full name. | `ErrNotFound`. |
| `MeasureUsage(ctx, ns)` | `arrow.MeasureUsage` | Counts the arrow's folder now. Stores nothing. | `ErrNotFound`, `ErrStateViolation` when nothing is installed. |
| `GetManifest(ctx, ns)` | `arrow.ResolveManifest` | Returns the manifest as its author wrote it; a refless namespace resolves to the catalogued row, or the way an add would when uncatalogued. | `ErrNotFound`, `ErrFetchFailed`. |
| `Seed(ctx, ns, data)` | `arrow.Adopt` | Adopts the posted manifest as a pin of `ns`'s own ref (`Resolved{Ref: ns.Ref()}`, no commit). Seeding the same identity again replaces its manifest. | `ErrInvalidNamespace`, `ErrInvalidManifest`. |
| `ValidateManifest(ctx, data)` | `arrow.ValidateManifest` | Returns `ValidationResult` with supported/unsupported platforms. | — |

### 3.2 RuntimeUsecase — `usecases/runtime.go`

The execution lifecycle surface. Each verb rejects reserved variables and hands the rest to the `lifecycle` repository (`repositories/lifecycle`), which composes the `arrow`, `runtime` and `graph` repositories through interfaces it declares itself; the table below describes what the lifecycle does. `GetRuntime` and `ListRuntimes` read the `arrow` and `runtime` repositories directly.

| Method | Engines / repositories | Behaviour | Errors |
|--------|------------------------|-----------|--------|
| `Install(ctx, ns, userVars)` | `arrow.ResolveCatalogued`, `lifecycle.Install`, `downloadqueue.Enqueue` | Marks the arrow as wanted, plans the install and puts a job in the queue. Answers with the job. An arrow with an unfinished job gets that job again, and an installed one gets none. The carrying out is in §8. | `ErrNotFound`, `ErrFetchFailed`, `ErrStateViolation`, `ErrPortTaken`, `ErrMissingVariable`. A later failure is on the job. |
| `Update(ctx, ns, userVars)` | `lifecycle.Update`, `arrow.CheckAvailable`, `arrow.FetchTarget`, `runtime.Prepare`, `downloadqueue.Enqueue` | The same for an update: re-resolve and record `Available`; nothing ahead means no job. The app keeps running until the job's steps start. An update is refused before anything is read while a method runs beside the arrow, and its job fails when the arrow's program doesn't end. | `ErrNotFound`, `ErrFetchFailed`, `ErrStateViolation`, `ErrMethodRunning`, `ErrPortTaken`, `ErrMissingVariable`, `ErrPlatformNotSupported`. |
<<<<<<< HEAD
| `Uninstall(ctx, ns, userVars)` | `lifecycle.Dependents`, `runtime.Prepare`, `runtime.BeginUninstall` | Refuses if any other arrow needs this version of it or keeps it for its files (§2.4). Cancels a job that is still waiting or downloading; one whose steps run refuses it. The `runtime.ended.<ns>` reaction (`onUninstallEnded`) handles cascading orphan cleanup of non-user-installed deps. | `ErrDependentsExist`, `ErrStateViolation`. |
| `Execute(ctx, ns, method, userVars)` | `runtime.BeginExecution` | Runs `execute` or a custom method; a custom one on a running arrow runs beside it (§2.2). `_install` goes to `Install`, `_update` to `Update`, `_stop` to `Stop` and `_uninstall` to `Uninstall`. `_execute` starts the arrow's services first (see [Services](#services)). | `ErrStateViolation`, `ErrMethodRunning`, `ErrServiceFailed`, `ErrPortTaken`, `ErrMissingVariable`. |
| `Stop(ctx, ns)` | `arrow.ResolveCatalogued`, `runtime.BeginStop` | Accepted when the stop is recorded. How it ended is in `last_return` of the event that follows. When the arrow's folder can't be had, the stop steps run with what the run recorded; when it recorded nothing they are skipped and the program is asked to quit ([vault.md §7](vault.md)). | `ErrStateViolation`. |
=======
| `Uninstall(ctx, ns, userVars)` | `graph.HasDependents`, `runtime.Prepare`, `graph.ExtensionsOf`, `runtime.BeginUninstall` | Refuses if any other installed arrow depends on `ns`. Cancels a job that is still waiting or downloading; one whose steps run refuses it. Uninstalls the arrow's extensions first and answers when the arrow itself begins (see [§9.1](#91-an-arrow-with-extensions)). The `runtime.ended.<ns>` reaction (`onUninstallEnded`) handles cascading orphan cleanup of non-user-installed deps. | `ErrDependentsExist`, `ErrStateViolation`, `ErrExtensionRemovalFailed`. |
| `Execute(ctx, ns, method, userVars)` | `runtime.BeginExecution` | Runs `execute` or a custom method. `_update` goes to `Update`. `_execute` starts the arrow's services first (see [Services](#services)). On a running arrow a custom method runs beside it (§2.2). | `ErrStateViolation`, `ErrMethodRunning`, `ErrServiceFailed`, `ErrPortTaken`, `ErrMissingVariable`. |
| `Stop(ctx, ns)` | `arrow.ResolveCatalogued`, `runtime.BeginStop` | Accepted when the stop is recorded. How it ended is in `last_return` of the event that follows. | `ErrStateViolation`. |
>>>>>>> 0bde1c23
| `RuntimeExists(ctx, ns)` | `runtime.RuntimeExists` | — | — |
| `Reset(ctx, ns)` | `runtime.GetRuntime`, `runtime.Forget` | Forgets the runtime with its output, which clears one that is stuck, releases its ports, and stops the services only it needed. No run ends here, so nothing else would stop them. The catalog row stays. Refused while a method runs beside the arrow, because that method would go on without a row. | `ErrMethodRunning`. |
| `Start(ctx)` | `runtime.Start`, `lifecycle.StopUnneededServices` | Triggers `RecoverTransients`, then stops the services whose arrow ended with the last Core. Each process that recovery ends later is told to `lifecycle.OnEndedLate`, which wakes the job runner and looks at the services again. A dependency whose uninstall was cut off and that is `absent` now is told to `lifecycle.OnTakenAway` once every row was looked at: it takes away what only that arrow needed, as the end of an uninstall does, and the manifest kept for it. That it is still to be done is on the row (`NeedsLeft`). `TakeNeeds` takes it off once every one of them is gone, is being uninstalled or stays for a reason; while one still has to stop first, or refused, it stays on the row and the next start looks again. A row that couldn't be read for a moment, or an end that couldn't be written, is kept with what failed, and only that is done again: whenever the job runner wakes (`runtime.ResumeRecovery`), and before any order for that arrow, which waits while it is under way. A stamp the catalog refuses, because the arrow isn't in it, doesn't keep the end from being written. The same store (`later.Unsettled`, owned by the recovery) takes what a run can't write while Core works: its end, the word that a stopped run is over, a program that couldn't be ended, the end of a method beside it, and the stamp in the catalog. It wakes the job runner, which tries again with its growing pause. A reset and a removal settle the row first as well, and a kept end whose run has left the row stamps nothing. When the arrow is forgotten, what was kept for it is dropped. Called by `app.Container.Start`. | — |
| `Settling(ns)` | `lifecycle.Settling` | True from the moment an update of `ns` begins until its commit has landed or been given up, including after its steps ended while the runtime already reads `ready`/`outdated`. Surfaced as `settling` on `GET /v0/runtime` reads; the CLI never idle-stops a daemon with a settling row. | — |
| `Drain(ctx)` | `lifecycle.Drain` | Refuses every later update commit and waits for the ones in flight. When `ctx` ends first it aborts them and returns the context error: those rows stay outdated and their next update runs again. Called by `app.Container.Shutdown` (and `DrainUpdates`) before any aggregate drains. | context error on timeout. |
| `Shutdown(ctx)` | `runtime.Shutdown` | Drains in-flight executions, then shuts down Asynx. Called by `app.Container.Shutdown`. | — |

What else the lifecycle answers:

- **`Reset`** forgets the runtime aggregate, for one that is stuck in a transient state. The catalog row stays, so the arrow can be installed again.
- **`HoldBadge`** tells a version check to leave the badge of a row alone while it settles, because the row still names the target that is about to be stamped. The check is remembered, and the settling derives the badge again for it.
- **`UpdateTarget`** is the target the update in flight began toward: the release its run builds, whatever a check records since.
- **`Dependents`** is who keeps a person from uninstalling or removing a version (§2.4). `Uninstall` and `Remove` hold one lock from that question until the uninstall has begun or the row is gone, so of the last two versions one stays.
- **`EnterName`**, **`UseName`** and **`EnterNeeds`** let a request work on a row, use it, or write a row that names it, and refuse it while a switch holds the name (§8.2). Every verb goes through one of them, and so does the arrow repository (`GuardNames`). `Settling` and `HoldBadge` are true for a held name too.
- **`Recheck`** resolves again what is ahead of a row. One that isn't installed is advanced in the catalog. An installed one stays, since only an update runs the steps that move it.

#### Reactive callbacks subscribed by the lifecycle

`repositories.New` starts them through `wireLifecycle` (`lifecycle.Start`); no usecase subscribes to anything.

| Source event | Handler | Behaviour |
|--------------|---------|-----------|
| `runtime.ended.*` | `lifecycle/internal/deps` `OnRuntimeEnded` | Stops the services nothing needs any more, then dispatches on `LastReturn.Method` (the end of a run that a switch began goes to the switch and not to the settling, `update_end.go`): `_stop` uninstalls the arrow if it was a dependency nothing installed needs; `_uninstall`, when it succeeded, runs orphan cleanup of non-user-installed deps; `_update` closes the update bracket (`lifecycle/internal/settle` `OnUpdateEnded`): on success, and only if the target ref still stands at the target commit, `arrow.Advance` then `runtime.ReconcileVersionBadge`, detached from the handler but tracked so a graceful shutdown waits for it (`Drain`); otherwise nothing is stamped. quiver.core's own row is skipped — its relaunched build adopts its new state on boot. |

#### Services

An arrow's services run while it runs. `lifecycle/internal/service/services.go` starts and stops them, and nothing else does: installing, updating and switching only install them.

| Moment | What happens |
|---|---|
| `_execute` | The arrow's state is checked first, and that its run can be assembled: every variable is given and every port number can be had (`runtime.CheckExecution`). So a start that is refused starts no service. Then every service is started, each after its own, and then the arrow. A tool isn't running, so the services a tool names aren't started. |
| A service already runs, or is `detached` | Left as it is. |
| It is stopping | The start waits until it has left that state, however it does: by ending, by a reset, by recovery, or because its stop failed. In that last case it runs again and is left as it is. The caller giving up ends the wait too (`runtime.AwaitStopped`). |
| It runs one of its own methods, or is being installed or updated | `ErrServiceFailed` at once. |
| It can't be started, or isn't installed | The arrow isn't started. The answer is `ErrServiceFailed` with the service's name, and the services started for this are stopped again. |
| The arrow can't begin, or ends at once | The same: its services are stopped again. |
| Any run ends, a runtime is reset, or Core has recovered its rows | Every running service that Quiver started is stopped, unless an arrow that names it is `running`, `stopping`, `draining` or `detached`. An arrow that is stopping counts, so its stop steps can still use the service. |
| The stop of a service failed | It runs on, still as a service. It isn't asked again at once, which would never end, but the next time any run ends. |
| A person started the service | It is never stopped here. `Execution.Service` tells the two apart. |

While an arrow is being started, every service it will need is held, and a held service isn't stopped. Without that, a run that ends elsewhere could stop a service whose arrow hasn't begun yet. Holds are counted, because two arrows can start at the same moment, and are only in memory. One lock covers each decision to start or stop a service. It is never held while something is waited for.

What can't be read is kept: a service is stopped only when it is certain that nothing needs it.

#### What an arrow can do

`lifecycle.Methods` gives install, update, execute, stop and uninstall as far as the arrow has them, and then its custom methods in the manifest's order. `_execute` is there when the arrow is startable ([domain.md](domain.md)), `_stop` when there is something to run. `runtime.Methods` fills each one's consent with the ports a run of it would open, from the same function the run itself uses. Starting an arrow also starts its services, so their ports are added to `_execute`, each with the arrow it belongs to. A service that isn't startable adds none, because it can't be started. One that runs already is named too, so the answer doesn't depend on the moment. Before the arrow is installed only its own ports are named, because its services may not have a manifest here yet. When the services can't be read, only its own ports are named too, and the reason is logged: the arrow's detail never fails because of a service.

### 3.3 CollectionUsecase — `usecases/collection.go`

Lightweight catalog of curated arrow lists. Composes `collection` repository, `arrow` repository (for cache seeding), and the `manifold` + `vault` engines.

| Method | Behaviour | Errors |
|--------|-----------|--------|
| `Follow(ctx, ns)` | Resolves the collection manifest, then reads each member once, which warms the vault cache and never writes the catalog: a local member with `arrow.ResolveManifest`, since it lives in the repository the person named, any other with `arrow.ResolveFoundManifest`. A member that fails is recorded in `coll.FailedArrows` and leaves the rest. Finally sends `FollowCollection`. | `ErrNotFound`, `ErrAlreadyExists`. |
| `Unfollow(ctx, ns)` | `collection.Unfollow` (Forget + Vault delete). | `ErrNotFound`. |
| `Get(ctx, ns)` | Resolves via `collection.Get` (Asynx → Vault → Manifold). Reads every member as `Follow` does, those in `FailedArrows` too, to populate name/description in the DTO; the member's ref rides on its namespace and needs no lookup. | `ErrNotFound`. |
| `List(ctx, followed)` | Returns followed collections from the Bolt store; when `followed == nil` or `false`, also lists unfollowed-but-cached collections via `vault.ListCachedCollections`. | — |
| `Seed(ctx, ns, data)` | Parses the collection manifest with `manifold.ParseCollection` and writes to Vault. | `ErrInvalidManifest`. |
| `GetManifest(ctx, ns)` | Returns a JSON-serialised view of namespace + meta + arrow namespaces. | `ErrNotFound`. |
| `ValidateManifest(ctx, data)` | Calls `manifold.ParseCollection` and returns a `ValidationResult` with field-level errors when ruleset validation fails. | — |

### 3.4 HomeUsecase — `usecases/home.go`

Composes the `recommendation` repository. Present only when discovery is (`usecases.Container.Home` is nil otherwise and the routes answer 503).

| Method | Behaviour |
|--------|-----------|
| `Home(ctx)` | Returns every configured shelf from the snapshot as `models.Home{Shelves, Refreshing}`. Each arrow is a `models.SearchResult` built the way a vault-sourced search result is, with the snapshot's stars and source; an arrow the catalog holds is `Installed` with no provenance. Offline; never reaches a host. |
| `Refresh(ctx)` | Asks the repository to refresh in the background and returns at once, joining a refresh already running. |

### 3.5 OutputUsecase — `usecases/output.go`

What an arrow's methods printed. It finds the row an address reaches, as `GetRuntime` does, and hands the rest to the runtime repository.

| Method | Behaviour | Errors |
|--------|-----------|--------|
| `Read(ctx, ns, method, lines)` | The last lines of the method's newest run. | `ErrNotFound`, `ErrOutputNotFound`. |
| `Follow(ctx, ns, method, lines)` | The same lines, then what is printed after them until the run ends. The feed says whether it ended with the run or was cut off. | `ErrNotFound`, `ErrOutputNotFound`. |

### 3.6 SystemUsecase — `usecases/system.go`

| Method | Behaviour | Errors |
|--------|-----------|--------|
| `Shutdown(ctx)` | Asks the daemon to stop and returns the process to wait for. | `ErrStateViolation` when the daemon was built without a way to stop itself. |
| `Platform(ctx)` | Returns `domain.CurrentOS()`, the machine the daemon runs on. | — |

---

### 3.5 DownloadUsecase — `usecases/download.go`

One call for each route of `/v0/download`: `Queue`, `Pause`, `Resume`, `Move`, `Cancel`, `ClearFinished`. Each goes straight to the `downloadqueue` repository, and the job runner sees the change and acts on it. Only `Cancel` goes through `lifecycle.CancelJob`, which ends the steps of a switch that is running (§8.2).

---

## 4. Variable resolution

Variable resolution happens inside the runtime repository's assembler — specifically `repositories/runtime/internal/assembler/internal/variables.go`. It is invoked from every `Begin*` method during `assembler.Assemble`.

The assembler builds the variable map in six priority layers (later layers win):

| Layer | Source | Provided by |
|-------|--------|-------------|
| 1 | Built-ins | `INSTALL_PATH` and `WORKDIR` from `vault.WorkDir(ns)`; `ARROW_NAMESPACE` from the namespace; `REF` from the target ref during `_update`, else `Resolved.Ref`, else the namespace ref; `PLATFORM` from the configured `domain.OS`; the interface socket when a step of this run serves one. |
| 2 | Dep built-ins + named exports | For each `Tool` and `Service` edge in the OS target: `<dep>.INSTALL_PATH` from `vault.WorkDir(depNs)`, plus every entry in the dep target's `Exports` map (relative paths anchored to the dep's `INSTALL_PATH`). |
| 3 | Manifest defaults | `arrow.Variables[].Default`. |
| 4 | Stored vars | `runtime.LastReturn.Variables` from the previous execution, without what is computed for each run and without a variable that has no default. |
| 5 | User overrides | `userVars` passed by the API caller, without the built-ins and without the declared ports. |
| 6 | Ports | `netbridge.Reserve` for the ports this method uses and for those the caller gave a number, then the number of every port the arrow holds, under its name. A required port without a number stops the assembly; an optional one is left out and logged. |

A stop whose folder can't be used takes none of the layers. It has the variables and the folder that the run it stops recorded (`RunOrder.Recorded`, `recorded_variables.go`), under the rule below.

After all layers merge, the assembler refuses an execution that misses a declared variable **its own steps use** (`ErrMissingVariable`). It asks only for those: demanding every variable of the arrow would block an uninstall for a value only the install reads.

#### An extension's run

An arrow whose manifest has `extends` is an extension, and `assembler/extension_run.go` treats its runs differently. An ordinary arrow never comes there.

`${PARENT_PATH}` is the folder of the row it is installed in (`graph.ParentOf`). It is there for every method, also when that row is already gone.

Before install, update, start or a custom method the assembler asks two things. Every way to begin a run goes through it, so nothing goes around them:

| Question | Refusal |
|---|---|
| Is the recorded parent installed, and not on its way out? | `ErrExtensionParentMissing` |
| Does that parent accept this manifest (`extensionfit.ExtensionFit`)? An update is asked with its new manifest | `ErrExtensionNotAccepted` |

A command is a text for the shell, and a git tag may hold `;` or `$(`. So `${REF}`, `${ARROW_NAMESPACE}` and the values of dependencies are filled in only if they are plain: letters, digits and `. _ - + / @ : =`, without a hyphen in front (`plainvalue.PlainValue`). When one isn't, the same methods are refused with `ErrExtensionNotAccepted` and the rule `value_not_plain`. A value counts only when a `run` step of the method names it. A name Quiver knows that has no value counts as one that isn't plain: a port without a number, a value a dependency doesn't export, or `${ARROW_APP}`, which is only known when the step begins (`run.knows`). A name Quiver doesn't know belongs to the shell, as in the step of any other arrow, and is no reason to refuse: `${HOME}`, and also `${REF:-x}`, which is a text for the shell and gets nothing from Quiver. A name inside such a text, as in `${CACHE:-${INSTALL_PATH}}`, is one of Quiver's again. The folder of an arrow counts too (`${INSTALL_PATH}`, `${PARENT_PATH}`, a dependency's), because its name holds the selector. Only its place below the vault's folder is looked at, not where the user keeps that, and `%XX` or the digest of a cut name, which Core wrote itself, are plain (`plainvalue.PlainFolder`). When a value is a path inside such a folder, the part below it has to be plain as well.

Stop and uninstall are never refused, and every step of theirs runs: an extension can always go, also when its parent is uninstalled. In a `run` step such a name stays as it is written, and the program gets the text `${REF}`. The assembler writes those names on the step (`RunStep.AsWritten`) and the log says which step and which name (`ResolvedExecution.Unfilled`, logged by `launch`). `wizard/internal/step/run/command_text.go` leaves the name in the command and sets it to its own text in the environment of that step, `REF=${REF}`. So the shell puts that text in its place wherever it stands, and a second shell in the command does the same for a name a shell takes. A name no shell takes, such as `${host/user/name.VALUE}`, is written as `${QUIVER_TEXT_0}`, a variable that holds its text; in single quotes and behind a backslash the program sees that variable's name instead. A second shell that reads the text `${host/user/name.VALUE}` itself, as in `sh -c "echo ${...}"`, ends with an error. What the shell does with more than a name is its own: with `REF` in the environment `${REF:+x}` is `x`. `cmd.exe` doesn't read `${REF}`, so there it is only not replaced. The other steps get the value as it is, because no shell reads it.

Why some values of the previous execution aren't carried on:

- A built-in, or a dependency's `<namespace>.<name>`, is a fact of one run. A row that has advanced since, or a failed update, must not lend its `${REF}` to another release's steps.
- A variable without a default has to be answered each time. A remembered answer would let a second update install the first one's file without asking.

A port is read from netbridge instead of the previous execution, because the arrow holds it. A method that runs beside a server gets the number that server listens on, and an arrow that was never told a port by a run still knows it.

A number the caller gives under a port's name isn't a variable but a wish to the reservation, which moves to it. So the number the steps are told is always the one that is opened. The run is refused before any step when it can't be had:

| The caller gave | Answer |
|---|---|
| Nothing, or an empty text | The port keeps the number it has. When another program listens on that one now while the arrow is idle, `ErrPortTaken`, with the port's name and number: it never moves by itself |
| A number another arrow or name holds, or on which a program listens | `ErrPortTaken`, with the port's name and number |
| Any number, or none, when this version uses another protocol for the port and the router hasn't closed the arrow's own earlier opening of that number yet | `ErrPortTaken`, with the port's name and number. The sentence says that it isn't closed yet, not that it is in use |
| Something that is no number from 1 to 65535 | `ErrInvalidConfig` |
| Any number, while a run of the arrow uses that port | The port keeps its number, and the method is told that one |
| Any number, or none, for `_stop` or `_uninstall` | The port keeps its number, whoever listens on it: neither opens a port |

An install and an update are checked when they are asked for (`runtime.Prepare`): the platform, the numbers given for the ports, and the values the steps need. An update is checked against the target's manifest, and once more after its download, before the running arrow is stopped. So a mistyped number or a forgotten value doesn't leave a server down, and nothing is downloaded for a run that can't begin. The check reserves no port and makes no folder. The platform and the steps come from the same code that assembles the run. A value counts only when this request gives it: one from an earlier run isn't carried forward to a variable without a default, and the stop in between would replace that run as the last one anyway. Quiver's own variables and the ports are never missing.

A workdir the vault can't give is fatal, except for the stop above: the steps would run in the daemon's own directory.

The resolved map is attached to the `Begin*` command and flows through to the wizard via the runtime aggregate's `Execution.Variables`.

---

## 5. Crash recovery

`RuntimeUsecase.Start(ctx)` — invoked by `app.Container.Start` from the host process — delegates to `runtime.Start(ctx)`, which calls `RecoverTransients` (see §2.2). Recovery is best-effort: per-arrow failures log a warning and continue.

The download queue recovers after it (`lifecycle.RecoverJobs`, `jobrunner/recovery.go`), for every arrow alike and before the running build adopts its own row ([versioning.md §10.2](manifests/v0/versioning.md)). The runner starts after that (`lifecycle.StartJobs`):

| The job was | On the next start |
|---|---|
| `queued` | still queued, in the same place |
| `downloading` | queued at the front, and continues from its partial file |
| `installing` | If the arrow's `LastJobReturn` has the job's id and succeeded, an update first records the job's target on the row, with the manifest that was cached for it or kept in the job's folder, without asking the git host, and the job is `done`. Otherwise the manifest of the installed version, which an update keeps in its folder, is put back on the row without asking the git host, the badge is re-derived, and the job is `failed` with the reason written on it (`Reason`), or with `interrupted` when there is none. The manifest is put back before the server listens, but how the job of an update that was cut off ended is written only after that (`GoOnWithJobs`), and its row decides: when the row is at the very ref and commit the job was to bring, the job is `done`. An update that hands over to a new Core is cut off that way, and the new Core has adopted its own version by then. A row moves nowhere else without a run that ended well, so the job of any other arrow that was cut off is `failed`. |
| `installing`, of a switch | Both names are held at once, and that its steps ended well is written on the job (`Stepped`) if they did. The job goes on after the server listens (`GoOnWithJobs`), because a folder is never moved while Core starts, or when the same switch is asked again. Before that, renames of rows with nothing installed that were cut off are finished (§8.2). Steps that ended well: the moves of §8.2 are done again from the first. Any other end: what was installed only for the switch is taken away again, the names are let go, and the job is `failed` with its `Reason`, or with `interrupted`. No move had begun |
| of a verb or a stage this version doesn't know | `failed` |

The runner always starts. What can't be written here is logged for that job, and the others go on.

A damaged `downloads.db` doesn't stop Core. `adapter.New` checks the file, and a file that isn't sound, or that holds facts nobody can decode, is renamed to `downloads.db.damaged-<time>` with a line in the log, so a second one never replaces the first. The queue starts empty. The arrows and what is installed aren't in that file. A file that can't be read for another reason (it is locked, or the disk doesn't answer) isn't damaged: Core says so and doesn't start, and the file stays.

<<<<<<< HEAD
A job is concluded, and a manifest is put back, only once no arrow has a run of that job on its row any more (`runtime.JobRuns`): neither the job's own arrow nor a dependency it was installing. A step that outlived Core is ended in the background after the start ([runtime.md § After a restart](runtime.md#after-a-restart)), and until then its row stays `updating`, `installing` or `uninstalling` and the job `installing`. The end of that process wakes the runner (`Lifecycle.OnEndedLate`), which then concludes the job. A job that waits meanwhile for an arrow whose install was cut off that way installs it itself. If the step can't be ended, its install has failed, and so has the job that waits for it (`dependency_failed`). The row remembers that program (`ArrowRuntime.Unended`), and until that very process is gone nothing begins on the arrow and it can't be reset or removed: every order for it, an order to install an arrow that needs it, and a job that comes to install it are refused with `program_left`, which names a process of the program that lives (`wizard.Living` asks for the whole program, not for its first process alone). An update of an arrow that needs it is accepted, and its job fails with `program_left` if it comes to install it. A step whose program outlives its kill while Core runs, after its timeout or a cancel, is remembered in the same way (the wizard's `unended` event). So nothing installs over a program that still writes into the folder. What runs for a job is asked of every row (`runtime.JobRuns`), and a row that can't be read counts only when it is the job's own arrow or one it needs (`lifecycle/internal/leftover`); any other is logged. A job whose own row can be read, holds no run of this job and says that its last run of a job succeeded for it (`LastJobReturn`, which a later start leaves alone) is recorded as done, whatever else can't be read. A switch is looked at in the same way under both its names (`Job.Names`), by the runner's own loop; what concludes it runs beside the loop and is begun only when no step of it lives any more. For the others the job's own arrow is asked first. When what it needs can't be known, any row that can't be read may be one of them: a row nobody can decode then ends the job with `state_unreadable`, which names it, and with no such row left the job is concluded. So no job waits for a manifest. An entry of the ledger that failed keeps its own pause, which doubles up to a minute: a wake for another reason doesn't try it earlier. An entry that waits for a step to end is asked at every wake. A cancel or a removal by a person asks for more: every row must be readable or beyond reading, and no step of the job may run (`leftover.Running`), or it is refused and names whose step runs. The look and the end happen in one turn, in which no install or update of that job begins (`lifecycle/turned_runtime.go`); other jobs go on, and whoever gives up waits no longer.
=======
A job is concluded, and a manifest is put back, only once no arrow has a run of that job on its row any more (`runtime.JobRuns`): neither the job's own arrow nor a dependency it was installing. A step that outlived Core is ended in the background after the start ([runtime.md § After a restart](runtime.md#after-a-restart)), and until then its row stays `updating`, `installing` or `uninstalling` and the job `installing`. The end of that process wakes the runner (`Lifecycle.OnEndedLate`), which then concludes the job. A job that waits meanwhile for an arrow whose install was cut off that way installs it itself. If the step can't be ended, its install has failed, and so has the job that waits for it (`dependency_failed`). The row remembers that program (`ArrowRuntime.Unended`), and until that very process is gone nothing begins on the arrow and it can't be reset or removed: every order for it, an order to install an arrow that needs it, and a job that comes to install it are refused with `program_left`, which names a process of the program that lives (`wizard.Living` asks for the whole program, not for its first process alone). An update of an arrow that needs it is accepted, and its job fails with `program_left` if it comes to install it. A step whose program outlives its kill while Core runs, after its timeout or a cancel, is remembered in the same way (the wizard's `unended` event). So nothing installs over a program that still writes into the folder. What runs for a job is asked of every row (`runtime.JobRuns`), and a row that can't be read counts only when it is the job's own arrow or one it needs (`lifecycle/internal/leftover`); any other is logged. A job whose own row can be read, holds no run of this job and says that its last run of a job succeeded for it (`LastJobReturn`, which a later start leaves alone) is recorded as done, whatever else can't be read. For the others the job's own arrow is asked first. When what it needs can't be known, any row that can't be read may be one of them: a row nobody can decode then ends the job with `state_unreadable`, which names it, and with no such row left the job is concluded. So no job waits for a manifest. An entry of the ledger that failed keeps its own pause, which doubles up to a minute: a wake for another reason doesn't try it earlier. An entry that waits for a step to end has no time: it is asked when the end of a program, a change of the queue or an order that gives a job up calls the runner, and when a row that couldn't be written before has been written (`runtime.ResumeRecovery` says so), and not when a family becomes free. Meanwhile the job keeps the turn of its family (§8.1). A cancel or a removal by a person asks for more: every row must be readable or beyond reading, and no step of the job may run (`leftover.Running`), or it is refused and names whose step runs. The look and the end happen in one turn, in which no install or update of a job begins (`lifecycle/turned_runtime.go`).
>>>>>>> 0bde1c23

Such a row is one of two things. The store couldn't be read just now: the job stays open and is asked again. Or nobody can decode what is stored: then the installed manifest is put back, and the job ends as `failed` with `state_unreadable` and the arrow's namespace in `detail`. A switch is undone first, and is asked again as long as that fails; whoever cancels it meanwhile gets its names free (`Retarget.LetGo`). Quiver doesn't know the program of a step such a row stood for, so it can't end it. The person removes the arrow and adds it again: `DELETE /v0/arrow/{ns}` doesn't ask a row it can't read whether the arrow is at rest, nor whether others need it (they get it back with their next install), and `runtime.Forget` erases the row's events (`bind.Erase`), which asynx can't forget because it would have to read them first.

Recovery emits regular events on `Asynx[ArrowRuntime]`, so any subscriber, the WebSocket hub included, sees the rows it changed. A running arrow that is followed again changes nothing and emits nothing.

---

## 6. Hub registration

`app.Hub` (in `hub/hub.go`) implements `WebSocketHub` and fan-outs broadcasts to every registered `Subscriber` (the `Subscriber` interface is implemented by API-version WS handlers in `internal/api/`).

`repositories.Container.RegisterHubProjections(hub)` is called from `container.go` after construction. It wires:

| Asynx topic | Handler | Hub call |
|-------------|---------|----------|
| `runtime.begun.*` | `OnRuntimeBegun` | `BroadcastArrowRuntime(rt)` |
| `runtime.ended.*` | `OnRuntimeEnded` | `BroadcastArrowRuntime(rt)` |
| `runtime.inherited.*` | `OnRuntimeInherited` | `BroadcastArrowRuntime(rt)` |
| `runtime.recovered.*` | `OnRuntimeRecovered` | `BroadcastArrowRuntime(rt)` |
| `runtime.detached.*` | `OnRuntimeDetached` | `BroadcastArrowRuntime(rt)` |
| `runtime.pid_recorded.*` | `OnRuntimePIDRecorded` | `BroadcastArrowRuntime(rt)` |
| `runtime.outdated.*` | `OnRuntimeOutdated` | `BroadcastArrowRuntime(rt)` |
| `runtime.outdated_cleared.*` | `OnRuntimeOutdatedCleared` | `BroadcastArrowRuntime(rt)` |
| `runtime.step_advanced.*` | `OnRuntimeStepAdvanced` | `BroadcastArrowRuntime(rt)` |
| `runtime.side_*` | `OnSideChanged` | `BroadcastArrowRuntime(rt)` |
| `collection.followed` | `OnCollectionFollowed` | `BroadcastCollection(coll)` |
| Collection `OnForget` | `OnCollectionUnfollowed` | `BroadcastCollection({Namespace})` (empty body except namespace) |
| `download.*.local` | `OnChanged` | `BroadcastDownloads({Queue})` |
| — (progress is no event) | `OnProgress` | `BroadcastDownloads({JobID, Progress})` |

Arrow broadcasts are wired separately: the arrow repository registers one subscriber per arrow topic when `arrow.New(... hub)` is constructed (`RegisterReactions` in `repositories/arrow/internal/reactions.go`), which runs the `OnArrow*` callbacks, writes the read model, and then broadcasts. After persisting each `arrow.added.*`, `arrow.retargeted.*`, `arrow.advanced.*`, `arrow.manifest_refreshed.*`, `arrow.installed.*`, `arrow.uninstalled.*`, `arrow.available_checked.*`, `arrow.user_installed.*`, `arrow.last_used.*` event — and after the `OnForget` cleanup — it calls `hub.BroadcastArrow`.

See [subscriptions.md](subscriptions.md) for the broader coordinator/subscription picture and [websocket.md](websocket.md) for DTO shapes.

---

## 7. Container wiring

`app.New(engines, adapters, opts...)` is the single entry point. It:

1. Resolves the home dir (default or via `WithHomeDir`) and computes the store path under it.
2. Builds the Asynx instances (`Arrow`, `ArrowRuntime`, `Collection`, `Queue` and the two of pairing), each with `8` shards and a `1000`-deep queue, backed by the adapter event stores.
3. Opens the shared GORM DB at `<store>/arrows.db` and names the files an earlier release kept collections and devices in (`<store>/collections.db`, `<store>/device_store.db`). Each repository copies its own over and sets the file aside.
4. Creates an in-process `Hub`.
5. Builds `repositories.Container` (`Arrow`, `Runtime`, `Collection`, `Downloads`, `Graph`) and wires their cross-callbacks (`OnArrowAdded` / `OnArrowUpdated` → `Graph.SyncDependencies`; `OnArrowRemoved` → `Graph.RemoveDependencies` + `Graph.UnlinkExtension` + `Runtime.Forget`).
   - The graph gets `Arrow.ResolveManifest`, the vault-aware resolver every other read goes through, so a manifest fetched once also serves the dependency walk.
   - `repositories/lookup.go` holds the questions other repositories are handed instead of the repository or aggregate that answers them: read one arrow, list the catalog, whether it has an arrow, whether anything still depends on one. A catalog that can't be read answers with its error, never with "not known".
   - The arrow and runtime repositories each need something of the other, so each gets functions. `repositories/arrow_options.go` gives the arrow repository its probe (`arrow.ProbeWith`) and the two runtime marks. It is a call on `Add`'s own goroutine and not a reaction to `arrow.added`, which would have to probe inside an asynx worker and could wait on the other instance in a circle.
   - `arrow.KeepUsage` is the reaction that measures an arrow's folder after a run that changed it. It works in the background, because a walk may take long and stores its result on the arrow aggregate, and it is stopped before the arrow store closes.
   - `refresh.ManifestRefresh` (`repositories/runtime/refresh`) is the runtime's `RefreshManifest` hook, made from the arrow catalog. The lifecycle that remembers an update's target is built after the runtime, so `refresh.UpdateTargets` answers "none" until it is set.
   - Discovery needs a manifold to parse with and a vault to write to, and recommendation needs discovery. Without them the field is `nil`, never a half-built one. `recommendation.ConfigFrom` turns the settings into what recommendation takes. Both read their settings once.
6. Calls `repos.RegisterHubProjections(hub)`.
   It also builds `lifecycle` over the arrow, runtime, graph and download queue repositories and wires it (`wireLifecycle`): the arrow repository's version check asks it whether to hold a settling row's badge, and its `OnRuntimeEnded` reaction is subscribed.
7. Builds `usecases.Container` (`Arrow`, `Runtime`, `Collection`, …) over the repositories, `Lifecycle` included. It wires nothing.

```mermaid
flowchart TB
    subgraph App[app.Container]
        UC[usecases.Container]
        Repos[repositories.Container]
        Hub[hub.Hub]
    end

    subgraph Engines[engine.Container]
        Vault[vault]
        Manifold[manifold]
        Wizard[wizard]
        DepTree[deptree]
        Netbridge[netbridge]
    end

    subgraph Adapters[adapter.Container]
        ArrowES[ArrowES]
        RuntimeES[RuntimeES]
        QuiverES[QuiverES]
    end

    UC -->|composes| Repos
    UC -->|broadcasts via| Hub
    Repos -->|axArrow| ArrowES
    Repos -->|axRuntime| RuntimeES
    Repos -->|axCollection| QuiverES
    Repos --> Vault
    Repos --> Manifold
    Repos --> Wizard
    Repos --> DepTree
    Repos --> Netbridge
```

`Container.Shutdown(ctx)` goes in one order, and before the event and snapshot stores close, since a write in flight would land on a closed database. The job runner stops first: a running download ends, keeps its partial file, and is continued on the next start. Its work belongs to a `shutdown.Group`, and the wait for it takes at most half of the time its phase has. Update commits drain next: they write to both aggregates, off either one's queue. Then the repositories shut down. `arrows.db` closes last, here and not in a repository, because the arrow and the graph read models share it and the arrow aggregate's projections feed both. A `New` that fails half way releases what it had opened: the repositories, with the collections database, and the arrows and device handles.

`repositories.Container.Shutdown(ctx)` runs its phases in this order, each with its share of the time that is left when it begins ([architecture.md](architecture.md)), and every one runs even when an earlier one fails:

- **Recommendation**, then **cascade**. The cascade's background work calls `Runtime.Forget`, so it ends before the runtime does.
- **Runtime** before **arrow**. When an install ends, `MarkInstalled` is written first and `EndExecution` after it. With the arrow store closed first, the runtime would become `ready` for an arrow that carries no installed ref, and nothing repairs that. This way it is `EndExecution` that can fail, and the runtime stays in `installing`, which the next start recovers.
- **Downloads** after runtime. The job runner stopped before the repositories did, so the queue only has its last facts to write.
- **Usage** (`arrow.KeepUsage`) before arrow too: no run ends any more, and what is still being measured is ended and waited for before the arrow store closes.
- **Collection** after usage and before arrow. It writes to neither of them.
- **Pairing codes** and **devices** last.

`Container.GoOnWithJobs(ctx)` is called once the server listens. It lets the job runner finish the switches an earlier run left, and write how updates that were cut off ended (§5).

The lifecycle hooks `Container.Start(ctx)` and `Container.Shutdown(ctx)` delegate to the runtime use case so the host process only owns one start / shutdown path.

`Container.Start(ctx)` works in this order, and a failure in it is logged, never fatal, because it must not hold up a self-update that already succeeded:

1. Record the folders an earlier layout put inside one another, then finish the removals an earlier run couldn't (`KeepFolder`, [vault.md §7.3 and §7.4](vault.md)), before anything else can delete a folder.
2. Finish the removals a crash left (`RecoverForgetCascade`).
3. Write the dependency edges of every row from the catalog (`KeepEdge`, §2.4), before anything can ask whether a version is needed.
4. Start the runtime use case, which recovers interrupted runs.
5. Try once more to take away the dependencies an update left (`lifecycle.RetireLeft`). It comes after the recovery, since one that was running or installing couldn't go, and after the edges, which say what is needed.
6. Copy the running binary to its stable place, and only then register this build in the catalog. After a self-update the process may run out of the folder of a `quiver.core` row, and registering removes the rows of earlier builds with their folders: the other way round there could be nothing left to copy, and the next cold start would be the old version again.

---

## 8. Install flow

```mermaid
sequenceDiagram
    participant API as HTTP API
    participant LC as lifecycle
    participant Q as downloadqueue
    participant JR as jobrunner
    participant Run as Runtime repo
    participant Wiz as Wizard

    API->>LC: Install(ns, userVars)
    LC->>LC: plan: catalogued? version? Runtime.Prepare
    LC->>Q: Enqueue(job)
    LC-->>API: job (202)
    Q-->>JR: changed (wakes it)
    JR->>Q: Advance(downloading)
    loop each missing dependency, then the arrow
        JR->>Run: Fetch(order)
        Run->>Wiz: Fetch(request) into the holding folder
        Wiz-->>Q: Report(bytes)
    end
    JR->>LC: is the version still the same?
    JR->>Q: Advance(installing)
    Note over JR: the next job starts to download here
    loop each missing dependency, in order
        JR->>LC: AddDependency, BeginInstall, wait for runtime.ended
    end
    LC->>Run: BeginInstall(order with job id and holding folder)
    Run-->>LC: runtime.ended.<ns>
    JR->>Q: Finish(done or failed)
```

- **Nothing to download:** the version is checked and the job goes straight to `installing`. It doesn't wait for its place in the queue, a pause doesn't hold it unless it had to wait for another arrow of its family (§8.1), and it doesn't wait while the sizes of other jobs are asked.
- **When a job is done.** An update is done only when the arrow's row is recorded. An install of an extension is done only when its parent is marked as wanted; a mark that can't be written is tried again, also after a restart. Until then asking again answers with the same job, and uninstalling or removing the arrow is refused with `download_already_installing`.
- **An arrow has one job of a verb, and one that waits at most.** An update that is asked for when the steps of an install have ended, or while an install job adds what an installed arrow misses, gets a job of its own (`open_jobs.go`). It waits in the queue until the install job is over (`Queue.IsBehindAnother`), and the jobs behind it go on. While such an install job itself still waits, the update is refused with `download_already_installing`.
- **What an install leaves when it is asked for.** First the release and the link are settled, then the arrow is marked as asked for, then the job is queued. What refuses, refuses before the mark. Once the link of an extension is written, or another arrow is known to be able to run, a client that leaves stops nothing.
- **An extension needs its parent first.** Before the job is made, `lifecycle/internal/admission` looks for the installed versions of the arrow it extends. None: `extension_parent_missing`, and Quiver never installs one by itself. Several: the one that accepts the extension, and of two that do, the one used last. If none does, an older release is looked for (below), and without one the refusal has the reasons of the version with the fewest. The dependencies of that release are resolved, the link is written, the run is prepared, and only then the row moves to the release. When the run is refused, the link is put back, so a refusal changes nothing: the extension isn't marked as asked for, keeps its release and its link. The link stands before the job is queued, so removing the parent finds a waiting job. When the files are here, both are chosen again, so a newer release that fits by then is taken too, and the job is planned anew when that is another one. A parent that refuses the release while its files are asked for leads to the same choice. The parent is marked as asked for by the user when the extension is installed (`lifecycle/internal/keeping`), and not before, so a cancelled or failed install leaves no more than the link. An extension that is installed or has a job keeps its parent from the orphan clean-up meanwhile. Asking again for an installed extension never moves it.
- **The newest release of an extension that fits.** When the newest release of a channel or a constraint isn't accepted, up to 10 of its releases are read, newest first (`manifold.Releases`, the arrow store's `NewestAccepted`), and the first that extends the same arrow and is accepted is taken. An add, also of a dependency, asks the versions of the parent in the library; an install asks the installed ones, and an update the one it is installed in. A release without a manifest, or with a broken one, is passed over, at every check. When the installed release isn't listed any more, the ones known to be older than it aren't offered (`manifold.NewerReleases`). The row keeps its selector. `available` names the newest release that is newer and fits, whoever asks (`RecordAvailable`), so an update goes to that one. Without one there is nothing to update to. A pin, a commit and a tag that moves have one release. When none fits, the refusal has the problems of the newest.
- **An extension another arrow names as a tool or a service** isn't installed as its dependency: the job fails with `extension_parent_missing`, whether the parent is installed or not (`deps/install_orders.go`). Only installing the extension itself records its parent. One that is installed already is there for the other arrow like any dependency.
- **An uninstall withdraws the job.** Only once the uninstall can begin, so a refused one leaves the job where it is. The automatic uninstall of a dependency nobody needs does the same.
- **The queue can't be written** (a full disk, for example): the runner keeps the change in memory and tries only the write again, after 1 second and then twice as long each time up to a minute. Neither a change of the queue nor a family that becomes free brings that forward. It never downloads or installs the job again meanwhile.
- **One download at a time.** The next one starts while the previous job installs.
- **The version moved while downloading:** the job is planned once more for the new one (`Replan`). If it moves again it fails with `release_moved`.
- **A wrong checksum:** first the version is checked. If it moved, the job is planned for the new one. If not, the manifest is read again and the job is planned once more. A second failure is `checksum_mismatch`.
- **The git host doesn't answer after the download:** the version and the manifest that were read before count, for an install and for an update. Each question waits 10 seconds at most. The log says so.
- **A dependency another job installs**, now or later in its steps, is neither fetched nor counted by this job. It waits until that dependency is installed or the other job is over, and only then begins its own steps. If the other job didn't install it, the install step fetches the file itself.
- **A dependency that fails** ends the job of an install, an update or a switch with `dependency_failed`, and `detail.namespaces` names the one whose own steps failed, also when it is a dependency of a dependency. An update and a switch write the reason on the job (`Reason`) before they undo anything, so a job that Core's end cut off in between ends with it and not with `interrupted`. The ones before it stay installed, and become orphans when the arrow is uninstalled.
- **The network or the disk fails:** `download_failed`. The files stay, so asking again continues from there.

### 8.1 Update flow

An update never creates a new aggregate. `PATCH /v0/arrow/{ns}` (`ArrowUsecase.Update`) only re-resolves and records `Available`, advancing the row in place when nothing is installed from it, because there are no update steps to run for it. It holds the row's bracket and reads the state again inside, so an install that began meanwhile never gets the manifest the row is leaving. `POST /v0/runtime/{ns}/update` (`RuntimeUsecase.Update`, which answers with the job; `Execute` with `_update` reaches the same one) is the only path that runs update steps. The target's manifest is read without touching the row, its files are downloaded while the app keeps running, and then the job opens a per-row bracket, stops the app, stages the target manifest, runs its `update:` steps, and on success re-resolves the target once more before `arrow.Advance` stamps it. The full sequence, and why a target that moved mid-update is never stamped, is in [manifests/v0/versioning.md §8](manifests/v0/versioning.md).

<<<<<<< HEAD
### 8.2 Switch flow

`POST /v0/arrow/{ns}/switch` (`ArrowUsecase.Switch` → `lifecycle.Switch`) makes an installed arrow another version of itself. It is a job like an update, carried out by `lifecycle/internal/retarget`.

**What refuses it** (`retarget/internal/admission`): the arrow runs or is busy, a method runs beside it, another arrow names this version or keeps it for its files, or the new name is in the library. An arrow that names the repository without a version doesn't refuse it, since the new version satisfies it too. A missing value, a port that is taken and a platform the new version doesn't cover refuse it as they do an update. All of it is asked at the request, and again when the job's turn comes. The job then fails with the code of that rule, and nothing was touched.

**What runs.** The files are downloaded while the arrow stays as it is. Then the job:

1. holds both names (`lifecycle/internal/hold`): it waits for the requests that are inside and refuses every later one for either name. That counts for Core's own steps too: a service isn't started or stopped, an install of another arrow doesn't install one, and a cascade takes nothing away under a held name (`entered_runtime.go`). When the arrow was installed as a dependency and nothing installed needs it any more at the end, because the cascade had to leave it for that reason, it is taken away then;
2. writes what the new version adds as dependencies on the arrow's runtime (`AddedDeps`, [commands.md](commands.md)) and installs them, each with its own first. Until the steps ended these can't be uninstalled;
3. runs the `update:` steps of the new version, or its `install:` steps when it has none, with the new release as `${REF}`, in the arrow's folder and still under the old name;
4. writes on the job that the steps ended well (`Stepped`). From then on the switch only goes forward, whatever the arrow's last return says later. As long as that can't be written it is remembered, and nothing else is done with the job first;
5. waits until the arrow is at rest (`IsAtRest`): nothing of it runs, no method beside it either. An app that was opened outside Quiver counts, so it looks for one first. While something runs, nothing is moved, the old name is lent so the person can start, stop and use the app, and the switch goes on when it has ended (`AwaitRest`, told by the runtime's events and not by a timer). Everything else about either name stays refused, see below. The job says whose app it waits for (`WaitingFor`, `waiting_for` for a client). That is stored, so it is there right after a restart, and it goes when the switch goes on or the job ends. The log says once that it waits and once that it goes on. This waiting has a goroutine of its own, so no other job waits for it;
6. holds the old name again and leaves both names out of the search for opened apps until the last move (`LeaveApps`), so none is taken over in between. Then it reads the manifest of the new version, which the job kept, does the moves, and lets the names go. When it can't be read, nothing is moved yet.

When anything before the moves fails, the row was never touched. What was installed only for the switch is taken away with `Retire`, and the names are let go. Which ones that are stands on the runtime, so it is known after a restart too, also when the new version can't be read any more.

**Who may do what with a name** (`lifecycle/internal/entrance`, over `lifecycle/internal/hold`). One place answers, for the requests of a person, for Core's own steps and for the arrow repository, which asks before it writes a row (`GuardNames`):

| | The steps or the moves run | The switch waits for the app |
|---|---|---|
| Use it (`UseName`): run a method that changes nothing of the arrow, stop it, run it as a service, or need a row that is there without naming its version | refused | free |
| Enter it (`EnterName`): add, install, update, uninstall, remove, reset, or switch from or to it. `_install`, `_update` and `_uninstall` asked for as a method count too | refused | refused |
| Need it (`EnterNeeds`): write a row whose manifest names it, or run an update or a switch to a version that names it | refused | refused |

The new name stays in the first column until the last move. A refusal is `state_violation`. An install, an update and a switch are refused at the request when something they would install needs a held name, also as a dependency of a dependency (`RefuseHeld`). The other way round, an update and a switch are inside the names they need while their steps run, and an install until the rows it needs are written. A switch that wants such a name waits until nobody is inside. Until then a request for the name itself is refused already and a new need still comes in, and only when nobody is inside is the name shut for needs too. So whoever is inside can finish or put back what it changed. Then the switch looks again who needs it. A refusal during the wait says that the app has to be closed, for the new name too. After a restart the names are held again before the server listens. A name counts as the same in capitals.

**Cancelling it** (`lifecycle.CancelJob`, `retarget/internal/stepping`). A switch can be ended from its start until its steps ended well, also while it waits for the install of another job or for the names. `Runtime.EndRuns` ends every run of the job, the install of a dependency too, and waits for them. Once the steps have ended well it is refused, also while the switch waits for the app: the files are the new version's already. Otherwise the arrow's last return decides: steps that ended well in the same moment are followed by the moves, and anything else is undone as after a failure, with the job `cancelled`. As long as it can't be read how the steps ended, nothing is undone and the names stay held; the job runner asks again later.

**The moves** (`retarget/internal/moving`), in this order. Each one does nothing when it is done already:

| | Move | What it is |
|---|---|---|
| 1 | Folder | `vault.Rehome`. The folder keeps its place and its name ([vault.md §7.2](vault.md)) |
| 2 | Ports | `netbridge.Reassign` |
| 3 | Output | `Runtime.RenameOutput`, one method after the other. Under the new name only the output of a method that is about to move there is replaced, so what an earlier try moved stays |
| 4 | State | `Runtime.Inherit`, then the old runtime is forgotten |
| 5 | Row | `Arrow.Retarget` with the release of the job, then `Arrow.Remove` of the old one ([commands.md](commands.md)). The removal orders the folder of the old name and not the one that was moved |
| 6 | Dependencies | `Retire` of what only the old version needed. The names are kept in the job. One that something else needs stays, and one that can't go now is kept in `PendingDepSync` for the next start |

A move that fails is judged (`moving/lasting.go`). When the state can't go because the arrow isn't at rest after all, the moves before it are taken back and all of it is tried again later. Otherwise:

- **It can pass later**, such as a file that is in use or a disk that doesn't answer. It is logged and the moves are tried again from the first, later or when the same switch is asked again. Until then the job stays `installing` and the names stay held. When no state is left under either name, nothing says that the app is closed or what is installed. Then nothing is moved, the job fails with `not_found`, and what the new version added is worked out from the two manifests and taken away.
- **It never can**, such as a new name that keeps files of its own (`work_dir_taken`) or that another arrow took. The moves that are done are undone, in the same order (the state goes last, because forgetting a name gives up its ports and its output), the job ends as `failed` with that error, and the names are let go. The arrow is usable under its old name, which holds its files again. What the steps wrote into the folder stays there, and so do the dependencies they were installed with: from the moment the steps ended well those are `KeptDeps` of the arrow, until an update or another switch of it is done. They are undone from the last to the first. When a move can't be undone yet, nothing is given up: all of it is tried again later. A version that can't be read any more after a restart counts here too, unless the new row is written: that one needs nothing from the host.

Once the new row is written the switch always goes on. The folder is measured again after the last move.

A file whose checksum is wrong gets the one retry an update gets, while it downloads and in the middle of the steps. The manifest of the new version is read again from the host. It replaces the one the job kept and not the one on the row, which still belongs to the old version (`refresh.Switches`, `lifecycle.RefreshSwitch`).

**Where Core can end:**

| Core ends | On the next start |
|---|---|
| While the job waits or downloads | The job is queued again (§5). Nothing was held |
| After it began, before the steps ended well | The job failed with `interrupted`. No move was made, and what was installed only for it goes |
| After the steps ended well, while the app is open | The job still says whose app it waits for and the old name is lent from the start, so the app can be stopped at once. It is waited for again once the server listens |
| After the steps ended well, at any move | The moves are done again from the first, once the server listens |

**Nothing is installed.** There is nothing to run, so there is no job. Once the names are held the queue is asked again: an install that came in between refuses the rename. An uninstall keeps the files in the arrow's folder, so the folder goes to the new name first, and then the row is written under it and the old one is removed. When the row can't be written, the old name gets its folder back. A caller that leaves doesn't stop it half way. If Core ends in the middle, the next start finishes it once the server listens (`FinishRenames`), and so does asking again: with the new row written, the folder goes to it and the old row is removed; without it, the folder goes back to the old name. The first is known by a row whose `SwitchedFrom` is in the library too ([commands.md](commands.md)), the second by a folder whose row isn't in the library while the row it came from is. Names of a job that isn't finished are left to that job. An old arrow that was added or installed again belongs to the person: the mark goes then (`ReleaseName`), and the runtime of the old name is looked at before its row is removed.

**Core's own row** isn't switched this way: `own_switcher.go` writes the channel to the settings, has the row moved and updates it ([versioning.md §10.2](manifests/v0/versioning.md)).
=======
An arrow with extensions is asked about first: each one that is installed or being installed is checked against the target's manifest. If any would stop fitting, the update isn't started and `extension_not_accepted` names them all. It is asked again when the job begins, and then the job fails with that code. The extensions stay as they are and none of their steps run. An extension that doesn't fit the installed version either doesn't hold an update back.

An adoption is a fact and no order: the app that announces itself runs in that version already. So it is never refused because of an extension, and the version and the manifest are recorded. An extension that no longer fits has stopped fitting: every start, install and custom method of it is refused with `extension_not_accepted`, and an update is offered only to a release that fits. It can be stopped and uninstalled as always.

**The turn of a parent.** What changes an arrow with its extensions, and what chooses it as a parent or begins an extension of it, goes one after another (`lifecycle/internal/parentturn`). The job runner takes the turn for an update, and for an install of an extension, from the last check until the job is over; such jobs of all versions of an arrow share one. An uninstall has it until the arrow itself begins to leave, and only what belongs to that version is in its way: its own update, and the jobs of its extensions. A job whose step outlived Core has it from the start on, until that step has ended and the job is concluded.

Nobody waits for it inside a request or while downloading:

- A job whose family is busy stays `queued` and keeps its place. So does an update that drops a dependency which an update that is under way drops too (`ParentTurn.DroppedBy`). The next one that may go on is taken in its place (`jobrunner/internal/gate`), and it can be cancelled, moved and paused like any other. When the turn is given back, the job runner is woken (`ParentTurn.OnFree`) and the job is the next one. One without files to download doesn't wait for the download that runs then, unless the queue is paused.
- The front of the queue is the job that downloads, or the paused one. A job that begins to download moves to the front, and the ones it was taken before stay behind it in their order. A download that runs isn't put back when a family becomes free. If its own family became busy meanwhile, it downloads to its end and waits then.
- "Download now" for a job that has to wait puts it behind the one that downloads or is paused (`lifecycle.MoveJob`). It ends no pause.
- An uninstall is refused at once with `state_violation` while something in its way is updated, installed or uninstalled, and `namespaces` names it. All jobs of the family are asked before the first is cancelled. Those that only wait or download are cancelled. One that is about to begin is cancelled too. The uninstall takes its place before it cancels any, so none of the jobs in its way gets the turn in between, and a second uninstall of the same arrow is refused also while the first one waits. Once an uninstall has begun it goes to its end, also when the client leaves.
- The automatic uninstall of a dependency nobody needs waits in the background, and goes before the jobs too. After an uninstall, the arrow that needed it keeps it on its row until then, so the next start looks again. An update only marks what it drops, and what it installs anew, on the dependency's own row (`Dropped`, `arrow.MarkDropped`), and before the target manifest is staged; if a mark can't be written, the update fails. The mark ends when an installed arrow names the row again, when a person adds or installs it, and when it is uninstalled. When the update fails, whatever made way for the update gets its commands back, what the installed version names loses its mark, and the installed manifest is put back, so nothing was lost. A mark whose names couldn't be given back stays, and the look tries again. Staging a manifest ends no mark, only recording it does. When it is recorded, the marked rows are looked at (`dropping.Dropping`), at the first moment when no job is `installing` and no manifest is still to be put back; the look and the carrying out of a job exclude each other (`Dropping.HoldLook`), so no job finds a dependency that is about to go. A manifest that can't be put back holds the look up until an update or an uninstall has cleared it, or until a later start puts it back. The look is armed by every start of Core, by every update that is recorded or undone, by a marked arrow whose run ends, and by an uninstall that ends. It takes a dependency away at once or not at all. A look that changed nothing arms nothing: one whose family is busy is looked at again when that family's turn is given back, by a job or by an uninstall that waited for it. A job that needs a dependency which is being uninstalled waits for that to end and installs it again. So the order survives a stop of Core at any point: the mark is on the row, or the installed manifest names the dependency still.
- Only marked rows are let go. What nobody names, but no update dropped, stays as it is: an older version installed it, or an install that failed left it. A marked row goes when nobody asked for it, no extension needs it and no installed arrow names it for this system, by a selector that means this row, once its family is free. A row that is only in the library needs nothing; its install brings its dependencies. If something needs the marked row, the mark is taken back, once its names are back as well; while another version holds them it stays marked, and stays installed. The manifests on the rows are asked, and not the table of dependencies, which may lack what couldn't be written to it, and they are asked again in its turn (`keeping.IsNeeded`, the one rule for every automatic uninstall). A name without a selector keeps every version of the library, but not one that an update brought beside another and that isn't recorded yet (`Brought`), so a failed update can take it away. One that runs is stopped first, also when a person started it: starting it isn't asking for it. No other automatic uninstall touches a marked row.
- An extension whose job has the turn can still move to another version of its parent (§8). The link and the job move together, in one step with the handing out of turns (`ParentTurn.Join`): from then on the job is in the way of the new parent's uninstall, and no longer of the former one's. A version that is being uninstalled, or waits for that, is never chosen. When one begins to leave between the choice and the link, the extension chooses again. While an uninstall cancels the job of an extension, that extension stays with its parent (`ParentTurn.WithdrawFrom`): a move waits until the job is cancelled.

The job runner takes the turn before the bracket of a row, never after it, and who holds one never asks for another: a dependency is begun without a turn, and one that is an extension is refused.
>>>>>>> 0bde1c23

---

## 9. Uninstall and orphan cleanup

```mermaid
sequenceDiagram
    participant API as HTTP API
    participant UC as RuntimeUsecase
    participant Graph as Graph repo
    participant Q as downloadqueue
    participant Run as Runtime repo
    participant AxR as Asynx[ArrowRuntime]

    API->>UC: Uninstall(ns, userVars)
    UC->>Graph: who needs ns (§2.4)
    alt dependents exist
        UC-->>API: ErrDependentsExist
    else no dependents
        UC->>Run: Prepare(_uninstall)
        UC->>Q: Cancel(the arrow's job)
        UC->>Run: BeginUninstall(ns, userVars)
        Run->>AxR: send BeginUninstall
        AxR-->>Run: drain → EndExecution(_uninstall)
        AxR->>UC: runtime.ended.<ns> (onUninstallEnded, if it succeeded)
        Note over UC: traverse plan, for each dep:<br/>if no other parent running and<br/>!UserInstalled → cascade
        loop orphan candidates
            alt state in {running, stopping}
                UC->>Run: BeginStop(dep)
            else state == ready
                UC->>Run: BeginUninstall(dep, nil)
            end
        end
    end
```

A dependency that was running is only stopped here. When its stop has ended, `maybeAutoUninstallStopped` uninstalls it if nothing installed needs it.

### 9.1 An arrow with extensions

One request uninstalls an arrow and its extensions. `lifecycle/internal/removal` goes through these steps, in the turn of the arrow, and starts again at the first one after each extension:

1. May the arrow go? If it runs or an arrow other than its extensions needs it, the request is refused and every extension that is still there stays. This is asked once before the turn is taken too, and whether a job of the arrow installs or updates it.
2. Does an arrow other than these extensions need one of them? Then `extension_removal_failed` names it, as uninstalling that extension alone would be refused.
3. Cancel the waiting or downloading jobs of the arrow and of its extensions, and look again which are installed, as one may have ended meanwhile.
4. Stop one extension if it runs, uninstall it, and wait for its end. One that another extension needs goes after that one.

When none is left, the arrow's own uninstall begins and the request is answered. So the request stays open meanwhile, and its answer says whether the arrow began to uninstall. A client that goes away changes nothing: the work goes on, and a shutdown waits for it (`Drain`, half of the time it has) before it stops it. A second request for the same arrow is refused meanwhile, as `state_violation`.

An extension that can't be stopped or uninstalled ends it there: `extension_removal_failed` with that extension in `namespaces`, those that are gone in `removed`, and why in `message`. The arrow stays. Once one is gone, any other refusal has the same code, with the arrow itself in `namespaces`.

The orphan clean-up uninstalls a dependency in its turn as well, and looks again then whether nobody needs it. It runs beside the reaction to the end of a run, which must not wait.

---

## 10. Follow / Unfollow

```mermaid
sequenceDiagram
    participant API as HTTP API
    participant UC as CollectionUsecase
    participant CR as Collection repo
    participant AR as Arrow cache
    participant M as Manifold
    participant V as Vault
    participant AxC as Asynx[Collection]

    API->>UC: Follow(ns)
    UC->>CR: Get(ns)
    CR->>AxC: Get(ns)
    alt not followed yet
        CR->>V: GetCollection(ns)
        alt ErrNotCached / ErrStale
            CR->>M: ResolveCollection(ns)
            CR->>V: PutCollection(ns, coll)
        end
    end
    CR-->>UC: coll
    loop arrow in coll.Arrows
        alt arrow.IsLocal
            UC->>M: ResolveArrowAt(arrow.NS, path)
            UC->>AR: Adopt(arrow.NS, pin, bytes)
        else
            UC->>AR: ResolveFoundManifest(arrow.NS)
        end
    end
    UC->>CR: Follow(ns, coll, failedArrows)
    CR->>AxC: send FollowCollection
    AxC-->>API: collection.followed (via WS hub)
```

`Unfollow` is a straight delete: `axCollection.Forget(ns)` plus `vault.DeleteCollection(ns)`.

---

## 11. Error → HTTP mapping

`apperrors.Describe` gives each sentinel of `internal/app/errors/errors.go` a code, a sentence and a detail. The HTTP layer (not the app layer) adds the status. The table is in [http-api.md](http-api.md) §4.

---

## 12. Key design points

| Decision | Rationale |
|----------|-----------|
| **Repository pattern around Asynx** | Each repository owns one aggregate's commands, projections, and store. The use case layer never sends to Asynx directly, never assembles commands itself. |
| **Variable resolution in the assembler** | Centralised in one file; every Begin\* method goes through `assembler.Assemble`, so install/uninstall/update/execute/stop all share the same resolution logic. |
| **Drain goroutine inside runtime repo** | Wizard events and Asynx commands meet here, not in the use case layer. The use case layer only sees the shape of `Runtime` (commands in, callbacks out). |
| **Crash recovery in runtime repo** | The repository owns the aggregate's transient → stable mapping. `RuntimeUsecase.Start` is a thin delegate. |
| **Reactive cascading in use cases** | Dep install / orphan cleanup is multi-engine — it crosses Arrow and Runtime aggregates and reads the Graph. The use case layer is the only place wired to all three, so cascade logic lives there. |
| **Hub interface in app layer** | API-version handlers depend on `hub.Subscriber`, not the other way around; the app builder can broadcast without importing the API. |
| **One sentinel error file** | The HTTP layer has a single import for status mapping. |
| **Single Asynx config** | Sharding (8) and queue depth (1000) chosen in `container.go::newAsynx` apply uniformly across all three aggregates. |
| **`WorkersPerShard` stays at the asynx default** | One worker per shard deadlocks arrow deletion: a worker of the arrow instance waits in the synchronous `OnArrowRemoved` cascade on a send into the runtime instance, whose only worker waits on a send of its own. More workers make the circular wait rarer, since every worker of the shard has to be blocked, but don't remove it; a forget cascade that doesn't block would. |

### Version drift

`Available` is written by the passive check (`CheckDrift`), which decides from the ref snapshot alone: a periodic sweep over N rows lists refs N times and fetches no manifest. The manifest is read only when the user acts on the target (an update stages it, an install of an absent row or a catalog advance reads it). A target a fetch definitively found no manifest at is recorded in the vault (a not-found marker at the target's ref, for its commit) and is not offered again: the update bracket, when it cannot fetch a target, judges the row again at once, so the target stops being offered right after the first failed update, and a later check skips it until the tag moves or the marker's TTL ends. An add, adoption or preview of that commit answers not found from the marker without a host request; the marker is never written over a cached manifest (a pin's ref is its row's own identity). A rolling tag such as `tip` is a pointer channel whose identity is its own name, so it is never compared against `stable`; a move of it is a new commit on the same ref (see [manifests/v0/versioning.md](manifests/v0/versioning.md)).
