# Quiver — App / Use-Case Layer

## Overview

The app layer is the **orchestration layer** of Quiver core. It is the only layer that composes multiple engines (`vault`, `manifold`, `wizard`, `deptree`, `netbridge`) and the `domain` package together. Engines are independent capabilities: the app layer wires them into the higher-level workflows that the API and CLI consume.

It exposes three top-level use cases — `ArrowUsecase`, `RuntimeUsecase`, `CollectionUsecase` — backed by four repositories that own the Asynx event-sourced aggregates and the projection-derived storage.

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
| `repositories/graph.Graph` | Derived dep-edge table on the shared GORM DB | `manifold`, `deptree` | Topological resolution, reverse-dependency lookup, dep diffing. Kept in sync through the arrow repository's `OnArrowAdded` / `OnArrowUpdated` / `OnArrowRemoved` callbacks. |
| `repositories/recommendation.Recommendation` | Derived snapshot tables on the shared GORM DB (`recommendation_shelves`, `recommendation_entries`); no aggregate | `discovery` (and through it `manifold`, `vault`, the providers), `vault` index | The query-less shelves the desktop home shows: refresh through `discovery.Browse`, atomic per-shelf swap, single-flight scheduler, snapshot reads. Exists only when discovery does. |

### 2.1 Arrow repository

Public methods (selected): `Add`, `AddDependency`, `ResolveRelease` (what a selector would install, writing nothing), `Save` (a whole row, also over one that is there), `Adopt`, `AdoptInstalled`, `Remove`, `Forget`, `Get`, `Exists`, `List`, `GetDetail`, `GetManifest`, `ResolveManifest`, `ResolveFoundManifest`, `ResolveCatalogued`, `Search`, `CheckAvailable`, `CheckVersionNow`, `TargetUnmoved`, `RefreshToTarget`, `Advance`, `ValidateManifest`, `MarkInstalled`, `MarkUninstalled`, `MarkLastUsed`, `MeasureUsage`, `MoveWorkDir`, `ListChannels`, `Shutdown`, plus the `OnArrowAdded` / `OnArrowUpdated` / `OnArrowRemoved` callbacks.

Commands sent (one file each in `internal/commands/`; see [commands.md](commands.md)):

| Command | Event | Notes |
|---------|-------|-------|
| `AddArrow` | `arrow.added.<ns>` | Carries the full manifest plus `DirectInstall` (UserInstalled), `SelectorKind` and the initial `Resolved`. Validation rejects if the aggregate already exists. |
| `SetUserInstalled` | `arrow.user_installed.<ns>` | Promotes an existing dep-installed arrow to user-installed when the user explicitly adds or adopts it. |
| `MarkInstalled` / `MarkUninstalled` | `arrow.installed.<ns>` / `arrow.uninstalled.<ns>` | Stamp / clear `InstalledAt`, sent from the runtime projection after `_install` / `_uninstall` succeeds. |
| `MarkLastUsed` | `arrow.last_used.<ns>` | Stamps `LastUsedAt` after a successful `_execute`. |
| `RecordAvailable` | `arrow.available_checked.<ns>` | Records what a version check found ahead (`Available`), guarded by the `Resolved` it was judged against. |
| `RefreshManifest` | `arrow.manifest_refreshed.<ns>` | Replaces the manifest fields, leaving `Resolved` / `Available` alone. Stages the target manifest for an update. With `Installed` set it is refused unless the row still has that release and nothing is ahead of it, so a draft that is renewed never replaces the manifest an update staged. |
| `AdvanceArrow` | `arrow.advanced.<ns>` | Moves `Resolved` to the target, replaces the manifest with the target's, clears `Available`. The only way a row changes version. |

`Add` resolves the request through `ResolveInstall`: a refless namespace gets its repository's default channel as its selector; any other keeps its ref as the selector, classified once against a ref snapshot and stored as `SelectorKind`. The manifest is fetched at the target commit and cached under the identity, `UserInstalled` is set, and then either `AddArrow` or — if the row already exists — `SetUserInstalled` is sent. `AddDependency` resolves a dependency declaration the same way without setting `UserInstalled`, and leaves an existing row untouched.

`Remove` calls `axArrow.Forget(ns)` — the `OnForget` projection deletes the work-dir from Vault.

`CheckAvailable` re-resolves a row against a fresh snapshot (`manifold.Drift`), records the answer with `RecordAvailable` and reconciles the runtime's version badge from the row. `Advance` and `RefreshToTarget` both fetch the manifest at the target commit (`manifold.ResolveArrowAtCommit`) and replace the vault cache before sending `AdvanceArrow` / `RefreshManifest`. Before a manifest is written on a row, `Add`, `AddDependency`, `Advance`, `RefreshToTarget` and both adoptions ask `manifold.ExtensionFit` whether the arrow it extends accepts it (`advancer.requireAccepted`, [manifests/v0/arrow.md §3.4](manifests/v0/arrow.md)); only putting back the installed release isn't asked about. An install whose newer release is refused that way installs the one the row has. `TargetUnmoved` reports whether a target ref still stands at its commit on the remote. `Adopt` registers manifest bytes the caller holds as already-installed state, offline (see [manifests/v0/versioning.md §10](manifests/v0/versioning.md)). `AdoptInstalled` is its networked front: the store's `ResolveAdoption` settles the identity (sharing `ResolveInstall`'s classification), admits the declared ref against a fresh snapshot (`manifold.Admit`) and fetches the manifest at its commit, then `Adopt` writes it.

`ResolveManifest` answers a catalogued identity (or a refless namespace with a catalogued row) from the row itself: the manifest that row installed, never one refetched at wherever its selector points now. Only an uncatalogued namespace is resolved live, layered: Vault first, then Manifold on `ErrNotCached` / `ErrStale`. Stale entries return cached content if Manifold is unreachable. A selector identity no host serves as a ref (`pkg@stable`, `pkg@v1.*`) falls back to reading the manifest at the selector's current target commit. `ResolveFoundManifest` answers the same way for a namespace nobody named, a member of a collection: it reads raw files only and never clones. `ResolveCatalogued` maps a refless namespace onto the catalogued row it names, so every runtime verb accepts a bare namespace.

**What the store answers about a host** (`internal/store`):

- `CheckDrift` reads the refs live and not from the snapshot cache, since whoever calls it is already limited to one check per `arrows.version_check_ttl`. When the host can't answer it says so (`ok` is false), and nothing may be recorded then.
- `NeedsVersionCheck` answers false, and no error, when the arrow has no row or was checked within that time.
- `KnownAbsent` and `RecordAbsent` keep that a release has no manifest at a commit, so a version check stops offering it. `KnownAbsent` never asks the host.
- `HeldChannels` and a view that answers from the vault ask the host behind the answer. `Stop` cancels those requests and waits for them, so none writes to the vault after a shutdown; `Wait` only waits.
- `ResolveInstall` caches a manifest only when it is asked to (`CacheWhenAbsent`) and the identity has no row yet; `ResolveAdoption` caches nothing.

Four methods watch the versions of installed rows:

- **`CheckInstalledVersions`** checks every installed row, one at a time and under the same claim a detail read takes, so a row checked recently is skipped. It returns when all were checked or its context ends.
- **`WatchVersions`** runs that soon after it is called and then every `arrows.version_check_interval`, until `StopWatchingVersions` or its context ends.
- **`StopWatchingVersions`** waits for a check in progress, so none writes to a store a shutdown is about to close.
- **`HoldBadgeWhile`** registers when a check must leave a row's runtime badge alone. While an update settles, the row still names the target it is about to stamp, and the update re-derives the badge itself once its commit landed.

`CheckAvailable` answers nil when the row is current. `MarkUserInstalled` does nothing when the row already is user-installed; it is what keeps the orphan clean-up of a parent's uninstall away from an arrow somebody asked for. `OnArrowUpdated` hands over the whole arrow, so the dependency graph can be synced without reading it again.

`MeasureUsage` finds the row, refuses one nothing is installed from and answers with `vault.Usage`, which counts the arrow's folder and the apps moved from it; it stores nothing. The stored number is counted by the same method when an install, an update or an adoption is recorded, and saved in that record. So an install ends after its count, and an update settles after it (see [commands.md](commands.md)).

### 2.2 Runtime repository

Public methods: `BeginInstall`, `BeginExecution`, `BeginStop`, `BeginUninstall`, `BeginUpdate`, `RuntimeExists`, `GetState`, `GetRuntime`, `ListenEnded`, `MarkOutdated`, `Forget`, `Start`, `Shutdown`, plus eight `OnRuntime*` callbacks (`Begun`, `Ended`, `Recovered`, `Detached`, `PIDRecorded`, `Outdated`, `OutdatedCleared`, `StepAdvanced`).

Commands (one file each in `internal/commands/`):

| Command | Event | Emits state | Validate guard |
|---------|-------|-------------|----------------|
| `BeginInstall` | `runtime.begun.<ns>` | `installing` | Only from `absent`/`removed` (or no aggregate) when `Execution == nil`. |
| `BeginExecution` | `runtime.begun.<ns>` | `running` | Honours `AvailableIn` from manifest; defaults to requiring `ready`. Rejects if execution already active, except for a custom method while an app runs that was opened without Quiver. With a pid it records such an app. |
| `BeginBeside` | `runtime.begun_beside.<ns>` | unchanged | Sent by `BeginExecution` for a running arrow, when the method is available in `running` and none runs beside it yet. |
| `BeginStop` | `runtime.begun.<ns>` | `stopping` | Allowed from `running` or `detached`. An arrow without `stop` steps gets one from Core that asks its program to quit. Retried up to 5× on `ErrPipelineFailed` (drain goroutine OCC contention). |
| `BeginUninstall` | `runtime.begun.<ns>` | `uninstalling` | Only from `ready` with no active execution. |
| `BeginUpdate` | `runtime.begun.<ns>` | `updating` | Allowed from `ready` or `outdated`; clears `PendingDepSync`. |
| `MarkOutdated` | `runtime.outdated.<ns>` | `outdated` | Only from `ready`; sets `PendingDepSync` for the deferred sync flow, or clears it when nothing was added or removed. |
| `AdvanceStep` | `runtime.step_advanced.<ns>` | unchanged | Sent by the drain goroutine for each wizard step event. |
| `RecordPID` | `runtime.pid_recorded.<ns>` | unchanged | Sent on `EventKindPID` from the wizard. |
| `EndExecution` | `runtime.ended.<ns>` | per-method state machine (`stateAfterEnd`) | Sent after the wizard execution finishes. |
| `RecordDetached` | `runtime.detached.<ns>` | `detached` | Sent during recovery when the program lives but can\'t be followed: no saved start time, or an interface. |
| `RecoverInterrupted` | `runtime.recovered.<ns>` | `absent` or `ready` (per `stableStateFor`), `running` for a stop whose program was saved | Resets transient states after a crash. |

Every Begin* method follows the same pattern: call `assembler.Assemble(ctx, ns, method, vars)` to produce `ResolvedExecution` (steps, vars, AvailableIn, work dir), then `axRuntime.Send` the corresponding command. They live in `internal/launch`. The assembler they use is wrapped by `internal/assembler/planned.go`, which adds the steps the wizard plans. Validation errors are mapped to `apperrors.ErrStateViolation`, naming the operation and the state the arrow is in.

**A row nobody can decode.** `GetState` and `GetRuntime` answer it with `ErrStateUnreadable` and the arrow's namespace (`internal/readfault`). A store that can't be read just now, or a caller that left, is an ordinary error, for the next read may succeed. Such an arrow can only be removed: `ArrowUsecase.Remove` lets it pass, and `Runtime.Forget` erases its events, its snapshot and its waiting deliveries (`bind.Erase`), because asynx's own `Forget` has to read the row first. It can be added again then. A row of the catalog that can't be decoded is left out of the list with a line in the log, and the others are still listed.

#### Runtimes that need no install

`MarkPreinstalled` and `ForgetPreinstalled` (`preinstalled.go`) are functions over the aggregate and not methods of `Runtime`, because the arrow repository needs them before `runtime.New` can be called.

- **`MarkPreinstalled`** lands the runtime at `ready` for an arrow already present on the machine. It can be repeated. It waits for the write, because `Add` must not write the catalog row until the runtime reads `ready`. Waiting is safe: `Add` runs on its caller's goroutine and not on an Asynx worker.
- **`ForgetPreinstalled`** clears the runtime when a probe finds nothing for an arrow that is not catalogued. An `Add` that died between the two writes leaves a `ready` runtime with no row, and nothing else would ever look at it again.
- **`MarkReady`** sends the same command from a built `Runtime`.

#### Drain goroutine — Wizard ⇄ Asynx bridge

Registered in `internal/reactions.go`:

1. On every `runtime.begun.*` event, the runtime repository calls `wizard.Start(ctx, RunRequest{...})` which returns an `Execution` value with an event channel.
2. `tryAddDrain` registers one goroutine with the shutdown WaitGroup. If shutdown has already started the goroutine never runs.
3. The goroutine in `internal/hooks.go::drainExecution` ranges over `exec.Events()` and translates each wizard event:
   - `EventKindStepStarted/Completed/Failed` → `AdvanceStep`
   - `EventKindPID` → `RecordPID`
   - `EventKindEnded` → loop exits
4. After the loop, `onEnd` reads `exec.Outcome()`. For `MethodInstall + Success` it calls the injected `markInstalledFn` (which sends `MarkInstalled` to `Asynx[Arrow]`). Then it sends `EndExecution{ns, outcome}` regardless of method.

5. **Checksum retry.** `superviseExecution` (`internal/retry.go`) wraps the drain. A run of `_install` or `_update` whose outcome is `failed` and one of whose `step.failed` events carried `wizard.ErrChecksumMismatch` (checked with `errors.Is`, never on the message) is retried once, under the same execution, before `EndExecution` is sent: the injected `RefreshManifest` hook re-reads, from the host, the manifest of the release the run is building — the row's `Resolved` for `_install`; for `_update` the target the update began toward, the same ref and commit its `${REF}` names, which the lifecycle remembers (`Lifecycle.UpdateTarget`) — never the row's `Available`, which a check may have moved to a newer release during the run — and stages it with `arrow.RefreshToTarget`, which replaces the vault copy, the `Reassemble` hook re-runs the assembler and `wizard.Plan` with the values the run was given (the ones Quiver computed are left out, so that they are computed again), and `RestartExecution` swaps the new steps in. The retry only starts when the re-assembled steps differ from the ones that failed: a manifest identical to the failing one describes an asset that is genuinely corrupt, so the run fails with its real error. A failed refresh or reassembly, a cancelled context or outcome, a superseded execution and every failure that is not a checksum mismatch also fail normally, and a second mismatch is never retried. The rolling-tag case this exists for: a host re-publishes an asset after the manifest pinning its digest was cached.

This decouples Wizard from event sourcing: the wizard only emits events; the runtime repository converts them into commands.

#### Crash recovery — `RecoverTransients`

Invoked from `Start(ctx)` (called by the container's `Start` hook). Walks every arrow version produced by the injected `listArrows` callback, preloads each runtime aggregate, and dispatches based on state:

| State on disk | Program | Action |
|---------------|------------|--------|
| `running` | lives | `Wizard.Resume` follows it; the arrow stays `running`. |
| `running` | lives, no start time or an interface | `RecordDetached{ns}`. |
| `running` | gone | `EndExecution` with `unknown` (→ `ready`). |
| `installing`, `uninstalling`, `updating` | saved | The program is ended, then `RecoverInterrupted{ns}` (reset to `absent` — partial work is unsafe). |
| `installing`, `uninstalling`, `updating` | none | `RecoverInterrupted{ns}` (reset to `absent`). |
| `stopping` | saved | `RecoverInterrupted{ns}` (back to `running`), then as `running`. |
| `stopping` without a program, `draining` | n/a | `RecoverInterrupted{ns}` (reset to `ready`). |
| `absent`, `ready`, `detached`, `removed`, `outdated` | n/a | No-op (already stable). |

#### Apps opened without Quiver

The wizard looks for them ([wizard.md](wizard.md#an-app-opened-without-quiver)): at the end of `Start`, every five seconds, and in `LookForApps`, which the lifecycle calls before `_execute`, so that no second copy is started, and before an update and a switch: they can put the folder of an open app aside or rename it, and one that no look has seen before is lost then. `internal/library` gives it the work folders of the installed arrows that have a desktop entry and whose `execute` opens no interface, and records what it finds with `BeginExecution`: an `_execute` without steps, with the program's pid and start time and the variables of the last return. Its `Validate` refuses every row that isn't at rest. `runtime.begun` then leads to `Resume` instead of `Start`. Nothing is assembled, so no port is allocated, and no service is started, since only `services.Run` does that.

Such a run is shown, and a stop ends it, but **it blocks nothing that an arrow at rest allows**. An app that asks Core for its own update is always one that a person opened: ending it would end the one who asks, and refusing it would mean that it can never update. So `ArrowRuntime.StateAtRest` reads `ready` for it, and the update, the switch, the uninstall, the removal, the cascades and the methods that need an arrow at rest go by that. They begin in one step from the running row: nothing is signalled, no return is recorded for the run they replace, and there is no moment in between in which the app could be found again. An app that is open during an update or a switch goes along: it stands in `Execution.Beside` while the update runs, and when that ends, by success or failure, the row is `running` with it again. A switch records it under the new name (`TakeOver`), because Windows still names the program by the path from before the folder was renamed. Only changed dependencies (`MarkOutdated`) and other methods drop the run; the next look finds the app then, on Windows not after a switch. The extensions of an arrow go by the same rule in a switch and an uninstall of their parent, although none can be opened by hand: an extension has no `expose`. A row that was renamed or removed isn't written again by a look that began before. A method that is available in `running` runs beside the app as usual.

#### Shutdown

`runtime.Shutdown(ctx)` (1) calls `wizard.Shutdown` which cascades to a graceful SIGTERM/SIGKILL on tracked processes, (2) closes the drain gate so no new drain goroutines start, (3) waits for the outstanding drain goroutines of one-shot methods, within its share of the context, so all in-flight `EndExecution` / `AdvanceStep` events flush, (4) shuts down the Asynx instance.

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

Public methods: `Resolve`, `Unplan`, `HasDependents`, `Orphans`, `GetDependents`, `DependentsNaming`, `SyncDependencies`, `RemoveDependencies`, `DiffDeps`, `PlaceExtension`, `ReleaseExtension`, `ParentOf`, `ExtensionsOf`.

**Extensions in the graph.** An extension that is installed has an edge of the kind `extends` in the same table, from its row to the row of the arrow it is in, with that row's selector in `to_version`. It is a fact and not a declaration: `lifecycle/internal/parent` writes it before the install begins and deletes it when the extension is absent again, and `SyncDependencies` leaves it alone. A dependency counts for every version of its target, an `extends` edge only for the row it names. `Resolve` and `DiffDeps` don't see it, so an install never brings a parent and no clean-up takes one, while `HasDependents` and `GetDependents` do, so a parent isn't removed under its extensions.

A switch of the arrow moves these edges to its new row (`lifecycle/internal/switching`), and the edge of an extension that is switched itself to the extension's new row.

One request uninstalls an arrow with its extensions: `Uninstall` stops and uninstalls each of them first, waits for its end, and then begins the arrow's own uninstall and answers. One that another arrow needs isn't even stopped. It ends at the first one that can't be stopped or uninstalled with `extension_removal_failed`; the arrow and the extensions after it stay. Nothing is touched when the arrow isn't at rest or an arrow other than its extensions needs it. The rows of the extensions stay in the library. Like `Install`, it doesn't end with its request, so a client that leaves doesn't leave an arrow with half of its extensions.

The choice of the parent and the uninstall of a parent both hold the bracket of its row, so neither can slip between the other's question and its answer. When Core ends after the edge was written and before the install began, the parent is held by an extension that isn't installed; installing or removing that extension ends it. The table is the one earlier versions have; such a version takes an `extends` edge for a dependency.

Owns a `dep_edges` table keyed by (from\_namespace, from\_version, to\_namespace, to\_version, constraint, dep\_type); both versions are selectors. `SyncDependencies` upserts an arrow's edges and `RemoveDependencies` deletes them; the repositories container calls them from the arrow repository's `OnArrowAdded` / `OnArrowUpdated` (added and advanced or refreshed rows) and `OnArrowRemoved` callbacks.

`Resolve` walks the `deptree.DepTree` engine using a resolver callback that:
1. Calls the injected `resolveManifest` (Asynx-first, Manifold fallback) to get the dependency manifest.
2. Selects the OS-specific `Target` and emits both `Tools` and `Services` as children, tagging each with `domain.ToolDep` or `domain.ServiceDep`.
3. Names each child by the selector its dependent declared (`bare@<Constraint>`), never by the ref it resolves to today; a bare declaration stays bare until it is first catalogued.

The result is a `Plan = []PlanEntry{Namespace, Type}` in topological order with the root excluded.

`HasDependents` performs a single SQL query against `dep_edges`, optionally excluding one namespace. `Orphans` re-runs `Resolve` and filters to entries with no other dependents. `DependentsNaming` gives the arrows whose need names exactly that row, or, asked without a version, those that name none; an extension counts for its row. `DiffDeps` compares two manifests' edge sets and returns added / removed / constraint-changed lists.

### 2.5 Recommendation repository

`repositories/recommendation` keeps the home screen populated without a query. Layout follows §1: `recommendation.go` is the public interface (`Home`, `Refresh`, `Refreshing`, `Start`, `Shutdown`, `OnHomeRefreshed`) and `internal/` holds `store/` (snapshot read model), `refresher.go`, `scheduler.go` and `hooks.go`. It is not an Asynx aggregate: a snapshot is a derived read model, so there are no commands and no events.

**Configuration** (`recommendation.*`, read once at construction through `config.GetRecommendation()`): `enabled`, `refresh_interval`, `candidate_budget`, `min_entries`, and a list of `shelves`, each a `title`, a `limit` and a list of `sources` (`host`, `sort`, `min_stars`, `max_stars`, `pushed_within`; `max_stars` of 0 is unbounded and, when set, must be at least `min_stars`; GitHub turns the pair into a `stars:MIN..MAX` range, GitLab ignores `max_stars`). Hosts live only here, never in the API. A shelf that fails validation is skipped with a warning; it never stops the daemon starting. Shelves are edited in the configuration file: the settings API addresses scalar fields only, and saving the file preserves shelves that differ from the defaults.

**Refresh, per shelf.** One `discovery.Browse` call carries the shelf's sources (each asking its host for a full page of 100 candidates, whatever the shelf limit), `candidate_budget` and a `Want` equal to the shelf `limit`. Browse searches every source in parallel, merges and dedupes by bare namespace, drops candidates the vault records as confirmed-absent, answers vault-fresh candidates from the cached manifest without a host request, resolves the rest in search order, at most `candidate_budget` of them (default 30, a hard cap) and none once vault-fresh hits plus newly verified arrows reach `Want` (resolves already in flight finish, so the count can overshoot slightly; a `Want` of 0 resolves up to the budget), and reports the surviving candidates in search order in `Outcome.Order`. A copy that is an earlier draft (`manifold.IsEarlierDraft`) gives way to a later one of the same repository, whatever ref either is filed under. When it is the only one, it is shown and counted as it is, and what the resolved candidates left of `candidate_budget` goes into drafting such copies again, in search order and whatever `Want` says: the new draft takes the place of the result, and one that can't be made leaves the earlier one. The refresher keeps those that verified or were vault-fresh, truncates to the shelf `limit`, pads from the shelf's previous snapshot up to `min_entries`, and replaces the shelf in one transaction. A pass that fails, is cancelled, or in which no provider answered leaves the previous snapshot in place; a pass that finds nothing for a shelf that already has a snapshot leaves it untouched.

**A host that asks to wait.** A 429, or a 403 with a time or a used-up budget (`core/throttle` reads both), from the search, the refs or the raw files means that nobody asks that host again before its time is over, or for a minute when it names none or a shorter one (`core/throttle.Waits`, held by the provider for its searches and by the view `manifold.Patient` hands out for the repositories). Searches and repositories are counted apart, because a host limits them apart. Until then a search answers `rate_limited` with the time that is left, and the candidates of that host are skipped. The home page has no timing of its own for it: a shelf that has something stays as it is, an empty one shows what was found, and either is asked for again at the next interval, by a person, or at the next start when it is empty. A 403 to git carries no time here, because go-git drops the answer's headers.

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
| `Remove(ctx, ns)` | `runtime.GetState` → `graph.HasDependents` → `arrow.Remove` | Refuses if state is active (`ArrowState.IsActive()`) or any other arrow depends on this one. | `ErrStateViolation`, `ErrDependentsExist`, `ErrNotFound`. |
| `Update(ctx, ns)` | `lifecycle.Recheck` → `arrow.ResolveCatalogued`, `arrow.Get`, `arrow.CheckAvailable`, `runtime.GetState`, `arrow.Advance`, `graph.DiffDeps` | Re-resolves the selector and records `Available`. Nothing ahead: empty result. An installed row stays where it is and the result carries `Available` — only the runtime update runs update steps. A row nothing is installed from is advanced at once and the result is the dep diff `UpdateResult{AddedDeps, RemovedFromManifest, ConstrainedDeps}`. | `ErrNotFound`, `ErrFetchFailed`, `ErrStateViolation`. |
| `Switch(ctx, ns, selector, vars)` | `lifecycle.Switch` | Rejects reserved variables, then gives the arrow the name of `selector` and updates it (§8.3). Answers with the new row and whether an update began. | `ErrNotFound`, `ErrInvalidNamespace`, `ErrAlreadyExists`, `ErrStateViolation`, `ErrDependentsExist`, `ErrPlatformNotSupported`, `ErrMissingVariable`, `ErrReservedVariable`, `ErrFolderInUse`, `ErrFetchFailed`. |
| `List(ctx, userInstalled)` | `arrow.List` → `runtime.GetState` per version | Hydrates each version's `State` from the runtime aggregate. Each entry also says which platforms its targets cover, sorted, and the stars its row holds. | — |
| `Get(ctx, ns)` | `arrow.Get` | Bare metadata fetch of the row `ns` names: exactly that identity when it carries a ref (another row of the same repository is never substituted), the preferred row when it has none. | `ErrNotFound`. |
| `GetDetail(ctx, ns)` | `arrow.GetDetail` → `runtime.GetRuntime` | Merges runtime state, active execution, last return into the detail view, and the row an extension is installed in. Both are asked with the namespace of the row that was found: a bare one in the request has no runtime of its own and would read as absent. | `ErrNotFound`. |
| `MeasureUsage(ctx, ns)` | `arrow.MeasureUsage` | Counts the arrow's folder and the apps moved from it now. Stores nothing. | `ErrNotFound`, `ErrStateViolation` when nothing is installed. |
| `GetManifest(ctx, ns)` | `arrow.ResolveManifest` | Returns the manifest as its author wrote it; a refless namespace resolves to the catalogued row, or the way an add would when uncatalogued. | `ErrNotFound`, `ErrFetchFailed`. |
| `HasDependents(ctx, ns, excludeNs)` | `graph.HasDependents` | Direct passthrough. | — |
| `Seed(ctx, ns, data)` | `arrow.Adopt` | Adopts the posted manifest as a pin of `ns`'s own ref (`Resolved{Ref: ns.Ref()}`, no commit). Seeding the same identity again replaces its manifest. | `ErrInvalidNamespace`, `ErrInvalidManifest`. |
| `ValidateManifest(ctx, data)` | `arrow.ValidateManifest` | Returns `ValidationResult` with supported/unsupported platforms. | — |

### 3.2 RuntimeUsecase — `usecases/runtime.go`

The execution lifecycle surface. Each verb rejects reserved variables and hands the rest to the `lifecycle` repository (`repositories/lifecycle`), which composes the `arrow`, `runtime` and `graph` repositories through interfaces it declares itself; the table below describes what the lifecycle does. `GetRuntime` and `ListRuntimes` read the `arrow` and `runtime` repositories directly.

| Method | Engines / repositories | Behaviour | Errors |
|--------|------------------------|-----------|--------|
| `Install(ctx, ns, userVars)` | `arrow.ResolveCatalogued`, `arrow.Exists`, `arrow.CheckAvailable`, `arrow.Advance`, `graph.Resolve`, `arrow.AddDependency`, `runtime.BeginInstall` (per dep, then root), `runtime.ListenEnded` (sync wait). | A row nothing is installed from whose `Available` is set is first judged again against a fresh snapshot and advanced in place to what stands ahead now (an unreachable re-check falls back to the recorded `Available`; a target that cannot be read is logged and the recorded release installs); then resolves the dep plan; catalogues every declared dependency that has no row yet (as a non-user-installed row keyed by its declared selector) before installing any; installs each dep synchronously by sending `BeginInstall` and waiting on `runtime.ended.<dep>`, services like tools and none of them started; finally sends `BeginInstall` for the root. Idempotent — skips deps already in non-absent states. | `ErrNotFound`, `ErrFetchFailed`, plus dep-install failures. |
| `Uninstall(ctx, ns, userVars)` | `graph.HasDependents`, `runtime.BeginUninstall` | Refuses if any other installed arrow depends on `ns`. The `runtime.ended.<ns>` reaction (`onUninstallEnded`) handles cascading orphan cleanup of non-user-installed deps. | `ErrDependentsExist`, `ErrStateViolation`. |
| `Execute(ctx, ns, method, userVars)` | `services.Run` (when `method == _execute`), `runtime.BeginExecution` (custom methods) or the lifecycle's update bracket (when `method == _update`) | For `_update` on a `ready`, `outdated` or `running` row, runs the update bracket: re-resolve and record `Available` (nothing ahead: no-op; `Update` reports it as not started, which the API answers with 200), stop if running, stage the target manifest (`arrow.RefreshToTarget`), mark and sync dependency changes, then `BeginUpdate`, which runs the target's `update:` steps — or, for a target that declares none (every manifest Fletcher drafts), its `install:` steps again, in place. The settling of its end commits it (see below). A second bracket for a row whose previous one is unsettled is refused. `_execute` starts the arrow's services first (§8.2). For all other methods, plain `BeginExecution`. | `ErrStateViolation`. |
| `Stop(ctx, ns)` | `arrow.ResolveCatalogued`, `runtime.BeginStop` | The wizard cancellation happens inside the runtime repository's drain machinery. | `ErrStateViolation`. |
| `RuntimeExists(ctx, ns)` | `runtime.RuntimeExists` | — | — |
| `ReadOutput(ctx, ns, method, since, wait)` | `arrow.ResolveCatalogued` → `runtime.ReadOutput` | What the newest run of a method printed. The runtime repository asks `wizard.ReadOutput` once. Without `since` (`wizard.NewestOutput`) it is the newest text; `wait` lasts until there is something new. | `ErrNotFound`, `ErrOutputNotFound`. |
| `Start(ctx)` | `runtime.Start` | Triggers `RecoverTransients`. Called by `app.Container.Start`. | — |
| `Settling(ns)` | `lifecycle.Settling` | True from the moment an update of `ns` begins until its commit has landed or been given up, including after its steps ended while the runtime already reads `ready`/`outdated`. Surfaced as `settling` on `GET /v0/runtime` reads; the CLI never idle-stops a daemon with a settling row. | — |
| `Drain(ctx)` | `lifecycle.Drain` | Refuses every later update commit and waits for the ones in flight. When `ctx` ends first it aborts them and returns the context error: those rows stay outdated and their next update runs again. Called by `app.Container.Shutdown` (and `DrainUpdates`) before any aggregate drains. | context error on timeout. |
| `Shutdown(ctx)` | `runtime.Shutdown` | Drains in-flight executions, then shuts down Asynx. Called by `app.Container.Shutdown`. | — |

#### Reactive callbacks subscribed by the lifecycle

`repositories.New` starts them through `wireLifecycle` (`lifecycle.Start`); no usecase subscribes to anything.

| Source event | Handler | Behaviour |
|--------------|---------|-----------|
| `runtime.ended.*` | `lifecycle/internal/services` `StopUnneeded` | When a run is over (`_execute` or a custom method ended, or `_stop` left the arrow stopped), stops every service of the arrow that no other running arrow needs (§8.2). |
| `runtime.ended.*`, after it | `lifecycle/internal/deps` `OnRuntimeEnded` | Dispatches on `LastReturn.Method`: `_stop` runs the orphan auto-uninstall flow; `_uninstall` runs orphan cleanup of non-user-installed deps; `_update` closes the update bracket (`lifecycle/internal/settle` `OnUpdateEnded`): on success, and only if the target ref still stands at the target commit, `arrow.Advance` then `runtime.ReconcileVersionBadge`, detached from the handler but tracked so a graceful shutdown waits for it (`Drain`); otherwise nothing is stamped. quiver.core's own row is skipped — its relaunched build adopts its new state on boot. |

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

### 3.5 SystemUsecase — `usecases/system.go`

| Method | Behaviour | Errors |
|--------|-----------|--------|
| `Shutdown(ctx)` | Asks the daemon to stop and returns the process to wait for. | `ErrStateViolation` when the daemon was built without a way to stop itself. |
| `Platform(ctx)` | Returns `domain.CurrentOS()`, the machine the daemon runs on. | — |

### 3.6 A discovery pass

`discovery.Discover` takes a `Query`: the words, and for extensions the arrow they extend and one of its types. It asks every host that can search at once, for the topics of the query, and proves each repository once by its manifest. A host that refuses is named in the outcome and doesn't fail the pass. A query without `Extends` then searches a second time without a topic; one for extensions doesn't.

`verifyOne` reads the ref snapshot before the manifest, so the commit it files is never newer than what was built. A discovered arrow lives at the branch the search named, except one that manifold drafted from a release tag: that one names the tag itself, where details, add and install look for it. The catalog and the vault are asked before the arrow is indexed, or every candidate would find itself there. The pass knows which arrows it wants (`stream.accepts`), and any other is neither indexed nor sent and counts as skipped. For extensions `discovery/internal/extensionsearch` says so, and which topic they carry: the arrow must extend exactly that one, have the type that was asked for, and be accepted by a version of it in the library. With a goal, no new candidate is started once enough are proven; those that run finish.

---

## 4. Variable resolution

Variable resolution happens inside the runtime repository's assembler — specifically `repositories/runtime/internal/assembler/internal/variables.go`. It is invoked from every `Begin*` method during `assembler.Assemble`.

The assembler builds the variable map in six priority layers (later layers win):

| Layer | Source | Provided by |
|-------|--------|-------------|
| 1 | Built-ins | `INSTALL_PATH` and `WORKDIR` from `vault.WorkDir(ns)`; `ARROW_NAMESPACE` from the namespace; `REF` from the target ref during `_update`, else `Resolved.Ref`, else the namespace ref; `PLATFORM` from the configured `domain.OS`. |
| 2 | Dep built-ins + named exports | For each `Tool` and `Service` edge in the OS target: `<dep>.INSTALL_PATH` from `vault.WorkDir(depNs)`, plus every entry in the dep target's `Exports` map (relative paths anchored to the dep's `INSTALL_PATH`). |
| 3 | Manifest defaults | `arrow.Variables[].Default`. |
| 4 | Netbridge ports | `netbridge.Allocate(ns, protocol, default)` per `arrow.Netbridge` entry that the steps of the method use and the arrow does not hold yet; the allocated port number is stored as a string under the port name. A held port (present in the variables of the previous execution or of the running one) is not allocated again. It is asked for last, after everything else that can refuse the run, but keeps this place in the order of values. Required ports abort the assembly on failure; optional ports are skipped. `runtime.Forget` releases them with `DeallocateByOwner`. |
| 5 | Stored vars | `runtime.LastReturn.Variables` from the previous execution, or the variables of the run while the arrow is `running` (for its stop and for a method beside it) — never a built-in or a dependency's `<namespace>.<name>` value, which are computed for each run, and never a declared variable without a default. |
| 6 | User overrides | `userVars` passed by the API caller. |

`variables.go` enforces that every manifest variable without a `Default` that the steps of the method use has been resolved by some later layer; otherwise it returns `ErrMissingVariable`. The scope is the method and not the arrow: an uninstall is not asked for the asset URL only an install reads.

What the steps use is `ReferencedVariables` (`references.go`): the `${NAME}` references in a `run` command, in the folder its `ui` serves (`static`), in the `url`, `to` and `checksum` of a `fetch` and in the `from` and `to` of an `extract` or `portable`, each in the text for every platform. The checksum counts because a download is refused when its checksum is empty. There is no other way in: the wizard replaces references once, so a `${NAME}` inside the default of a variable or inside a dependency's export stays text, and Quiver adds no variable to the environment of a process.

A row that doesn't allow the method now is refused with `ErrStateViolation` after that check and before a port is asked for; the `Begin*` command checks it again when it is saved.

An extension gets one name more, `PARENT_PATH`, the folder of the row it is installed in. Except for a stop and an uninstall, that row is first asked whether it is there and accepts the extension (`requireAccepted` in `assembler.go`), before any port is reserved: a refused run asks for none. A port an extension names is always one it declares itself; the ruleset refuses a manifest that names one only its parent has.

The resolved map is attached to the `Begin*` command and flows through to the wizard via the runtime aggregate's `Execution.Variables`.

> Netbridge currently exists as a registered engine but the production wiring passes `nil` for the assembler's netbridge dependency (`assembler.New(... nil ... )` in `repositories/container.go`). Layer 4 is therefore inactive until netbridge is wired in.

---

## 5. Crash recovery

`RuntimeUsecase.Start(ctx)` — invoked by `app.Container.Start` from the host process — delegates to `runtime.Start(ctx)`, which calls `RecoverTransients` (see §2.2). Recovery is best-effort: per-arrow failures log a warning and continue.

Recovery emits regular events on `Asynx[ArrowRuntime]` (`runtime.recovered.*`, `runtime.detached.*` or `runtime.ended.*`), so any subscriber — including the WebSocket hub — sees the post-recovery state.

---

## 6. Hub registration

`app.Hub` (in `hub/hub.go`) implements `WebSocketHub` and fan-outs broadcasts to every registered `Subscriber` (the `Subscriber` interface is implemented by API-version WS handlers in `internal/api/`).

`repositories.Container.RegisterHubProjections(hub)` is called from `container.go` after construction. It wires:

| Asynx topic | Handler | Hub call |
|-------------|---------|----------|
| `runtime.begun.*` | `OnRuntimeBegun` | `BroadcastArrowRuntime(rt)` |
| `runtime.ended.*` | `OnRuntimeEnded` | `BroadcastArrowRuntime(rt)` |
| `runtime.recovered.*` | `OnRuntimeRecovered` | `BroadcastArrowRuntime(rt)` |
| `runtime.detached.*` | `OnRuntimeDetached` | `BroadcastArrowRuntime(rt)` |
| `runtime.pid_recorded.*` | `OnRuntimePIDRecorded` | `BroadcastArrowRuntime(rt)` |
| `runtime.outdated.*` | `OnRuntimeOutdated` | `BroadcastArrowRuntime(rt)` |
| `runtime.outdated_cleared.*` | `OnRuntimeOutdatedCleared` | `BroadcastArrowRuntime(rt)` |
| `runtime.step_advanced.*` | `OnRuntimeStepAdvanced` | `BroadcastArrowRuntime(rt)` |
| `collection.followed` | `OnCollectionFollowed` | `BroadcastCollection(coll)` |
| Collection `OnForget` | `OnCollectionUnfollowed` | `BroadcastCollection({Namespace})` (empty body except namespace) |

Arrow broadcasts are wired separately: the arrow repository registers one subscriber per arrow topic when `arrow.New(... hub)` is constructed (`RegisterReactions` in `repositories/arrow/internal/reactions.go`), which runs the `OnArrow*` callbacks, writes the read model, and then broadcasts. After persisting each `arrow.added.*`, `arrow.advanced.*`, `arrow.manifest_refreshed.*`, `arrow.installed.*`, `arrow.uninstalled.*`, `arrow.available_checked.*`, `arrow.user_installed.*`, `arrow.last_used.*` event — and after the `OnForget` cleanup — it calls `hub.BroadcastArrow`.

See [subscriptions.md](subscriptions.md) for the broader coordinator/subscription picture and [websocket.md](websocket.md) for DTO shapes.

---

## 7. Container wiring

`app.New(engines, adapters, opts...)` is the single entry point. It:

1. Resolves the home dir (default or via `WithHomeDir`) and computes the store path under it.
2. Builds three Asynx instances (`Arrow`, `ArrowRuntime`, `Collection`), each with `8` shards and a `1000`-deep queue, backed by the adapter event stores.
3. Opens the shared GORM DB at `<store>/arrows.db` and names the files an earlier release kept collections and devices in (`<store>/collections.db`, `<store>/device_store.db`). Each repository copies its own over and sets the file aside.
4. Creates an in-process `Hub`.
5. Builds `repositories.Container` (`Arrow`, `Runtime`, `Collection`, `Graph`) and wires their cross-callbacks (`OnArrowAdded` / `OnArrowUpdated` → `Graph.SyncDependencies`; `OnArrowRemoved` → `Graph.RemoveDependencies` + `Runtime.Forget`).
   - The graph gets `Arrow.ResolveManifest`, the vault-aware resolver every other read goes through, so a manifest fetched once also serves the dependency walk.
   - `repositories/lookup.go` holds the questions other repositories are handed instead of the repository or aggregate that answers them: read one arrow, list the catalog, whether it has an arrow. A catalog that can't be read answers with its error, never with "not known".
   - The arrow and runtime repositories each need something of the other, so each gets functions. `repositories/arrow_options.go` gives the arrow repository its probe (`arrow.ProbeWith`) and the two runtime marks. It is a call on `Add`'s own goroutine and not a reaction to `arrow.added`, which would have to probe inside an asynx worker and could wait on the other instance in a circle.
   - `refresh.ManifestRefresh` (`runtime/refresh`) is the runtime's `RefreshManifest` hook, made from the arrow catalog. The lifecycle that remembers an update's target is built after the runtime, so `refresh.UpdateTargets` answers "none" until it is set.
   - Discovery needs a manifold to parse with and a vault to write to, and recommendation needs discovery. Without them the field is `nil`, never a half-built one. `recommendation.ConfigFrom` turns the settings into what recommendation takes. Both read their settings once.
6. Calls `repos.RegisterHubProjections(hub)`.
   It also builds `lifecycle` over the arrow, runtime and graph repositories and wires it (`wireLifecycle`): the arrow repository's version check asks it whether to hold a settling row's badge, and its `OnRuntimeEnded` reaction is subscribed.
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

`Container.Shutdown(ctx)` goes in one order, and before the event and snapshot stores close, since a write in flight would land on a closed database. Update commits drain first: they write to both aggregates, off either one's queue. Then the repositories shut down. `arrows.db` closes last, here and not in a repository, because the arrow and the graph read models share it and the arrow aggregate's projections feed both. A `New` that fails half way releases what it had opened: the repositories, with the collections database, and the arrows and device handles.

The lifecycle hooks `Container.Start(ctx)` and `Container.Shutdown(ctx)` delegate to the runtime use case so the host process only owns one start / shutdown path.

---

## 8. Install flow

```mermaid
sequenceDiagram
    participant API as HTTP API
    participant UC as RuntimeUsecase
    participant Arrow as Arrow repo
    participant Graph as Graph repo
    participant Run as Runtime repo
    participant Wiz as Wizard
    participant AxR as Asynx[ArrowRuntime]

    API->>UC: Install(ns, userVars)
    UC->>Arrow: ResolveCatalogued(ns) + Exists(ns)
    UC->>Graph: Resolve(ns)
    Graph-->>UC: plan = [dep1, dep2, ...] (declared selectors)

    loop for each dep with no row yet
        UC->>Arrow: AddDependency(dep)
        Arrow-->>UC: identity (bare deps get their default channel)
    end

    loop for each dep in plan (topo order)
        UC->>Run: ListenEnded(dep)
        UC->>Run: BeginInstall(dep, nil)
        Run->>AxR: send BeginInstall
        AxR-->>Wiz: runtime.begun.<dep> reaction starts wizard
        Wiz-->>AxR: AdvanceStep / RecordPID / Ended
        AxR-->>Run: drain → EndExecution
        AxR-->>UC: runtime.ended.<dep> via ListenEnded
    end

    UC->>Run: BeginInstall(ns, userVars)
    Run->>AxR: send BeginInstall
    AxR-->>Wiz: runtime.begun.<ns> reaction starts wizard
    Wiz-->>AxR: ...steps...
    AxR-->>Run: drain → MarkInstalled (on success) + EndExecution
    AxR-->>API: runtime.ended.<ns> (via WS hub)
```

`Install` and `Update` answer once the dependencies are installed and the arrow's own run has begun, which can take minutes. They don't end with their request: the use case runs both on a context that ends only with the one `Start` was given, that is, when Core goes. A client may leave; the work goes on to the arrow itself.

Nothing limits how long a dependency's install may take but the `timeout` of its steps. While it runs, the dependency can't be stopped, uninstalled or removed (state violation), and the arrow's bracket stays held. If its program ends, or is ended from outside, the dependency's install fails and the waiting one with it.

If any dep install fails, `Install` returns the error immediately. There is no automatic rollback in the use case — already-installed deps stay installed and become orphan-eligible only after a future `_uninstall` of the requesting arrow (via `onUninstallEnded` cascading cleanup).

### 8.1 Update flow

An update never creates a new aggregate. `PATCH /v0/arrow/{ns}` (`ArrowUsecase.Update`) only re-resolves and records `Available`, advancing the row in place when nothing is installed from it. `POST /v0/runtime/{ns}/update` (`RuntimeUsecase.Update`, which reports whether an update started; `Execute` with `_update` reaches the same bracket) is the only path that runs update steps: it opens a per-row bracket, stages the target manifest, runs its `update:` steps, and on success re-resolves the target once more before `arrow.Advance` stamps it. The full sequence, and why a target that moved mid-update is never stamped, is in [manifests/v0/versioning.md §8](manifests/v0/versioning.md).

### 8.2 Run flow and services

Installing and updating an arrow installs its services and starts none. They live with the arrow's run (`lifecycle/internal/services`):

1. **Start.** `Execute` with `_execute`, and no other method, resolves the plan and starts its services in the plan's order before the arrow. One that runs already (or is `detached`) is left alone. One that is `stopping` is waited for and then started. Nothing waits for a service to be ready to serve: Quiver doesn't know that.
2. **A service can't be started.** The arrow isn't started either, and the error names the service (`detail.namespaces`). A failed start then lets go like the end of a run: every service of the arrow that is up and that no other running or starting arrow needs is stopped, whoever started it. The same happens when the arrow itself is refused. When the services can't be told, none is started and none is stopped.
3. **End.** When the run is over, by a stop, by itself or by a failure, or when a custom method ended, each service in the plan that no other running arrow needs is stopped. An arrow counts while its program may live (`running`, `stopping`, `detached`) and from the moment its own run begins to look at its services, also when it needs the service through a dependency that doesn't run itself. A stop that fails while the program goes on leaves the services running. When it can't be told who needs a service, it goes on.

An arrow can be run again while the end of its last run is still being handled. So `services` remembers which arrows are starting, and one mutex makes "nobody needs it, stop it" a single step: a starting arrow finds a service either still needed or already `stopping`, and waits for the latter. The mutex is never held during that wait. The per-row bracket of updates doesn't serve here: an update holds it across network requests and its own stop, and the end of a run is handled on that arrow's ordered event queue, which must not wait for them.

An extension lives in the arrow it extends but doesn't need its services: a running extension keeps up only the services it declares itself.

It makes no difference who started a service: one started by hand is stopped too when the last running arrow that needs it ends, and stays when no arrow needing it ran anything.

### 8.3 Switch flow

`POST /v0/arrow/{ns}/switch` (`ArrowUsecase.Switch` → `lifecycle.Switch`) renames the arrow and then updates it toward the release of its new selector (`Updater.UpdateTo`, the bracket of §8.1 with the release handed in). The steps, what a failure of each leaves and what goes along are in [manifests/v0/versioning.md §1.1](manifests/v0/versioning.md).

The request counts as a commit in flight until the update began, so a graceful shutdown waits for it. It goes on when its client leaves and ends together with Core: the usecase gives it a context that Core's own ends (`whileRunning`). The renaming is written to its end even then.

---

## 9. Uninstall and orphan cleanup

```mermaid
sequenceDiagram
    participant API as HTTP API
    participant UC as RuntimeUsecase
    participant Graph as Graph repo
    participant Run as Runtime repo
    participant AxR as Asynx[ArrowRuntime]

    API->>UC: Uninstall(ns, userVars)
    UC->>Graph: HasDependents(ns, "")
    alt dependents exist
        UC-->>API: ErrDependentsExist
    else no dependents
        UC->>Run: BeginUninstall(ns, userVars)
        Run->>AxR: send BeginUninstall
        AxR-->>Run: drain → EndExecution(_uninstall)
        AxR->>UC: runtime.ended.<ns> (onUninstallEnded)
        Note over UC: traverse plan, for each dep:<br/>if no other parent installed and<br/>!UserInstalled → cascade
        loop orphan candidates
            alt state in {running, stopping}
                UC->>Run: BeginStop(dep)
            else state == ready
                UC->>Run: BeginUninstall(dep, nil)
            end
        end
    end
```

This cascade asks who is *installed*; whether a service goes on is asked by who *runs* (§8.2). When a `_stop` ends, `onStopEnded` auto-uninstalls the stopped arrow if it is a non-user-installed dep with no remaining installed parents, which is how a service that was still running during the uninstall goes.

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
| **`WorkersPerShard` stays at the asynx default** | One worker per shard would serialize load, validate and write, so commands on one aggregate could never conflict, but it deadlocks arrow deletion: a worker of the arrow instance waits in the synchronous `OnArrowRemoved` cascade on a send into the runtime instance, whose only worker waits on a send of its own. With more workers the loser of a race gets `ErrPipelineFailed`, which the repositories answer as `ErrStateViolation`; only `BeginStop` retries. The circular wait still exists and now needs all 8 workers of a shard blocked. What removes it is a forget cascade that doesn't block. |

### Version drift

`Available` is written by the passive check (`CheckDrift`), which decides from the ref snapshot alone: a periodic sweep over N rows lists refs N times and fetches no manifest. The manifest is read only when the user acts on the target (an update stages it, an install of an absent row or a catalog advance reads it). A target a fetch definitively found no manifest at is recorded in the vault (a not-found marker at the target's ref, for its commit) and is not offered again: the update bracket, when it cannot stage a target, judges the row again at once, so the target stops being offered right after the first failed update, and a later check skips it until the tag moves or the marker's TTL ends. An add, adoption or preview of that commit answers not found from the marker without a host request; the marker is never written over a cached manifest (a pin's ref is its row's own identity). A rolling tag such as `tip` is a pointer channel whose identity is its own name, so it is never compared against `stable`; a move of it is a new commit on the same ref (see [manifests/v0/versioning.md](manifests/v0/versioning.md)).
