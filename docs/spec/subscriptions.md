# Quiver — Subscriptions & Handlers

## Overview

Subscriptions are the reactive layer. When a command is sent to an Asynx instance and an event is emitted, every registered handler whose pattern matches the event name fires asynchronously. Subscriptions wire the system together: cross-aggregate reactions, read-model projections, hub broadcasts, and execution-side-effect drains all live here.

`Asynx[T].Subscribe(pattern, handler)` matches event names against an anchored regex compiled from the pattern via `asynx.Topic`. Patterns are split into three segments by the first two dots (`{aggregate}.{action}.{id}`); literal segments are regex-quoted, a `*` in the trailing position becomes `.*` (greedy — id may contain dots), a `*` in the middle becomes `[^.]+` (one segment, no dots). All call sites in this layer use either `asynx.Topic("aggregate.action.*")` for namespaced events or a literal string like `"collection.followed"` for non-namespaced events. The handler receives an `Event[T]` envelope carrying both `Aggregate` (state after the command) and `PreviousAggregate` (state before). Asynx also exposes `OnForget(handler)`, which is invoked when an aggregate is forgotten via `Asynx[T].Forget(id)` — semantically a fourth "removal" channel separate from regular event names.

No read projections double as the query layer: `Asynx[T].Get()` is the canonical query path. Projections that exist write to side stores (catalog SQLite, graph dep edges, collection SQLite) for queries that the event store cannot answer directly (cross-aggregate listings, dependency graph lookups).

Three Asynx instances are subscribed across the app layer:

| Instance | Aggregate | Event name shape |
|---|---|---|
| `Asynx[domain.Arrow]` | Arrow catalog entries | `arrow.<verb>.<namespace>` |
| `Asynx[domainRuntime.ArrowRuntime]` | Per-arrow runtime state | `runtime.<verb>.<namespace>` |
| `Asynx[domain.Collection]` | Collection (followed quivers) | `collection.followed` (literal, not namespaced) |

The fourth Asynx instance in the codebase — `Asynx[ports.PortAllocation]` in `engine/netbridge` — is engine-internal and not exposed to the app layer; it is excluded from this spec.

Cross-references: see [domain.md](domain.md) for aggregate definitions, [commands.md](commands.md) for the commands that emit each event, [usecases.md](usecases.md) for the use-case orchestration that wires reactions, [websocket.md](websocket.md) for the hub layer that pushes broadcasts to clients, [wizard.md](wizard.md) for the stateless execution engine driven by the runtime reaction, and [runtime.md](runtime.md) for crash recovery and the PID-based stop path.

---

## Categories

Subscriptions fall into four categories, each with a distinct purpose and registration site:

| Category | What it does | Registered in |
|---|---|---|
| **Internal reactions** | In-process side effects on top of the same aggregate (e.g. drain wizard events back into Asynx) | Repository constructors |
| **Read-model projections** | Maintain SQLite tables that answer cross-aggregate queries | Repository constructors |
| **Use-case wiring** | Cross-aggregate orchestration (cascading uninstalls, closing the update bracket) | `app/usecases/container.go` and `app/repositories/container.go::wireCallbacks()` |
| **Hub broadcasts** | Push the full domain aggregate to the WebSocket fan-out hub | `app/repositories/container.go::RegisterHubProjections()` |

The repository layer registers internal reactions and read-model projections in its constructors. The app/repositories container wires cross-repository callbacks (`Arrow → Graph`, `Arrow → Runtime`) and exposes a separate `RegisterHubProjections` step that the app container calls after the WebSocket hub is built. The usecase layer subscribes to the public callback API (`OnRuntimeEnded`) for cross-aggregate workflows that span more than one repository.

There is no longer a single "StopCoordinator" subscription. The previous design had a `runtime.MarkStopping` subscription that called `wizard.Cancel(namespace)`; PR #155's stateless wizard refactor removed that surface entirely. See [Stop Path](#stop-path) below.

---

## Catalog — All Subscriptions

The table below enumerates every `Subscribe` and `OnForget` registration in the app layer, in the order each repository registers them at construction. Use-case-layer wiring is listed separately afterward.

### Arrow Repository — `Asynx[domain.Arrow]`

The arrow repository claims exactly one subscriber per arrow topic (`registerProjections` in `arrow/arrow.go`). Asynx runs concurrent subscribers of one topic in no particular order, so everything an arrow event has to do happens inside that one subscriber, in a fixed order: the `OnArrow*` callbacks first (dependency edges), then the read-model write, then the hub broadcast. A read model that could not be written is never announced.

| Pattern | Handler | Callbacks run first | Then |
|---|---|---|---|
| `arrow.added.*` | `projectAdded` | `OnArrowAdded` | Read-model write + `hub.BroadcastArrow` (upserted) |
| `arrow.advanced.*` | `projectUpdated` | `OnArrowUpdated` | Read-model write + broadcast |
| `arrow.manifest_refreshed.*` | `projectUpdated` | `OnArrowUpdated` | Read-model write + broadcast |
| `arrow.installed.*` | `projectInstallStamp` | — | Read-model write (stamps `InstalledAt`) + broadcast |
| `arrow.uninstalled.*` | `projectInstallStamp` | — | Read-model write (clears `InstalledAt`) + broadcast |
| `arrow.available_checked.*` | `projectVersionCheck` | — | Read-model write (`Available`) + broadcast |
| `arrow.user_installed.*` | `projectUsage` | — | Read-model write (`UserInstalled`) + broadcast |
| `arrow.last_used.*` | `projectUsage` | — | Read-model write (`LastUsedAt`) + broadcast |
| `OnForget` | `projectForgotten` | — | Read-model delete, then `OnArrowRemoved` callbacks, vault `DeleteWorkDir`, broadcast (removed) |

The graph repository has no subscription of its own: its edges are written by the `OnArrowAdded` / `OnArrowUpdated` / `OnArrowRemoved` callbacks the repositories container wires (see [Use-Case Wiring](#use-case-wiring)).

### Runtime Repository — `Asynx[domainRuntime.ArrowRuntime]`

| Pattern | Where registered | Purpose |
|---|---|---|
| `runtime.begun.*` | `runtime/internal/reactions.go::RegisterReactions()` | Starts a `wizard.Start()` execution, or follows a process that was adopted with `wizard.Attach()`, and a goroutine that drains its events back into Asynx via `AdvanceStep`, `RecordPID`, and `EndExecution` commands. |
| `runtime.side_begun.*` | `runtime/internal/siderun/siderun.go::SideRun()` | Runs a method beside a running arrow and records it with `AdvanceSide` and `EndSide`. |
| `runtime.side_*` | `runtime/internal/hooks.go::OnSideChanged()` (callback API) | The run beside the arrow began, moved on or ended — wired to hub and to nothing else |
| `runtime.begun.*` | `runtime/runtime.go::OnRuntimeBegun()` (callback API) | Public registration shape — wired to hub |
| `runtime.ended.*` | `runtime/runtime.go::OnRuntimeEnded()` (callback API) | Public registration shape — wired to hub and to usecases (`onRuntimeEnded`) |
| `runtime.stopped.*` | nobody | The run that a `_stop` ended is over. The end of the stop itself is what anyone wants to hear |
| `runtime.recovered.*` | `runtime/runtime.go::OnRuntimeRecovered()` (callback API) | Public registration shape — wired to hub |
| `runtime.detached.*` | `runtime/runtime.go::OnRuntimeDetached()` (callback API) | Public registration shape — wired to hub |
| `runtime.pid_recorded.*` | `runtime/runtime.go::OnRuntimePIDRecorded()` (callback API) | Public registration shape — wired to hub |
| `runtime.outdated.*` | `runtime/runtime.go::OnRuntimeOutdated()` (callback API) | Public registration shape — wired to hub |
| `runtime.outdated_cleared.*` | `runtime/runtime.go::OnRuntimeOutdatedCleared()` (callback API) | Public registration shape — wired to hub |
| `runtime.step_advanced.*` | `runtime/runtime.go::OnRuntimeStepAdvanced()` (callback API) | Public registration shape — wired to hub. This is the high-frequency feed — fires on every `AdvanceStep` |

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

## Use-Case Wiring

The repository container's `wireCallbacks()` registers cross-repository handlers using each repository's public callback API:

| Source callback | Reaction |
|---|---|
| `Arrow.OnArrowAdded` | `Graph.SyncDependencies(ctx, ns, &arrow)` |
| `Arrow.OnArrowUpdated` | `Graph.SyncDependencies(ctx, ns, arrow)` |
| `Arrow.OnArrowRemoved` | `Graph.RemoveDependencies(ctx, ns)` then `Runtime.Forget(ctx, ns)` |

The lifecycle repository (`app/repositories/lifecycle`) registers one further callback when the repositories container wires it (`wireLifecycle` → `lifecycle.Start`); no use case subscribes to anything:

| Source callback | Reaction |
|---|---|
| `Runtime.OnRuntimeEnded` | lifecycle `deps.OnRuntimeEnded` — cascades stops/uninstalls of orphaned dependencies (see [usecases.md § Stop Cascade](usecases.md)) and hands an update's end to the settling |

`OnRuntimeEnded` is the linchpin of the stop and uninstall cascades. It dispatches on `rt.LastReturn.Method`:

- **`MethodStop`** → `onStopEnded` cascades stops to non-shared service deps and may auto-uninstall the just-stopped arrow if it was a non-user-installed dep with no remaining live parents.
- **`MethodUninstall`** → `onUninstallEnded` walks the dep plan and stops/uninstalls each non-user-installed dep with no other live parents.
- **`MethodUpdate`** → the settling (`lifecycle/internal/settle`, `OnUpdateEnded`) closes the update bracket: it releases the row's remembered target and, on success, re-resolves the target and advances the row only if the target ref still stands at the target commit (`arrow.Advance`, then `runtime.ReconcileVersionBadge`), detached from the handler. quiver.core's own row settles the same way (its update steps end by handing over to `quiver self-update`, and a rolled-back swap is corrected by the old build adopting itself at boot). See [manifests/v0/versioning.md §8](manifests/v0/versioning.md).
- All other methods fall through with no side effect.

---

## Hub Broadcasts

`RegisterHubProjections(hub)` runs after the app container has built the WebSocket hub and wires all eight runtime callbacks plus both collection callbacks to the hub's broadcast methods. This is where the "websocket feed" subscriptions live; it is not the catalog hub feed for arrows — those are wired directly inside the catalog projection (one fewer hop).

| Source callback | Hub method | DTO pushed |
|---|---|---|
| `Runtime.OnRuntimeBegun` | `BroadcastArrowRuntime` | `ArrowRuntime` |
| `Runtime.OnRuntimeEnded` | `BroadcastArrowRuntime` | `ArrowRuntime` |
| `Runtime.OnRuntimeRecovered` | `BroadcastArrowRuntime` | `ArrowRuntime` |
| `Runtime.OnRuntimeDetached` | `BroadcastArrowRuntime` | `ArrowRuntime` |
| `Runtime.OnRuntimePIDRecorded` | `BroadcastArrowRuntime` | `ArrowRuntime` |
| `Runtime.OnRuntimeOutdated` | `BroadcastArrowRuntime` | `ArrowRuntime` |
| `Runtime.OnRuntimeOutdatedCleared` | `BroadcastArrowRuntime` | `ArrowRuntime` |
| `Runtime.OnRuntimeStepAdvanced` | `BroadcastArrowRuntime` | `ArrowRuntime` |
| `Runtime.OnSideChanged` | `BroadcastArrowRuntime` | `ArrowRuntime` |
| `Collection.OnCollectionFollowed` | `BroadcastCollection` | `Collection` |
| `Collection.OnCollectionUnfollowed` | `BroadcastCollection` | `Collection{Namespace: ns}` (zero-valued except for the namespace, signalling deletion) |

Arrow broadcasts go through the arrow repository's own subscribers directly: each calls `hub.BroadcastArrow` after the read-model write (or after the on-forget cleanup) instead of via a separate callback wiring. This keeps the projection's storage write and the broadcast on the same goroutine and event order.

### WebSocket DTO Push Map

The hub fans out to all registered API-version `Subscriber`s. The current v0 subscriber pushes JSON-serialized DTOs to its `Broadcaster[T]` clients on the routes below. See [websocket.md](websocket.md) for the connection lifecycle, namespace filtering (`StreamDef.Namespace`), and DTO field schemas.

| Domain event | API v0 channel(s) | Subscriber DTO |
|---|---|---|
| `arrow.added.*`, `arrow.advanced.*`, `arrow.manifest_refreshed.*` | `/v0/arrow`, `/v0/arrow/:ns` | `dto.ArrowDTO` |
| `arrow.installed.*`, `arrow.uninstalled.*` | `/v0/arrow`, `/v0/arrow/:ns` | `dto.ArrowDTO` |
| `arrow.available_checked.*`, `arrow.user_installed.*`, `arrow.last_used.*` | `/v0/arrow`, `/v0/arrow/:ns` | `dto.ArrowDTO` |
| Asynx forget on arrow | `/v0/arrow`, `/v0/arrow/:ns` | `dto.ArrowDTO` |
| `runtime.begun.*` | `/v0/runtime`, `/v0/runtime/:ns` | `dto.ArrowRuntimeDTO` |
| `runtime.step_advanced.*` | `/v0/runtime`, `/v0/runtime/:ns` | `dto.ArrowRuntimeDTO` |
| `runtime.pid_recorded.*` | `/v0/runtime`, `/v0/runtime/:ns` | `dto.ArrowRuntimeDTO` |
| `runtime.ended.*` | `/v0/runtime`, `/v0/runtime/:ns` | `dto.ArrowRuntimeDTO` |
| `runtime.recovered.*` | `/v0/runtime`, `/v0/runtime/:ns` | `dto.ArrowRuntimeDTO` |
| `runtime.detached.*` | `/v0/runtime`, `/v0/runtime/:ns` | `dto.ArrowRuntimeDTO` |
| `runtime.outdated.*` | `/v0/runtime`, `/v0/runtime/:ns` | `dto.ArrowRuntimeDTO` |
| `runtime.outdated_cleared.*` | `/v0/runtime`, `/v0/runtime/:ns` | `dto.ArrowRuntimeDTO` |
| `runtime.side_begun.*`, `runtime.side_advanced.*`, `runtime.side_ended.*` | `/v0/runtime`, `/v0/runtime/:ns` | `dto.ArrowRuntimeDTO` |
| `collection.followed` | `/v0/collection`, `/v0/collection/:ns` | `dto.QuiverDTO` (namespace filter via `StreamDef.Namespace`) |
| Asynx forget on collection | `/v0/collection`, `/v0/collection/:ns` | `dto.QuiverDTO` (zero aggregate carrying the namespace) |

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
  Repo->>AX: Send(BeginStop)
  Note over AX: precondition: state ∈ {Running, Detached}<br/>retries on ErrPipelineFailed<br/>(a conflict with a second process, or any other pipeline failure)
  AX->>AX: emit runtime.begun.<ns> (state=Stopping, method=_stop, with the run it stops)
  AX-)Reac: dispatch
  Reac->>Wiz: Start(ctx, RunRequest{Method:"_stop", Stops, Process, Steps:[...]})
  Wiz->>Proc: the signal steps, each waiting for the end
  Proc-->>Wiz: process exit
  Wiz-)Reac: events of the run
  Reac->>AX: EndExecution(Success)
  AX->>AX: emit runtime.ended.<ns>
  AX-)UC: OnRuntimeEnded → onStopEnded (cascade dep stops)
```

Two runs are drained during a stop:

1. The run that is stopped. It starts no further step while the stop lasts, and when it ends in that time its drain finds that the row belongs to the stop. It then sends `EndStoppedRun`, which marks that run as over inside the row (`Execution.Stops`), and its event `runtime.stopped.<ns>` has a name of its own so nothing takes it for the end of the arrow.
2. The `_stop` run. It decides: its end is the only `runtime.ended.<ns>`.

When the stop didn't end the program, `EndExecution` carries what still runs. The row is `running` again with the run that was being stopped, and `LastReturn` is the failed `_stop`. That event is broadcast like every other end, so a client that waits for the stop learns that it failed, and nothing has to ask. Nothing that reacts to a stopped arrow happens then: no dependency is stopped, nothing is uninstalled, and an update that needed the stop is refused with `ErrStateViolation`. The drain answers the end of the stop once the row has it, or with the error when it could not be written. The run that was being stopped goes on with its next step only when the row has it. When it ends later, its drain sends the usual end, and the row is `ready`.

Both commands target the same aggregate, so Asynx runs them one after the other: one process never has two commands for an aggregate in flight. The use-case layer hears only the end of the stop, and then stops the dependencies nothing needs any more.

The retry loop in `runtime/internal/launch/launch.go::BeginStop` (5 attempts on `ErrPipelineFailed`) covers a conflict and every other pipeline failure. The only conflict comes from a second process that writes to the same store between the `Validate` and the append; `ErrPipelineFailed` also wraps store, projection and enqueue failures, and those are retried too. Inside one process Asynx runs the commands of an aggregate strictly one at a time, so the drain goroutine's `AdvanceStep` and `RecordPID` wait for the stop, or the stop for them, and never conflict with it. `ErrValidation` is never retried — it means the arrow is not in a stoppable state.

See [wizard.md § Cancel / Stop Flow](wizard.md#cancel--stop-flow) for the wizard-side perspective and the context of each run.

---

## Crash Recovery

`Runtime.Start(ctx)` calls `RecoverTransients` of `runtimeinternal.Recovery` once at startup. This is **not** a subscription. It is one pass over the persisted aggregates, eight at a time, that finishes before anything else starts. Only ending a process that was left behind goes on after it, because that can take half a minute. A program counts as the same one as long as any process of it lives (`wizard.Living`). A row that can't be read, or whose end can't be written, is logged and stays as it is until the next start. It sends these commands:

| What the row says | Process on record | Command |
|---|---|---|
| `Running` | the same one, no interface | none: the wizard follows it again and the run goes on |
| `Running` | the same one, with an interface | the process is ended, then `RecoverInterrupted` (state → Ready) |
| `Running` | gone, or another program | `RecoverInterrupted` (state → Ready) |
| `Stopping` | the same one, no interface | `TakeBack` → `runtime.recovered.<ns>` (state → Running, with the run that was being stopped) |
| `Stopping` | the same one, with an interface | the process is ended, then `RecoverInterrupted` (state → Ready) |
| `Stopping` | gone | `RecoverInterrupted` (state → Ready) |
| `Installing` / `Updating` / `Uninstalling` | the same one | the process is ended, then `RecoverInterrupted` (state → Absent) |
| `Installing` / `Uninstalling` | every step had ended | the catalogue is stamped and `EndExecution` sent as a success, after every row was looked at |
| `Installing` / `Updating` / `Uninstalling` | the same one, and it can't be ended | `AdvanceStep` with the reason and `EndExecution` as failed (state → Absent for installing, Ready otherwise) |
| `Installing` / `Updating` / `Uninstalling` | gone, or another program | `RecoverInterrupted` (state → Absent) |
| `Draining` | ended if its step had an interface | `RecoverInterrupted` (state → Ready) |
| any state, with a method beside the arrow | ended | `EndSide{cancelled}` → `runtime.side_ended.<ns>`, before the row itself is looked at |
| `Running` or `Stopping`, saved without a birth | its number is in use | `RecordDetached` → `runtime.detached.<ns>` (state → Detached) |
| `Running`, `Stopping` or `Detached`, saved without a birth | its number is free | `RecoverInterrupted` (state → Ready) |
| `Ready` / `Absent` / `Detached` otherwise / `Removed` / `Outdated` | — | none |

The hub broadcasts these events through the runtime callback wiring, so a client that is connected sees the corrected row at once. A running arrow that is followed again sends no event, because its row didn't change.

See [runtime.md § PID Persistence and Crash Recovery](runtime.md#pid-persistence-and-crash-recovery) and [wizard.md § Crash Recovery](wizard.md#crash-recovery) for the full reconciliation algorithm.

---

## Shutdown

There is no SIGTERM/SIGINT signal handler in `cmd/quiver/daemon.go` today. `daemon.go` calls `internal.Container.Start(ctx, host, port)`, which blocks on `c.API.Run(host, port)` (Gin's `Run`). When Gin returns, the goroutine returns and the process exits without calling `App.Shutdown` or the engine container's shutdown hooks.

`App.Shutdown(ctx)` exists and delegates to `Runtime.Shutdown(ctx)`, which:

1. Calls `wizard.Shutdown(ctx)` — cancels the runs that end with the daemon and waits for them.
2. Stops the group of drains (`drains.Stop`) so no further drain goroutines spawn from late-arriving `runtime.begun.*` events.
3. Waits for the in-flight drain goroutines of runs that end with Core (`_install`, `_uninstall`, `_update`, `_stop`, and any run that holds a surface), of methods beside an arrow and of attached processes, for no longer than this phase's share of the context. The wizard can time out on one of them, and its drain would then never end. The drain of a plain `_execute` or custom method stops listening instead: that process is meant to outlive the daemon, so its events never close here, and the row stays `running` for the next Core to take back. Nothing is recorded after this phase.
4. Calls `axRuntime.Shutdown(ctx)` to stop the Asynx instance.

Before all of this `app.Container.Shutdown` stops the look for apps and the version check, so none of them starts something new meanwhile.

Because nothing wires this to a process signal, in practice the daemon currently terminates abruptly. Subscriptions stop firing the moment the process dies; partial executions are surfaced on the next start by `RecoverTransients`.

See [wizard.md § Shutdown](wizard.md#shutdown) and [runtime.md § Shutdown](runtime.md#shutdown) for the engine-side details.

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
