# Quiver — Subscriptions & Handlers

## Overview

Subscriptions are the reactive layer. When a command is sent to an Asynx instance and an event is emitted, every registered handler whose pattern matches the event name fires asynchronously. Subscriptions wire the system together: cross-aggregate reactions, read-model projections, hub broadcasts, and execution-side-effect drains all live here.

`Asynx[T].Subscribe(pattern, handler)` matches event names against an anchored regex compiled from the pattern via `asynx.Topic`. Patterns are split into three segments by the first two dots (`{aggregate}.{action}.{id}`); literal segments are regex-quoted, a `*` in the trailing position becomes `.*` (greedy — id may contain dots), a `*` in the middle becomes `[^.]+` (one segment, no dots). All call sites in this layer use either `asynx.Topic("aggregate.action.*")` for namespaced events or a literal string like `"collection.followed"` for non-namespaced events. The handler receives an `Event[T]` envelope carrying both `Aggregate` (state after the command) and `PreviousAggregate` (state before). Asynx also exposes `OnForget(handler)`, which is invoked when an aggregate is forgotten via `Asynx[T].Forget(id)` — semantically a fourth "removal" channel separate from regular event names.

No read projections double as the query layer: `Asynx[T].Get()` is the canonical query path. Projections that exist write to side stores (catalog SQLite, graph dep edges, collection SQLite) for queries that the event store cannot answer directly (cross-aggregate listings, dependency graph lookups).

Four Asynx instances are subscribed across the app layer:

| Instance | Aggregate | Event name shape |
|---|---|---|
| `Asynx[domain.Arrow]` | Arrow catalog entries | `arrow.<verb>.<namespace>` |
| `Asynx[domainRuntime.ArrowRuntime]` | Per-arrow runtime state | `runtime.<verb>.<namespace>` |
| `Asynx[domain.Collection]` | Collection (followed quivers) | `collection.followed` (literal, not namespaced) |
| `Asynx[downloadjob.Queue]` | The download queue, one aggregate | `download.<verb>.local` |

One more Asynx instance in the codebase — `Asynx[ports.PortAllocation]` in `engine/netbridge` — is engine-internal and not exposed to the app layer; it is excluded from this spec.

Cross-references: see [domain.md](domain.md) for aggregate definitions, [commands.md](commands.md) for the commands that emit each event, [usecases.md](usecases.md) for the use-case orchestration that wires reactions, [websocket.md](websocket.md) for the hub layer that pushes broadcasts to clients, [wizard.md](wizard.md) for the stateless execution engine driven by the runtime reaction, and [runtime.md](runtime.md) for crash recovery and the PID-based stop path.

---

## Categories

Subscriptions fall into four categories, each with a distinct purpose and registration site:

| Category | What it does | Registered in |
|---|---|---|
| **Internal reactions** | In-process side effects on top of the same aggregate (e.g. drain wizard events back into Asynx) | Repository constructors |
| **Read-model projections** | Maintain SQLite tables that answer cross-aggregate queries | Repository constructors |
| **Use-case wiring** | Cross-aggregate orchestration (cascading uninstalls, closing the update bracket) | `app/usecases/container.go` and `app/repositories/container.go::wireCallbacks()` |
| **Hub broadcasts** | Push the full domain aggregate to the WebSocket fan-out hub | `app/repositories/hub_projections.go::RegisterHubProjections()` |

The repository layer registers internal reactions and read-model projections in its constructors. The app/repositories container wires cross-repository callbacks (`Arrow → Graph`, `Arrow → Runtime`) and exposes a separate `RegisterHubProjections` step that the app container calls after the WebSocket hub is built. The usecase layer subscribes to the public callback API (`OnRuntimeEnded`) for cross-aggregate workflows that span more than one repository.

There is no longer a single "StopCoordinator" subscription. The previous design had a `runtime.MarkStopping` subscription that called `wizard.Cancel(namespace)`; PR #155's stateless wizard refactor removed that surface entirely. See [Stop Path](#stop-path) below.

---

## Catalog — All Subscriptions

The table below enumerates every `Subscribe` and `OnForget` registration in the app layer, in the order each repository registers them at construction. Use-case-layer wiring is listed separately afterward.

### Arrow Repository — `Asynx[domain.Arrow]`

The arrow repository claims exactly one subscriber per arrow topic (`RegisterReactions` in `arrow/internal/reactions.go`; the callbacks are kept in `arrow/internal/hooks.go`). Asynx runs concurrent subscribers of one topic in no particular order, so everything an arrow event has to do happens inside that one subscriber, in a fixed order: the `OnArrow*` callbacks first (dependency edges), then the read-model write, then the hub broadcast. A read model that could not be written is never announced.

| Pattern | Handler | Callbacks run first | Then |
|---|---|---|---|
| `arrow.added.*` | `projectAdded` | `OnArrowAdded` | Read-model write + `hub.BroadcastArrow` (upserted) |
<<<<<<< HEAD
| `arrow.retargeted.*` | `projectRetargeted` | `OnArrowAdded` | Read-model write + broadcast (upserted, naming the row it replaces) |
| `arrow.advanced.*` | `projectUpdated` | `OnArrowUpdated` | Read-model write + broadcast |
| `arrow.manifest_refreshed.*` | `projectUpdated` | `OnArrowUpdated` | Read-model write + broadcast |
=======
| `arrow.advanced.*` | `projectAdvanced` | `OnArrowUpdated` | Read-model write + broadcast. This one, `arrow.added.*` and `arrow.installed.*` then end the `Dropped` mark of what an installed arrow names |
| `arrow.manifest_refreshed.*` | `projectRefreshed` | `OnArrowUpdated` | Read-model write + broadcast. A staged manifest isn't installed yet, so it ends no mark |
>>>>>>> 0bde1c23
| `arrow.installed.*` | `projectInstallStamp` | — | Read-model write (stamps `InstalledAt`) + broadcast |
| `arrow.uninstalled.*` | `projectInstallStamp` | — | Read-model write (clears `InstalledAt`) + broadcast |
| `arrow.available_checked.*` | `projectVersionCheck` | — | Read-model write (`Available`) + broadcast |
| `arrow.stars_checked.*` | `projectStars` | — | Read-model write (`Stars`, `StarsCheckedAt`) + broadcast |
| `arrow.measured.*` | `projectMeasured` | — | Read-model write (`Usage`) + broadcast |
| `arrow.app_recorded.*` | `projectApp` | — | Read-model write (`AppPlaced`) + broadcast |
| `arrow.user_installed.*` | `projectUsage` | — | Read-model write (`UserInstalled`) + broadcast |
| `arrow.dropped.*`, `arrow.needed.*` | `projectUsage` | — | Read-model write (`Dropped`) + broadcast |
| `arrow.last_used.*` | `projectUsage` | — | Read-model write (`LastUsedAt`) + broadcast |
| `arrow.switch_forgotten.*` | `projectUsage` | — | Read-model write (`SwitchedFrom`) + broadcast |
| `OnForget` | `projectForgotten` | — | Read-model delete, then `OnArrowRemoved` callbacks, vault `DeleteWorkDir`, broadcast (removed) |

- **A callback that fails** is logged and the arrow is still written. Nothing rebuilds the catalog from the event stream, so refusing the write would hide the arrow for good, with no way left to remove it. The next event of the same arrow runs the callback again.
- **A forgotten arrow** goes the other way round. Its row goes first, because an arrow may be readable only while its dependency edges exist, and the edges go once nothing can read it. If the row can't be deleted, nothing after it runs. The removal is announced last.
- **`Add` and `Remove`** return after these steps and not only after the write. The caller's next move is to install the arrow, and that reads the edges the event produced: returning earlier would let an arrow be removed while another still needs it.
- **`MarkInstalled`, `MarkUninstalled`, `MarkLastUsed` and `RecordApp`** don't wait. They are sent while a run ends, and waiting there could close a circle between the two aggregates' workers.

**Measuring** (`arrow/internal/measuring`) counts what an arrow's own folder takes. `MeasureUsage` only reads, and `RecordUsage` is what sends `arrow.measured`:

- One walk of the folder serves everybody who asks for the same arrow while it runs. Somebody who leaves doesn't stop it for the others, and the last one to leave does.
- `RecordUsage` never joins a walk that already runs. A client may have begun that one while the arrow was still being updated, and its count would then be of a half-updated folder.
- `Shutdown` cancels every walk and starts no other. It waits for them, together with the checks below, for at most half of the time that is left, so the event store always has the other half to drain. A number lost that way comes back after the next install or update, and `GET /v0/arrow/{ns}/usage` measures again whenever it is asked.

**The stars** are asked by the version check (`arrow/internal/versioncheck`), which is what sends `arrow.stars_checked`:

- Every version check of a row also asks for the stars of its repository when the row's number is older than `arrows.star_ttl` (default `24h`). A check runs in the background when the page of an arrow in the library is opened (`GetDetail`), installed or not, at most once per `arrows.version_check_ttl`; every `arrows.version_check_interval` for the installed rows; and for Core's own row at boot. A page doesn't wait for it. A list never starts one, and an arrow that isn't in the library asks nothing.
- One answer serves every row of the repository. Who asks at the same time shares the request, which the provider sees to ([manifold.md](./manifold.md)). A row added later, by a person, as a dependency or by an adoption, takes the number the others have. A fork is a repository of its own.
- A repository is asked at most once per `arrows.star_ttl`, whether it answers or not, also over a restart, since the time is on the rows. Only a limit that names its time is different: nothing is recorded, nobody asks the host's API for any repository until the time is over, and the next version check after it asks again.
- An arrow without a number of its own shows what the repository's other rows have, or else what a search found (`store.KnownStars`, over `vault.FindStars`). When neither knows, there is no number: never 0.
- The rows of one repository are read by themselves (`store.ListRepository`), so an arrow without a number doesn't cost a read of the whole catalog.
- `Shutdown` starts no other check and ends the running ones, for the version and the stars alike. One that is ended records no stars. It waits for them, together with the walks above, for at most half of the time that is left. A host that doesn't answer can't hold it, because a request for a repository's metadata lets its caller leave while the answer is still on its way to the provider's cache.

The graph repository has no subscription of its own: its edges are written by the `OnArrowAdded` / `OnArrowUpdated` / `OnArrowRemoved` callbacks the repositories container wires (see [Use-Case Wiring](#use-case-wiring)).

### Runtime Repository — `Asynx[domainRuntime.ArrowRuntime]`

| Pattern | Where registered | Purpose |
|---|---|---|
| `runtime.begun.*` | `runtime/internal/reactions.go::RegisterReactions()` | Starts a `wizard.Start()` execution, or follows a process that was adopted with `wizard.Attach()`, and a goroutine that drains its events back into Asynx via `AdvanceStep`, `RecordPID`, and `EndExecution` commands. Once the run has started or is followed, and again once it has ended, it settles the arrow's ports ([netbridge.md §9](netbridge.md)) |
| `runtime.side_begun.*` | `runtime/internal/siderun/siderun.go::SideRun()` | Runs a method beside a running arrow and records it with `side.Advance` and `side.End`. It settles the ports at its start and end too |
| `runtime.side_*` | `runtime/internal/hooks.go::OnSideChanged()` (callback API) | The run beside the arrow began, moved on or ended — wired to hub and to nothing else |
| `runtime.*` | `runtime/internal/reactions.go` | Tells `runtime/internal/stopping` that a runtime has changed, so a start that waits for a stopping service looks at its state again |
| `runtime.begun.*` | `runtime/internal/hooks.go::OnRuntimeBegun()` (callback API) | Public registration shape — wired to hub |
| `runtime.ended.*` | `runtime/internal/hooks.go::OnRuntimeEnded()` (callback API) | Public registration shape — wired to hub and to usecases (`onRuntimeEnded`) |
| `runtime.stopped.*` | nobody | The run that a `_stop` ended is over. The end of the stop itself is what anyone wants to hear |
| `runtime.inherited.*` | `runtime/internal/hooks.go::OnRuntimeInherited()` (callback API) | Public registration shape — wired to hub |
| `runtime.recovered.*` | `runtime/internal/hooks.go::OnRuntimeRecovered()` (callback API) | Public registration shape — wired to hub |
| `runtime.detached.*` | `runtime/internal/hooks.go::OnRuntimeDetached()` (callback API) | Public registration shape — wired to hub |
| `runtime.pid_recorded.*` | `runtime/internal/hooks.go::OnRuntimePIDRecorded()` (callback API) | Public registration shape — wired to hub |
| `runtime.outdated.*` | `runtime/internal/hooks.go::OnRuntimeOutdated()` (callback API) | Public registration shape — wired to hub |
| `runtime.outdated_cleared.*` | `runtime/internal/hooks.go::OnRuntimeOutdatedCleared()` (callback API) | Public registration shape — wired to hub |
| `runtime.step_advanced.*` | `runtime/internal/hooks.go::OnRuntimeStepAdvanced()` (callback API) | Public registration shape — wired to hub. This is the high-frequency feed — fires on every `AdvanceStep` |

Every callback of this repository is delivered durably, so a restart replays what was still unacknowledged, except `OnRuntimeEnded`. The update bracket reacts through that one, and settling an update twice is not harmless. `OnRuntimeEndedDurable` is the same event for observers that only project it outward, such as the hub.

The runtime repository does not expose `OnForget(runtime)` as a public callback. `Runtime.Forget(ns)` is invoked from the arrow `OnArrowRemoved` callback (see use-case wiring) to drop the runtime aggregate when the arrow is forgotten.

### Collection Repository — `Asynx[domain.Collection]`

| Pattern | Where registered | Purpose |
|---|---|---|
| `collection.followed` (literal) | `collection/collection.go::registerProjections()` | Save the followed collection into the collections SQLite store |
| `OnForget` | `collection/collection.go::registerProjections()` | Delete the followed collection from the collections SQLite store |
| `collection.followed` (literal) | `collection/collection.go::OnCollectionFollowed()` (callback API) | Public registration shape — wired to hub |
| `OnForget` | `collection/collection.go::OnCollectionUnfollowed()` (callback API) | Public registration shape — wired to hub |

The collection event name is a single literal string — `FollowCollection.EventName()` returns `"collection.followed"` without a namespace suffix. The pattern passed to `Subscribe` is the same literal. Aggregate isolation still works because Asynx routes each event to the correct aggregate instance via the command's `AggregateID()` method (`c.Collection.Namespace.String()`).

---

### Download Queue Repository — `Asynx[downloadjob.Queue]`

| Pattern | Where registered | Purpose |
|---|---|---|
| `download.*.local` | `downloadqueue/internal/hooks.go::OnChanged()` (callback API) | Public registration shape — wired to hub and to the job runner |

`OnProgress` isn't a subscription: progress isn't a fact. The repository calls it from `Report`, at most once every `downloads.progress_interval`. `internal/lookout` looks once a second as long as a download moves; for one that had no byte for 3 seconds the repository calls it once more, without a speed and without a time left.

The job runner's callback only wakes it. It reads the queue on its own goroutine and sends its commands from there. A command sent from inside the callback would wait for itself.

---

## Use-Case Wiring

The repository container's `wireCallbacks()` registers cross-repository handlers using each repository's public callback API:

| Source callback | Reaction |
|---|---|
| `Arrow.OnArrowAdded` | `Graph.SyncDependencies(ctx, ns, &arrow)` |
| `Arrow.OnArrowUpdated` | `Graph.SyncDependencies(ctx, ns, arrow)` |
| `Arrow.OnArrowRemoved` | `Graph.RemoveDependencies(ctx, ns)`, `Graph.UnlinkExtension(ctx, ns)`, then `Runtime.Forget(ctx, ns)` |

The lifecycle repository (`app/repositories/lifecycle`) registers two further callbacks when the repositories container wires it (`wireLifecycle` → `lifecycle.Start`); no use case subscribes to anything:

| Source callback | Reaction |
|---|---|
| `Runtime.OnRuntimeEnded` | lifecycle `deps.OnRuntimeEnded` — stops the services that nothing needs any more, uninstalls orphaned dependencies, and hands an update's end to the settling (see [usecases.md § Services](usecases.md)) |
| `Downloads.OnChanged` | wakes the lifecycle's job runner |
| `Runtime.OnRuntimeEnded` | `arrow.KeepUsage` (`container.go::wireUsage`) — after an `_install` or `_update` that succeeded, has the arrow's folder measured and recorded (`Arrow.RecordUsage`). It runs in the background: a walk of a big folder inside the subscriber would hold every later event of that runtime, and waiting there for the arrow aggregate could close a circle between the two aggregates' workers. The container's shutdown ends and waits for it after the runtime drained and before the arrow store closes |

The end of **any** run stops the services that Quiver started and that no running arrow needs. The end is reported however the run ended, so a program that quits by itself, fails or is stopped all count. The end of a service's own run does the same, which is how the services of a service stop after it.

It then dispatches on `rt.LastReturn.Method`:

- **`MethodStop`** → uninstalls the arrow that has just stopped if it was only a dependency and nothing installed needs it any more.
- **`MethodUninstall`** → when it succeeded, `onUninstallEnded` walks the dep plan and stops/uninstalls each non-user-installed dep with no other live parents.
- **`MethodUpdate`** → the settling (`lifecycle/internal/settle`, `OnUpdateEnded`) closes the update bracket: it releases the row's remembered target and, on success, re-resolves the target and advances the row only if the target ref still stands at the target commit (`arrow.Advance`, then `runtime.ReconcileVersionBadge`), detached from the handler. quiver.core's own row settles the same way (its update steps end by handing over to `quiver self-update`, and a rolled-back swap is corrected by the old build adopting itself at boot). See [manifests/v0/versioning.md §8](manifests/v0/versioning.md).
- Other methods do nothing more.

These commands are sent with `Send`, never `SendWait`. The handler runs on the asynx worker of the arrow that ended, and one lock covers every decision to start or stop a service. Waiting there for another arrow's handlers would let two workers wait for each other.

---

## Hub Broadcasts

`RegisterHubProjections(hub)` runs after the app container has built the WebSocket hub and wires the runtime callbacks, both collection callbacks and both callbacks of the download queue to the hub's broadcast methods. This is where the "websocket feed" subscriptions live; it is not the catalog hub feed for arrows — those are wired directly inside the catalog projection (one fewer hop).

| Source callback | Hub method | DTO pushed |
|---|---|---|
| `Runtime.OnRuntimeBegun` | `BroadcastArrowRuntime` | `ArrowRuntime` |
| `Runtime.OnRuntimeEnded` | `BroadcastArrowRuntime` | `ArrowRuntime` |
| `Runtime.OnRuntimeInherited` | `BroadcastArrowRuntime` | `ArrowRuntime` |
| `Runtime.OnRuntimeRecovered` | `BroadcastArrowRuntime` | `ArrowRuntime` |
| `Runtime.OnRuntimeDetached` | `BroadcastArrowRuntime` | `ArrowRuntime` |
| `Runtime.OnRuntimePIDRecorded` | `BroadcastArrowRuntime` | `ArrowRuntime` |
| `Runtime.OnRuntimeOutdated` | `BroadcastArrowRuntime` | `ArrowRuntime` |
| `Runtime.OnRuntimeOutdatedCleared` | `BroadcastArrowRuntime` | `ArrowRuntime` |
| `Runtime.OnRuntimeStepAdvanced` | `BroadcastArrowRuntime` | `ArrowRuntime` |
| `Runtime.OnSideChanged` | `BroadcastArrowRuntime` | `ArrowRuntime` |
| `Collection.OnCollectionFollowed` | `BroadcastCollection` | `Collection` |
| `Collection.OnCollectionUnfollowed` | `BroadcastCollection` | `Collection{Namespace: ns}` (zero-valued except for the namespace, signalling deletion) |
| `Downloads.OnChanged` | `BroadcastDownloads` | the whole `Queue` |
| `Downloads.OnProgress` | `BroadcastDownloads` | the job's id and its `Progress` |

Arrow broadcasts go through the arrow repository's own subscribers directly: each calls `hub.BroadcastArrow` after the read-model write (or after the on-forget cleanup) instead of via a separate callback wiring. This keeps the projection's storage write and the broadcast on the same goroutine and event order.

### WebSocket DTO Push Map

The hub fans out to all registered API-version `Subscriber`s. The current v0 subscriber pushes JSON-serialized DTOs to its `Broadcaster[T]` clients on the routes below. See [websocket.md](websocket.md) for the connection lifecycle, namespace filtering (`StreamDef.Namespace`), and DTO field schemas.

| Domain event | API v0 channel(s) | Subscriber DTO |
|---|---|---|
| `arrow.added.*`, `arrow.retargeted.*`, `arrow.advanced.*`, `arrow.manifest_refreshed.*` | `/v0/arrow`, `/v0/arrow/:ns` | `dto.ArrowDTO` |
| `arrow.installed.*`, `arrow.uninstalled.*` | `/v0/arrow`, `/v0/arrow/:ns` | `dto.ArrowDTO` |
<<<<<<< HEAD
| `arrow.available_checked.*`, `arrow.app_recorded.*`, `arrow.user_installed.*`, `arrow.last_used.*` | `/v0/arrow`, `/v0/arrow/:ns` | `dto.ArrowDTO` |
=======
| `arrow.available_checked.*`, `arrow.user_installed.*`, `arrow.last_used.*`, `arrow.dropped.*`, `arrow.needed.*` | `/v0/arrow`, `/v0/arrow/:ns` | `dto.ArrowDTO` |
>>>>>>> 0bde1c23
| Asynx forget on arrow | `/v0/arrow`, `/v0/arrow/:ns` | `dto.ArrowDTO` |
| `runtime.begun.*` | `/v0/runtime`, `/v0/runtime/:ns` | `dto.ArrowRuntimeDTO` |
| `runtime.step_advanced.*` | `/v0/runtime`, `/v0/runtime/:ns` | `dto.ArrowRuntimeDTO` |
| `runtime.side_begun.*`, `runtime.side_advanced.*`, `runtime.side_ended.*` | `/v0/runtime`, `/v0/runtime/:ns` | `dto.ArrowRuntimeDTO` |
| `runtime.pid_recorded.*` | `/v0/runtime`, `/v0/runtime/:ns` | `dto.ArrowRuntimeDTO` |
| `runtime.ended.*` | `/v0/runtime`, `/v0/runtime/:ns` | `dto.ArrowRuntimeDTO` |
| `runtime.inherited.*` | `/v0/runtime`, `/v0/runtime/:ns` | `dto.ArrowRuntimeDTO` |
| `runtime.recovered.*` | `/v0/runtime`, `/v0/runtime/:ns` | `dto.ArrowRuntimeDTO` |
| `runtime.detached.*` | `/v0/runtime`, `/v0/runtime/:ns` | `dto.ArrowRuntimeDTO` |
| `runtime.outdated.*` | `/v0/runtime`, `/v0/runtime/:ns` | `dto.ArrowRuntimeDTO` |
| `runtime.outdated_cleared.*` | `/v0/runtime`, `/v0/runtime/:ns` | `dto.ArrowRuntimeDTO` |
| `collection.followed` | `/v0/collection`, `/v0/collection/:ns` | `dto.QuiverDTO` (namespace filter via `StreamDef.Namespace`) |
| Asynx forget on collection | `/v0/collection`, `/v0/collection/:ns` | `dto.QuiverDTO` (zero aggregate carrying the namespace) |
| `download.*.local` | `/v0/download` | `download.QueueEventDTO` |
| progress of the current download (no event) | `/v0/download` | `download.ProgressDTO` |

`runtime.step_advanced.*` is the high-frequency message — it fires on every step transition (`Running` → `Completed`/`Failed`). Runtime events push only on the runtime channels; the arrow catalog channels see no runtime traffic.

There is no `runtime.begun.*` namespace separation between Begin-Install / Begin-Execution / Begin-Stop / Begin-Update / Begin-Uninstall: all five commands emit the same `runtime.begun.<namespace>` event name, with the method discriminated by `rt.Execution.Method` inside the aggregate body. Subscribers that need the method must read the aggregate.

The run of a method beside a running arrow has event names of its own for the same reason: whoever reacts to an arrow starting or ending must not hear about it.

---

## Internal Reactions — The Wizard Drain

The single internal reaction is the runtime repository's `runtime.begun.*` subscription that wires Asynx events back into the wizard. It is the entire mechanism by which the system runs lifecycle steps:

```mermaid
sequenceDiagram
  participant UC as use case
  participant Repo as runtime repo
  participant AX as Asynx[ArrowRuntime]
  participant Reac as runtime.begun.* reaction
  participant Wiz as wizard
  participant Drain as drainExecution goroutine

  UC->>Repo: BeginInstall / BeginExecution / BeginStop / ...
  Repo->>AX: Send(BeginInstall)
  AX->>AX: emit runtime.begun.<ns>
  AX-)Reac: dispatch
  Reac->>Wiz: Start(ctx, RunRequest{...})
  Wiz-->>Reac: Execution
  Reac->>Drain: spawn (wg-tracked)
  loop wizard events
    Wiz-)Drain: StepStarted / StepCompleted / StepFailed
    Drain->>AX: Send(AdvanceStep)
    Wiz-)Drain: PID
    Drain->>AX: Send(RecordPID)
  end
  Wiz-)Drain: ended (channel close)
  Drain->>AX: Send(EndExecution{outcome})
```

Every wizard event becomes another Asynx command on the same `ArrowRuntime` aggregate. Those commands emit further events (`runtime.step_advanced.*`, `runtime.pid_recorded.*`, `runtime.ended.*`) that the WebSocket hub picks up. This single subscription closes the loop: a `Begin*` command from the use-case layer eventually produces an `EndExecution` event that triggers the cascade callbacks in the use-case layer.

The drain goroutine starts through the repository's `shutdown.Group` (`drains`). `Runtime.Shutdown` stops the wizard, stops the group (no new drains accepted, and the drains of runs that end with Core are waited for), and shuts down the Asynx instance last (see [Shutdown](#shutdown)).

The catalog calls a run makes as it ends (`CatalogHooks`) are handed to the runtime repository as functions, because `runtime.New` is itself built with the arrow repository's functions and neither can be built first. They run on the drain goroutine, which belongs to no Asynx worker pool. That is what makes it safe for them to wait on the arrow aggregate.

---

## Stop Path

There is no longer a `StopCoordinator` subscription. The stateless wizard refactor (PR #155) removed `wizard.Cancel(namespace)` and the per-namespace `context.CancelFunc` registry. Stop is now driven entirely by emitting a fresh `BeginStop` command — a normal Asynx command path, not a subscription side effect.

```mermaid
sequenceDiagram
  participant User
  participant UC as RuntimeUsecase
  participant Repo as runtime repo
  participant AX as Asynx[ArrowRuntime]
  participant Reac as runtime.begun.* reaction
  participant Wiz as wizard
  participant Proc as OS process

  User->>UC: Stop(namespace)
  UC->>Repo: BeginStop(ns)
  Repo->>Repo: assemble _stop steps from manifest
  Repo->>AX: Send(stop.Begin)
  Note over AX: precondition: state ∈ {Running, Detached}<br/>retries on ErrPipelineFailed<br/>(a conflict with a second process, or any other pipeline failure)
  AX->>AX: emit runtime.begun.<ns> (state=Stopping, method=_stop, with the run it stops)
  AX-)Reac: dispatch
  Reac->>Wiz: Start(ctx, RunRequest{Method:"_stop", Stops, Process, Steps:[...]})
  Wiz->>Proc: the signal steps, each waiting for the end
  Proc-->>Wiz: process exit
  Wiz-)Reac: events of the run
  Reac->>AX: EndExecution(Success)
  AX->>AX: emit runtime.ended.<ns>
  AX-)UC: OnRuntimeEnded (stop services nothing needs)
```

Two runs are drained during a stop:

1. The run that is stopped. It starts no further step, and when its process ends its drain finds that the row belongs to the stop. It then sends `stop.EndRun`, which marks that run as over inside the row (`Execution.Stops`), and its event `runtime.stopped.<ns>` has a name of its own so nothing takes it for the end of the arrow.
2. The `_stop` run. It decides: its end is the only `runtime.ended.<ns>`.

When the stop didn't end the program, `EndExecution` carries what still runs. The row is `running` again with the run that was being stopped, and `LastReturn` is the failed `_stop`. That event is broadcast like every other end, so a client that waits for the stop learns that it failed, and nothing has to ask. Nothing that reacts to a stopped arrow happens then: no dependency is stopped, nothing is uninstalled, and an update that needed the stop is refused with `ErrStateViolation`. If the program ends by itself later, the drain that follows it sends the usual end, and the row is `ready`.

Both commands target the same aggregate, so Asynx runs them one after the other: one process never has two commands for an aggregate in flight. The use-case layer hears only the end of the stop, and then stops the services nothing needs any more.

The retry loop in `runtime/internal/launch/launch.go::BeginStop` (5 attempts on `ErrPipelineFailed`) covers a conflict and every other pipeline failure. The only conflict comes from a second process that writes to the same store between the `Validate` and the append; `ErrPipelineFailed` also wraps store, projection and enqueue failures, and those are retried too. Inside one process Asynx runs the commands of an aggregate strictly one at a time, so the drain goroutine's `AdvanceStep` and `RecordPID` wait for the stop, or the stop for them, and never conflict with it. `ErrValidation` is never retried — it means the arrow is not in a stoppable state.

See [wizard.md § Cancel / Stop Flow](wizard.md#cancel--stop-flow) for the wizard-side perspective and the context of each run.

---

## Crash Recovery

`Runtime.Start(ctx)` calls `runtimeinternal.RecoverTransients` once at startup. This is **not** a subscription. It is one pass over the persisted aggregates, eight at a time, that finishes before anything else starts. Only ending a process that was left behind goes on after it, because that can take half a minute. A program counts as the same one as long as any process of it lives (`wizard.Living`). A row that can't be read just now, or whose end can't be written, is put off with what failed: the job runner does that again at its next wake, and an order for that arrow does it first. It sends these commands:

| What the row says | Process on record | Command |
|---|---|---|
| `Running` | the same one, no interface | none: the wizard follows it again and the run goes on |
| `Running` | the same one, with an interface | the process is ended, then `RecoverInterrupted` (state → Ready) |
| `Running` | gone, and somebody goes on in its place | `RecordPID` → `runtime.pid_recorded.<ns>`, then as above |
| `Running` | gone, or another program | `RecoverInterrupted` (state → Ready) |
| `Stopping` | the same one, no interface | `stop.TakeBack` → `runtime.recovered.<ns>` (state → Running, with the run that was being stopped) |
| `Stopping` | the same one, with an interface | the process is ended, then `RecoverInterrupted` (state → Ready) |
| `Stopping` | gone, and somebody goes on in its place | `stop.TakeBack` → `runtime.recovered.<ns>`, then as a running one |
| `Stopping` | gone | `RecoverInterrupted` (state → Ready) |
| `Installing` / `Updating` / `Uninstalling` | the same one | the process is ended, then `RecoverInterrupted` (state → Absent for installing, Ready for updating, and for uninstalling Ready, or Absent when the person did not install the arrow) |
| `Installing` / `Updating` / `Uninstalling` | every step had ended | the catalogue is stamped and `EndExecution` sent as a success, after every row was looked at |
| `Installing` / `Updating` / `Uninstalling` | the same one, and it can't be ended | `AdvanceStep` with the reason and `EndExecution` as failed (state → Absent for installing, Ready otherwise) |
| `Installing` / `Updating` / `Uninstalling` | gone, or another program | `RecoverInterrupted`, with the same states |
| `Draining` | ended if its step had an interface | `RecoverInterrupted` (state → Ready) |
| any state, with a method beside the arrow | ended | `side.End{cancelled}` → `runtime.side_ended.<ns>`, before the row itself is looked at |
| `Running`, saved without a birth | its number is in use by a program that is recognised as the arrow's | `RecordPID` → `runtime.pid_recorded.<ns>`, then as above |
| `Stopping`, saved without a birth | its number is in use by a program that is recognised as the arrow's | `stop.TakeBack` → `runtime.recovered.<ns>`, then as a running one |
| `Running` or `Stopping`, saved without a birth | its number is in use, and nobody can tell by whom | `RecordDetached` → `runtime.detached.<ns>` (state → Detached) |
| `Running`, `Stopping` or `Detached`, saved without a birth | its number was given to another program since | `RecoverInterrupted` (state → Ready) |
| `Ready` / `Absent` / `Detached` otherwise / `Removed` / `Outdated` | — | none |

The hub broadcasts these events through the runtime callback wiring, so a client that is connected sees the corrected row at once. A running arrow that is followed again sends no event, because its row didn't change.

See [runtime.md § PID Persistence and Crash Recovery](runtime.md#pid-persistence-and-crash-recovery) and [wizard.md § Crash Recovery](wizard.md#crash-recovery) for the full reconciliation algorithm.

---

## Shutdown

`quiver daemon` ends the context of `internal.Container.Start` on SIGINT and SIGTERM, and the container then goes through its phases (`shutdownPhases`), each with a budget of its own:

1. Requests stop.
2. The update commits that are in flight land.
3. The app drains: every aggregate, as below.
4. The engines end what they still hold.
5. The stores close, so a write that was in flight still reached an open one.
6. The folder is released ([One Core for a folder](#one-core-for-a-folder)).
7. The log closes last, so the others can still write to it.

A phase that takes longer than its budget is left behind and not waited for. A write that comes after its store closed is then lost, and the aggregate is read from the event store on the next start. A daemon that never exits would be worse.

`Runtime.Shutdown(ctx)`:

1. Calls `wizard.Shutdown(ctx)` — cancels the runs that end with the daemon and waits for them.
2. Stops the group of drains (`drains.Stop`) so no further drain goroutines spawn from late-arriving `runtime.begun.*` events.
3. Waits for the in-flight drain goroutines of runs that end with Core (`_install`, `_uninstall`, `_update`, `_stop`, and any run that holds a surface), of methods beside an arrow and of attached processes, for no longer than this phase's share of the context. The wizard can time out on one of them, and its drain would then never end. The drain of a plain `_execute` or custom method stops listening instead: that process is meant to outlive the daemon, so its events never close here, and the row stays `running` for the next Core to take back. Nothing is recorded after this phase.
4. Waits for the ports of the runs that just ended to be closed on the router. After half of this phase's share what is left is interrupted, and closed at the next start ([netbridge.md § Shutdown](netbridge.md#shutdown)).
5. Calls `axRuntime.Shutdown(ctx)` to stop the Asynx instance.

Before all of this `app.Container.Shutdown` stops the look for apps, the version check and the renewal of open ports, so none of them starts something new meanwhile.

Every phase runs even when an earlier one fails, and each gets its share of the time that is left when it begins. A process that refuses to stop would otherwise spend the whole budget in the wizard, and the aggregate would drain on a dead context: it would return at once and leave its last writes to land on a store that is closing.

See [wizard.md § Shutdown](wizard.md#shutdown) and [runtime.md § Shutdown](runtime.md#shutdown) for the engine-side details.

### One Core for a folder

Two Cores on one folder would each follow, end and record the same programs. So a Core holds its folder from before it opens anything in it until its stores are closed: an exclusive lock on `store/core.lock` (`internal/home.go`, over `core/filelock`). The system lets go of it when the process ends, however it ends, so a crash leaves nothing to clean up. The file stays, and holds the number of whoever held it last. That number is only true while somebody holds the lock, and nothing is ever signalled by it.

A file system without locks (some network shares) refuses the lock itself. Core then starts without it and says so in the log, since a second Core in that folder would stay unnoticed.

A second Core waits as long as the phases above can take, because after a self-update the new Core starts while the old one still ends. If the folder isn't free by then it says which folder is in use and exits without having opened a store. It listens before it waits, so that of two Cores started at once one loses the socket and ends before it touches a store.

### What a starting Core says

From the moment the socket is bound until the API serves, a small server on a loan of that listener (`gateway.Lender`, `api/v0/starting`, given by `internal/notice.go`) answers `starting` with the reason of the moment, and takes a shutdown over the local socket. So a client can tell a Core that migrates a big store from one that hangs, and the updater waits for the first as long as it says so.

A shutdown that comes this early ends the wait for the folder at once. Data that is being opened or migrated is finished first: the engines get a context without that cancellation, and Core leaves when it has everything open, through the phases above, without having begun its work. When it comes before anything was opened, nothing is.

The server then takes no more connections and answers every one it has already accepted, for 2 seconds at most. The ones after that go to the API itself, so no request, and above all no request to stop, is lost in between. `http.Server.Shutdown` isn't used for this: it drops a request that it reads after it was called.

### How a Core replaces itself

An update runs the new binary as `quiver self-update`, which detaches itself, because the Core that started it is what it has to stop. It opens the new binary first, since that file can go while the old Core ends. Then:

1. It asks for `POST /system/shutdown` and gets the program, its arguments and `started_by`. Nothing is swapped before that process and its socket are gone.
2. The binary is copied beside the old one, the old one is moved aside, and the last step is one rename, so there is never half a binary at the path.
3. It starts the new Core with the same arguments, and with `QUIVER_STARTED_BY` when the old one had an id, on every system.
4. It asks for `/health`. A Core that says `starting` is waited for as long as it says so: it may be migrating. One that says nothing for 30 seconds is ended, and any failure from step 2 on puts the old binary back and starts it the same way.

### Who ends an idle Core

The CLI starts a Core when none answers, and ends it after a command once nothing runs. A Core that says `starting` is waited for as long as it says so, and once that takes longer than 2 seconds the CLI says so too, one line on stderr. `quiver.pid` says: the CLI started the Core with this number, and may end it when it is idle. A Core the desktop app or a service manager started has no such file, and lives on. A Core of an earlier version holds no `core.lock`, so whether that number is its own can't be told: the CLI doesn't stop it and says so on stderr, with the number.

The CLI never signals a process. It compares the number in `quiver.pid` with the one in `core.lock`, and only when the lock is really held and the two are the same it asks for `POST /system/shutdown` over the local socket.

The socket the CLI talks to is always the one of `~/.quiver`, while `quiver.pid` and `core.lock` are in Core's home. With `QUIVER_HOME` set to another folder the two say nothing about each other, so the CLI then leaves every Core alone, and `quiver.pid` too.

| What the CLI finds | What it does |
|---|---|
| A Core that answers and holds the lock with the number of `quiver.pid` | Asks it to shut down, if nothing runs, and removes `quiver.pid` |
| A Core that answers and has another number | `quiver.pid` is a left-over: it goes, the Core stays |
| A Core that answers, and a lock nobody holds or without a number (an older Core, or one of another home) | Nothing |
| A Core that is starting | Nothing |
| No answer, and nobody holds the lock | Removes `quiver.pid` |
| No answer, and the lock is held | Says on stderr that Core is running but doesn't answer, with its number. The exit code of the command stays |

### One Core for a socket

A Core binds its socket file a moment before it listens on it. A second Core that dials in between is refused exactly as it is by the file a crash left behind, so an unanswered file says nothing about its owner. Whoever listens on a socket therefore holds an exclusive lock on the file beside it, `quiver.sock.lock` for `quiver.sock` (`core/gateway/transports`, over `core/filelock`), from before it looks at the socket file until it has closed the listener. Who doesn't get the lock says that a daemon is already running and leaves at once. Only the holder may take a socket file for a leftover and remove it, and only when the connection is refused: on Linux a full backlog means that somebody listens, and any other failure to dial says nothing, so the file stays. macOS calls a full backlog refused too, which only matters beside a Core of an earlier version.

Who closes lets go of the lock right after its file is gone. A successor can't lose in between: a self-update starts the new Core only when the old process has ended, and with it every lock it held, and whoever else sees that the socket is gone still has to start a process before that one asks for the lock.

The file of the lock stays. A Core of an earlier version holds no such lock, so the holder still dials before it removes anything, and an earlier version started at the same instant can still take the socket file of a newer one. When it closes, it removes the socket file only if that is still the one it bound.

---

## Event Fan-Out — Diagram

A single command from the use-case layer cascades through Asynx and any matching subscriptions in parallel:

```mermaid
flowchart LR
  CMD[Use case sends command<br/>e.g. AddArrow] --> AX[(Asynx[Arrow])]
  AX -->|emit arrow.added.ns| FAN((fan-out))
  FAN --> CATPROJ[catalog projection<br/>save row + BroadcastArrow]
  FAN --> GRAPHPROJ[graph projection<br/>save dep edges]
  FAN --> CB1[OnArrowAdded callback<br/>Graph.SyncDependencies]
  CATPROJ --> HUB[(WebSocket Hub)]
  HUB --> WS[/v0/arrow + /v0/arrow/:ns/]

  RT[Use case sends BeginInstall] --> AXR[(Asynx[ArrowRuntime])]
  AXR -->|emit runtime.begun.ns| RFAN((fan-out))
  RFAN --> REAC[runtime.begun.* reaction<br/>wizard.Start + drain]
  RFAN --> RHUB[OnRuntimeBegun → BroadcastArrowRuntime]
  REAC --> AXR
  AXR -->|step_advanced / pid_recorded / ended| RHUB2[OnRuntime* hub callbacks]
  RHUB2 --> HUB

  COL[Use case sends FollowCollection] --> AXC[(Asynx[Collection])]
  AXC -->|emit collection.followed| CFAN((fan-out))
  CFAN --> CSTORE[collection store save]
  CFAN --> CHUB[OnCollectionFollowed → BroadcastCollection]
  CHUB --> HUB
```

Each handler runs on its own goroutine (Asynx `ShardingOpts{Shards: 8, QueueDepth: 1000}`); ordering is preserved per-aggregate but not across aggregates. Failures in one handler do not block others — projections log and swallow transient I/O errors; callback errors are logged at `error` level.

---

## Summary

There are no longer separate "coordinator" and "websocket" sections — every subscription is just a handler on one of three Asynx instances, registered either directly inside a repository constructor or via the public callback API consumed by the repository / use-case containers. The single notable behavioral change from the previous spec is that **stop is no longer a subscription**: it is a `BeginStop` command, processed through the same `runtime.begun.*` reaction that handles every other lifecycle method.
