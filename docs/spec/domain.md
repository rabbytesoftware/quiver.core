# Quiver — Domain Model

## Overview

The `internal/domain` package is the pure model. It defines the value types, enums,
identity rules, and state machines that the rest of the system rotates around.
There are no repositories, services, or I/O concerns here — just the shapes and
invariants the app and engine layers preserve.

Three persistent aggregates live in this layer:

| Aggregate     | Identity (key)                            | Source file                                  |
|---------------|-------------------------------------------|----------------------------------------------|
| `Arrow`       | `Namespace` (carries an `@selector` suffix) | `internal/domain/arrow.go`                 |
| `ArrowRuntime`| `Namespace` (the same namespace as Arrow) | `internal/domain/runtime/arrow_runtime.go`   |
| `Collection`  | `Namespace` (3-segment, no `@ref`)        | `internal/domain/collection.go`              |

The Arrow aggregate is the canonical record of a catalogued `namespace@selector` — its
manifest data, target compilation, the version it has installed, and bookkeeping. The runtime aggregate is the
volatile execution context for that same namespace. The collection aggregate is a
followed catalog of arrows.

Asynx persists each aggregate as an event log: every command emits an event whose
payload is a JSON Patch (RFC 6902) diff of the aggregate before and after the
transition. Snapshots are written periodically so that replay does not require
walking the entire log on every read. Fat aggregates are tolerated — only the
fields that changed appear in any one diff.

Cross-references:
[entities.md](entities.md) ·
[manifests/v0/versioning.md](manifests/v0/versioning.md) ·
[manifests/v0/arrow.md](manifests/v0/arrow.md) ·
[commands.md](commands.md) ·
[subscriptions.md](subscriptions.md)

---

## 1. Identity: `Namespace`

`Namespace` is the single string-typed identifier used across the domain. It is
the aggregate key for `Arrow`, `ArrowRuntime`, and `Collection`. A namespace has
two parts joined by `@`:

```
domain.tld/user/repo[/auid][@ref]
```

The bare portion (left of `@`) names the software; the optional suffix names
what to follow. For a catalog row the suffix is a **selector** — a channel
(`stable`), a constraint (`v1.*`), a pinned tag or branch (`v1.2.3`, `main`), or a
commit — and an update never changes it; a switch, which only the user starts, writes
the row under the new name. The same namespace
without a suffix refers to the software in the abstract; no catalog row is keyed
by one. Which version a row has installed is state inside it (`Resolved`), not
part of the key. See [manifests/v0/versioning.md](manifests/v0/versioning.md).

| Form                                         | Bare segments | Has ref | Meaning                                            |
|----------------------------------------------|---------------|---------|----------------------------------------------------|
| `github.com/valve/steamcmd`                  | 3             | no      | Standalone arrow, version unspecified              |
| `github.com/valve/steamcmd@v1.2.3`           | 3             | yes     | Standalone arrow pinned to tag `v1.2.3`            |
| `github.com/valve/steamcmd@stable`           | 3             | yes     | Standalone arrow following its `stable` channel    |
| `github.com/char2cs/gaming.quiver/cs2`       | 4             | no      | Quiver-hosted arrow `cs2` inside a collection      |
| `github.com/char2cs/gaming.quiver/cs2@main`  | 4             | yes     | The same arrow pinned to branch `main`             |

Validation rules (`Namespace.Validate`):

- Must not be empty.
- Bare portion must split into 3 or 4 non-empty segments by `/`.

Helpers:

- `BareNamespace()` strips `@ref`.
- `Ref()` returns the ref portion (or `""`).
- `IsGlob()` is true when the ref contains `*`.
- `WithRef(r)` returns a fresh namespace with the ref replaced (`""` clears it).
- `GetQUID()` returns the first three segments — the **Quiver-Unique IDentifier**
  for either an arrow or a collection.
- `GetAUID()` returns the fourth segment when present (Quiver-hosted arrows
  only).
- `IsQuiverHosted()` is true when the namespace has 4 bare segments.
- `Domain()` returns the first segment (e.g. `github.com`).
- `CloneURL()` synthesises an HTTPS URL from the first three segments.

The constants `MethodInstall`, `MethodUninstall`, `MethodUpdate`,
`MethodExecute`, and `MethodStop` (all underscore-prefixed) are the reserved
lifecycle method names. `latest` has no special meaning as a suffix — it is
classified like any other selector.

---

## 2. `Arrow` aggregate

The `Arrow` struct is the canonical record for one catalogued `namespace@selector`.
The same struct doubles as a parsed-but-not-yet-installed manifest (vault and
manifold contexts) — in those uses the installation fields stay zero.

### Fields

| Field                  | Type                                | Purpose                                                               |
|------------------------|-------------------------------------|-----------------------------------------------------------------------|
| `Namespace`            | `Namespace`                         | Aggregate key, `namespace@selector`. Never changes for the life of the aggregate: a switch writes another one and forgets this one. |
| `ArrowMeta`            | embedded                            | Display metadata — see below.                                         |
| `Variables`            | `[]Variable`                        | User-configurable parameters declared by the manifest.                |
| `Netbridge`            | `[]netbridge.PortDef`               | Required network ports.                                               |
| `Targets`              | `map[OS]Target`                     | Per-OS execution recipes — already compiled from manifest globs.      |
| `Extends`              | `*Extends{Arrow, Type}`             | The arrow this one is an extension of, and as which type; `nil` for every other arrow. |
| `Extensions`           | `[]ExtensionType`                   | The types of extension this arrow accepts, in the manifest's order. Each has `Key`, `Label`, `Plural`, `Rules` (a `StepRule{Fetch, Run}` for each method it lists, under the manifest's name of it) and `Allow`. |
| `Readme`               | `string`                            | The prose around the manifest block of an `ARROW.md`; empty for `arrow.yaml`. It is here and not in `ArrowMeta`, because every catalog and search row embeds `ArrowMeta`. |
| `InstalledAt`          | `time.Time`                         | When what is on disk was put there: written when an install transitions to `ready`, and by an adoption that records another commit or version than the row had, also on a new row. The same version announced again keeps it, and an update does too, because its job says so. Zero until then and again after an uninstall. A manifest that creates a row without a commit (a seeded one, or one of a collection) says nothing about the disk and leaves it zero. |
| `LastUsedAt`           | `time.Time`                         | Timestamp written when an `_execute` run completes successfully; zero if the arrow has never been run. |
| `UserInstalled`        | `bool`                              | True when a user explicitly installed this arrow; false for deps.     |
| `Dropped`              | `bool`                              | True from the update that drops this dependency, or that installs it anew, until it is uninstalled or something needs it. |
| `Brought`              | `bool`                              | True for a marked row that was installed after it was marked: an update brought it and isn't recorded yet. Set with `InstalledAt`, ends with `Dropped`. |
| `SelectorKind`         | `SelectorKind`                      | How the selector is followed: `pin` (the zero value), `channel`, `constraint`, `commit`, refined by the ref it named at creation (`pin:tag`, `pin:branch`, `channel:ordered`, `channel:pointer`, `channel:branch`; `Family()` maps back). Decided at creation and stored. |
| `Resolved`             | `Resolved{Ref, Commit, Fingerprint}`| What is installed: the ref, its full commit, and a fingerprint (the commit today). Moved only by an advance or an adoption. |
| `Available`            | `*Available{Ref, Commit}`           | What the last version check found ahead of `Resolved`; `nil` when current. "Outdated" is derived from it. |
| `Stars`                | `*int`                              | The repository's stars; `nil` when they were never learned, which is not 0. |
| `StarsCheckedAt`       | `time.Time`                         | When the host was last asked for them, also when it didn't answer; zero if never. |
| `AppPlaced`            | `*bool`                             | Whether the install or update placed an app that can be started; `nil` when that isn't known (a row from before it was recorded, nothing installed). An uninstall clears it. |
| `SwitchedFrom`         | `Namespace`                         | The row this one took over from when the arrow was switched to another version; empty otherwise. It lets a repeated switch find that it is done. |

`ArrowMeta` carries: `Name`, `Description`, `License`, `URL`,
`Maintainers []Credit`, `Credits []Credit`, `Tags []string`, `Media`, and `Generator *ArrowGenerator`
(name, confidence, warnings, the `assessment.Assessment` of each platform and the warnings of
the whole arrow) on a manifest Fletcher synthesized; `Origin()` is `inferred` when
`Generator.Name` is set, `declared` otherwise, and `Confidence()` returns the generator's
confidence (empty when declared). `HostConfidence(os)` returns the level on one platform, empty when
the arrow is declared, doesn't cover it, or was made before the platforms were kept apart. Maximum lengths `MaxNameLength = 255` and
`MaxDescriptionLength = 1000` apply.

There is no version field. An arrow's version is the ref it resolved to,
`Resolved.Ref` — never the selector in its `Namespace`, which names what is
followed (`stable` is not a release). Whether anything is on disk is
`InstalledAt`'s to say. See
[manifests/v0/versioning.md §7](manifests/v0/versioning.md).

A `Credit` is `{Name, Email, URL}`; only `Name` is required.

### Extensions

`extensionfit.ExtensionFit(parent, extension, platform)` is the one answer to whether an arrow
accepts an extension. It reads two arrows and nothing else, and lists every `Problem{Rule, Method,
Step, Text}`; none means it fits. `NeverAllowed(extension, platform)` is the part of it that needs no parent, which the ruleset asks as well. `ClosestFit` asks several versions of the parent and answers with
the one that has the fewest problems, so one version that accepts the extension is enough, and no
version at all accepts nothing. `ExtensionType.RuleFor` holds the exception that an `update` that
isn't listed follows `install`. `allowance.Allowance` names the two things a type can allow, and
`extensiontopic.ExtensionTopic(parent)` is the topic its extensions carry. The rules themselves:
[manifests/v0/arrow.md §3.5](manifests/v0/arrow.md).

### Identity & versioning

Each `(namespace, selector)` pair is a **distinct aggregate**. There is no
single Arrow that owns a list of versions. `pkg@v1.*` and `pkg@v2.*` are two
separate aggregates with two separate event streams; deduplication, dependency
resolution, and uninstall walk them independently. An update never creates a
new aggregate: it advances `Resolved` on the same one (`arrow.advanced`).
Switching what an arrow follows writes the aggregate of the new name
(`arrow.retargeted`), with what is carried over from the old one, and then forgets
the old one ([versioning.md §1.1](manifests/v0/versioning.md)).

When a user runs `quiver remove`, only arrows with `UserInstalled = true` are
candidates; dependency-only arrows are removed by orphan detection on uninstall.

An extension is an Arrow of its own too: it has its own row, steps, state, version
and folder. Which row it is installed in is no field of the Arrow. The graph
repository keeps it beside the dependency edges, and an extension never counts as
a dependency of its parent or the other way round.

### Manifest mode vs installed mode

| Use site                      | `InstalledAt` | `UserInstalled`/`SelectorKind`/`Resolved`/`Available` | Notes                          |
|-------------------------------|---------------|-------------------------------------------------------|--------------------------------|
| Vault entry / manifold output | zero          | zero/empty                                            | Pure manifest data             |
| Arrow aggregate (catalogued)  | zero until `_install` succeeds or an adoption stamps it | populated                            | Result of an add, adoption or dependency install |

The same struct serves both modes; the app layer decides which fields are valid
in each context.

---

## 3. `ArrowState` and the runtime state machine

`ArrowState` is a string enum defined alongside `Arrow` because it is meaningful
to both the runtime aggregate and the manifest-time `Method.AvailableIn`
declarations.

| Constant                  | Value             |
|---------------------------|-------------------|
| `ArrowStateAbsent`        | `"absent"`        |
| `ArrowStateInstalling`    | `"installing"`    |
| `ArrowStateUpdating`      | `"updating"`      |
| `ArrowStateReady`         | `"ready"`         |
| `ArrowStateRunning`       | `"running"`       |
| `ArrowStateStopping`      | `"stopping"`      |
| `ArrowStateDraining`      | `"draining"`      |
| `ArrowStateDetached`      | `"detached"`      |
| `ArrowStateUninstalling`  | `"uninstalling"`  |
| `ArrowStateRemoved`       | `"removed"`       |
| `ArrowStateOutdated`      | `"outdated"`      |

`IsActive()` returns true for `running`, `stopping`, `draining`, `installing`,
`updating`. `CanTransitionTo(target)` consults the explicit transition map
declared at the top of `arrow.go` and shown below — the diagram and that map
are the same set of edges, in both directions: every edge drawn here is in the
map, and every edge in the map is drawn here.

```mermaid
stateDiagram-v2
    [*] --> absent : aggregate created
    absent --> ready
    ready --> running
    ready --> installing
    ready --> uninstalling
    ready --> updating
    ready --> outdated
    running --> stopping
    running --> detached
    stopping --> ready
    stopping --> draining
    stopping --> detached
    draining --> ready
    detached --> ready
    detached --> stopping
    detached --> running
    installing --> ready
    installing --> absent
    uninstalling --> absent
    uninstalling --> ready
    updating --> ready
    outdated --> ready
    outdated --> running
    outdated --> uninstalling
    removed --> [*]
```

`removed` is terminal — the transition map for it is empty. The only path that
reaches `removed` is `uninstalling` followed by an explicit removal event in
the runtime store, after `uninstalling` itself transitions to `absent`.

### `outdated` is a badge, not a gate

`outdated` says an update is *available*, not that one is *required*. An arrow
sitting there is still installed and still idle, so it still runs: `outdated`
reaches `running` directly, and `BeginExecution` accepts it anywhere it accepts
`ready`. Applying an update is always an explicit trigger — never a precondition
the user has to satisfy before the arrow can be used again.

The one exception is an `outdated` whose `PendingDepSync` has `AddedDeps`: an
update recorded that the arrow needs more than is installed, which is a genuine
reason not to run it. `ArrowRuntime.NeedsDependencies` tells the two apart.
`RemovedDeps` alone hold nothing up.

### Update preserves the prior install

`updating` is only reachable from `ready`, and failures fall back to `ready` —
the previous installation is never destroyed by a failed update, nor by one the end of
Core cuts off. Only a
successful `_uninstall` (via `absent` then `removed`) ever clears an arrow.

---

## 4. `Target` and `TargetLifecycle`

A `Target` is one OS-specific execution recipe inside an Arrow. The `Targets`
map on the Arrow aggregate is keyed by `OS` after compilation (manifest-level
globs and underscore-prefixed abstract targets are resolved at vault time, not
domain time).

| `Target` field   | Type                          | Purpose                                                       |
|------------------|-------------------------------|---------------------------------------------------------------|
| `Requirements`   | `Requirement`                 | CPU / RAM / disk minimums for this OS.                        |
| `Tools`          | `[]DependencyEdge`            | Install-time arrow dependencies.                              |
| `Services`       | `[]DependencyEdge`            | Arrows that run while this one runs. `_execute` starts them.  |
| `Exports`        | `map[string]string`           | Static key/value exports made available to dependents.        |
| `Expose`         | `Expose`                      | CLI and desktop entries to place on the host (`ExposeEntry`: `Name`, `Path`, `Icon`, `Categories`). |
| `Lifecycle`      | `TargetLifecycle`             | The five reserved step lists.                                 |
| `Methods`        | `map[string]Method`           | Developer-defined custom actions.                             |
| `MethodOrder`    | `[]string`                    | Their names, in the order the manifest has them.              |

`TargetLifecycle` carries five named `step.StepList` slices: `Install`, `Update`,
`Execute`, `Stop`, `Uninstall`. Each corresponds to one of the underscore
methods. `Update` is an authored override of the default install→uninstall→
install dance.

`Arrow.StartBlock(os)` says what keeps an arrow from being started on one platform:

| `StartBlock` | When |
|---|---|
| `no_target` | The arrow isn't made for the platform. |
| `no_steps` | `Execute` has no steps. |
| `no_app` | A step the start can't go on without runs `${ARROW_APP}`, and `AppPlaced` is false. `nil` doesn't block: an old row is still offered. |
| empty | Nothing: it can be started. |

`Arrow.Startable(os)` is true when nothing blocks it. It is the only place that decides it:
the runtime refuses an `_execute` by it, the arrow list and stream report it, and the
detail's `methods` list `execute` by it.

---

## 5. `OS` enum

`OS` is a string of the form `goos/goarch`. The valid set is closed:

| Constant         | Value             | OS family | Architecture |
|------------------|-------------------|-----------|--------------|
| `OSLinuxAMD64`   | `linux/amd64`     | Linux     | amd64        |
| `OSLinuxARM64`   | `linux/arm64`     | Linux     | arm64        |
| `OSWindowsAMD64` | `windows/amd64`   | Windows   | amd64        |
| `OSWindowsARM64` | `windows/arm64`   | Windows   | arm64        |
| `OSDarwinAMD64`  | `darwin/amd64`    | macOS     | amd64        |
| `OSDarwinARM64`  | `darwin/arm64`    | macOS     | arm64        |

`AllOS()` enumerates them. Predicates `IsLinux`, `IsWindows`, `IsDarwin`,
`IsAMD64`, `IsARM64` partition the set. `CurrentOS()` joins
`runtime.GOOS + "/" + runtime.GOARCH` and returns it as-is — unrecognised
combinations (e.g. `freebsd/amd64`) round-trip through the type but fail
`IsValid()`.

---

## 6. Variables

`Variable` describes one user-configurable parameter declared in the manifest.

| Field         | Type           | Notes                                                          |
|---------------|----------------|----------------------------------------------------------------|
| `Name`        | `string`       | Required; max 255 chars.                                       |
| `Description` | `string`       | Free text.                                                     |
| `Default`     | `string`       | Used when the user does not supply a value.                    |
| `Values`      | `[]string`     | When non-empty, restricts allowed values (select-style).       |
| `Min`/`Max`   | `int`          | Numeric bounds; `Max > 0 && Min > Max` is rejected.            |
| `Sensitive`   | `bool`         | Hides the value from logs and the wizard echo.                 |
| `Type`        | `VariableType` | One of `string`, `number`, `boolean`, `select`.                |

`Variable.Validate()` enforces: non-empty name, name length, the min/max sanity
check, and `Default` membership in `Values` when `Values` is non-empty.

`VariableType` values:

| Constant              | Value       |
|-----------------------|-------------|
| `VariableTypeString`  | `string`    |
| `VariableTypeNumber`  | `number`    |
| `VariableTypeBoolean` | `boolean`   |
| `VariableTypeSelect`  | `select`    |

The `IsString`, `IsNumber`, `IsBoolean`, `IsSelect`, and `IsValid` predicates
are pointer methods on `VariableType`.

---

## 7. `Requirement`

| Field      | Type | Min  |
|------------|------|------|
| `CpuCores` | int  | 1    |
| `MemoryGB` | int  | 1    |
| `DiskGB`   | int  | 1    |

`IsValid()` returns true iff every field meets its minimum. `Validate()` returns
an error naming the first violated field. There is **no** OS list here —
platform coverage is expressed by which keys appear in the `Targets` map.

---

## 8. `Method`

| Field         | Type                | Notes                                                    |
|---------------|---------------------|----------------------------------------------------------|
| `AvailableIn` | `[]ArrowState`      | The runtime states from which the method is callable.    |
| `Steps`       | `step.StepList`     | The same step list type used by lifecycle stages.        |

The reserved underscore methods (`_install`, `_uninstall`, `_update`, `_execute`,
`_stop`) are not stored here — they live as `TargetLifecycle` fields. Authors
add named methods (`backup`, `flush-cache`, …) gated by their valid states.

`MethodEntry` is one entry of what an arrow can do: `Name` as it is stored
(`_execute`, `backup`), `AvailableIn`, and the `Consent` to ask for before it
runs. `consent.Consent` is `Required` and a list of `consent.Permission`: a
`Type` (`internet`), the `Arrow` whose ports they are, and the names of the
`Ports`.

Two functions read a manifest and touch nothing else. `methodports.MethodPorts`
gives the ports a method uses. `stepreferences.StepReferences` gives the names
in `${…}` that a list of steps uses.

---

## 9. `DependencyEdge`

A resolved dependency link between two arrows. Used inside `Target.Tools` and
`Target.Services`.

| Field        | Type        | Notes                                                                      |
|--------------|-------------|----------------------------------------------------------------------------|
| `Namespace`  | `Namespace` | The dependency's namespace as declared.                                    |
| `Constraint` | `string`    | The declared selector. The dependency's row is `bare@<Constraint>` (or the namespace's own ref when empty), never the ref it resolves to. |
| `Type`       | `DepType`   | `tool` or `service`.                                                       |

`DepType` values: `ToolDep = "tool"`, `ServiceDep = "service"`. Tools must be
present at install time. Services are installed with the arrow and run while it
runs: starting it starts them, and they stop when no running arrow needs them.

---

## 10. `netbridge` subpackage

`PortDef` and `Protocol` model what a manifest declares. `PortRequest` (`Name`,
`Protocol`, `Preferred`, `Chosen`) asks the engine for a number: `Preferred` may be
replaced by another one, `Chosen` is the person's and is had or refused with a
`PortTakenError` (`Name`, `Number`). And `ReservedPort` (`Name`,
`Protocol`, `Number`, `Open`) is what an arrow holds. See [netbridge.md](netbridge.md).

`PortDef` (`internal/domain/netbridge/port_def.go`):

| Field      | Type       | Notes                                  |
|------------|------------|----------------------------------------|
| `Name`     | `string`   | Required.                              |
| `Protocol` | `Protocol` | One of `tcp`, `udp`, `tcp/udp`.        |
| `Default`  | `int`      | Optional; `[1, 65535]` when non-zero.  |
| `Required` | `bool`     | When true, missing assignment fails.   |

`Protocol` constants: `ProtocolTCP`, `ProtocolUDP`, `ProtocolTCPUDP`. Predicates
`IsTCP`, `IsUDP`, `IsTCPUDP`, `IsValid` are exported.

`PortDef.Validate()` rejects empty names, out-of-range defaults, and unknown
protocols.

---

## 11. `runtime` subpackage — the `ArrowRuntime` aggregate

The runtime aggregate captures the volatile lifecycle state for one installed
namespace. It is created lazily when an `_install` execution begins and
recovered on process restart.

### `ArrowRuntime`

| Field            | Type            | Purpose                                                         |
|------------------|-----------------|-----------------------------------------------------------------|
| `Ref`            | `Namespace`     | Aggregate key — same `namespace@selector` as the matching Arrow. |
| `State`          | `ArrowState`    | Current state from §3.                                          |
| `Execution`      | `*Execution`    | Non-nil only while a method is in flight.                       |
| `LastReturn`     | `*Return`       | The most recent finished execution's outcome.                   |
| `LastJobReturn`  | `*Return`       | How the last run of a download job ended. A later run without a job leaves it, so a job is judged by its own run. |
| `SideRun`        | `*Execution`    | The method that runs beside the running arrow, one at a time.   |
| `Unended`        | `Processes`     | The programs of earlier runs that could not be ended, one entry each: the arrow's own run and a method beside it can leave one each. Nothing begins while any of them lives, and the start of a run takes none off, because one can be noted between the check and the start. A row that still holds a single process is read as a list of one. |
| `NeedsLeft`      | `bool`          | The arrow was uninstalled, and what only it needed is still to be taken away. |
| `LastSideReturn` | `*Return`       | How the last run beside the arrow ended.                        |
| `Process`        | `*Process`      | The arrow's own process, kept until it has ended.               |
| `PendingDepSync` | `*DepSyncInfo`  | The dependencies an update touches, until it is settled.        |

`DepSyncInfo` carries three lists of namespaces: `AddedDeps`, still to be
installed; `RemovedDeps`, which an update touches and which are looked at again when
the arrow is updated or uninstalled; and `KeptDeps`, which the
files on disk may need although no release was committed for them. What may be
taken away is marked on the row of the dependency itself (`Dropped`). See
[commands.md](commands.md#carrying-pendingdepsync).

`Process` is a `Family` and `HasInterface`, and a `Family` is a `ProcessID` with the program it belongs to. A number alone
doesn't name a process, because the system uses numbers again, so a `ProcessID`
is a number and a birth, a text only the process list can make and that is only
ever compared ([runtime.md](runtime.md#who-a-process-is)). `HasInterface` says whether the
process serves an interface through Core, which is what a restart has to know.

`Family` says who belongs to the program, so that a stop and a restarted Core
find all of it from the row:

| Field       | Type        | Notes                                                              |
|-------------|-------------|--------------------------------------------------------------------|
| `ProcessID` | `ProcessID` | The process that stands for the program now.                       |
| `Group`     | `int`       | The process group it runs in, 0 when that isn't known.             |
| `First`     | `ProcessID` | The first process, set as soon as another one carries the program on. Windows names the job after it. |
| `Own`       | `[]string`  | The arrow's folder and the app it placed elsewhere. What runs from there always counts. |
| `IsBrowser` | `bool`      | The arrow is the person's default browser itself, so none of it is left out. |
| `Spared`    | `[]ProcessID` | The person's browser and what it started, as far as it still runs. Never signalled for the rest of this run, whatever the default browser is by then. |

`Known()` lists the first process, the current one and the spared ones, each once.
`Execution` embeds the same `Family`, so a process moves between the two with one
assignment, and the saved shape is the one older versions wrote.

### `Execution`

| Field       | Type                 | Notes                                                           |
|-------------|----------------------|-----------------------------------------------------------------|
| `Method`    | `string`             | Method name (`_install`, `_execute`, `backup`, …).              |
| `ID`        | `string`             | Names this run. Its output and its return carry the same one.   |
| `Steps`     | `[]StepProgress`     | One entry per step in the resolved list.                        |
| `StepsSkipped` | `bool`            | A stop whose steps couldn't be run ([vault.md §7](vault.md)).   |
| `Variables` | `map[string]string`  | Values resolved at execution start.                             |
| `Family` | as in `Process` | The process of the step that runs now, and nothing between two steps. Without a birth in rows saved before it was recorded. |
| `Stops`     | `*Execution`         | On a `_stop`: the run it ends. It comes back when the stop fails. |
| `IsOver`    | `bool`               | The run has ended while a stop held the row.                    |
| `WorkDir`   | `string`             | Working directory of the child.                                 |
| `Ports`     | `[]string`           | Names of the ports this run opens to the internet. A stop keeps those of the run it stops. |
| `Service`   | `bool`               | Quiver started this run because another arrow needs it. One that a person started is never stopped by Quiver. |
| `Surface`   | `*Surface`           | The interface opened by the `ui` node of the `run` step currently running; nil until that run opens it, cleared when the run exits, dropped with the execution. |

`Surface` is `{Mode, Path, Dir, Ready}`: `Mode` is `listen` or `static`, `Path` the initial path, `Dir` the absolute directory served in static mode (never exposed over the API), `Ready` whether it answers requests. See [surface.md](surface.md).

### `Return`

| Field       | Type                | Notes                                                  |
|-------------|---------------------|--------------------------------------------------------|
| `ExecutionID` | `string`          | The `ID` of the run it ended; empty for one recorded before returns had it. |
| `Method`    | `string`            | Same as `Execution.Method` of the finished run.        |
| `ExecutionID` | `string`          | The run this return ended.                             |
| `Outcome`   | `ExecutionOutcome`  | `success` / `failed` / `cancelled` / `unknown`.        |
| `Steps`     | `[]StepProgress`    | Final per-step status.                                 |
| `StepsSkipped` | `bool`           | As in the run it ended.                                |
| `Variables` | `map[string]string` | Snapshot of resolved variables.                        |

### `StepProgress` & `StepStatus`

`StepProgress` carries `Index int`, `Status StepStatus`, `Error *string`, an
optional `Note *string` (an explanation on a step that completed without doing
its work, such as an `auto` expose entry that found nothing; omitted from the
JSON when unset), an optional `Output` (the last lines a failed `run` step
printed, 20 lines or 4 KB at most), and a `Step` field whose value is the executed step (overrideable fields collapsed).
The struct has explicit JSON marshaling so the polymorphic `Step` round-trips
through `step.StepList`.

| `StepStatus`           | Value         |
|------------------------|---------------|
| `StepStatusPending`    | `pending`     |
| `StepStatusRunning`    | `running`     |
| `StepStatusCompleted`  | `completed`   |
| `StepStatusFailed`     | `failed`      |

| `ExecutionOutcome`            | Value         |
|-------------------------------|---------------|
| `ExecutionOutcomeSuccess`     | `success`     |
| `ExecutionOutcomeFailed`      | `failed`      |
| `ExecutionOutcomeCancelled`   | `cancelled`   |
| `ExecutionOutcomeUnknown`     | `unknown`     |

`unknown` is the end of a process Core didn't start itself: only the program that
started it can read how it ended.

---

## 12. `runtime/step` subpackage — the step model

`Step` is the polymorphic execution unit shared by `TargetLifecycle` and
`Method.Steps`.

The `Step` interface exposes:

| Method          | Returns       | Purpose                                                             |
|-----------------|---------------|---------------------------------------------------------------------|
| `Type()`        | `StepType`    | Discriminator for serialisation and dispatch.                       |
| `Title()`       | `string`      | Human-readable label for UI/logs.                                   |
| `ExitOnFailure()` | `bool`      | Whether step failure aborts the rest of the list (default `true`). |
| `Resolve(os)`   | `Step`        | Returns a copy with overrideable fields collapsed for `os`.         |

All concrete steps embed `BasicStep` (private fields written by
`newBasicStep`).

### Step types

| `StepType` constant     | Value           | Authored | Notes                                                                |
|-------------------------|-----------------|----------|----------------------------------------------------------------------|
| `StepTypeRun`           | `run`           | yes      | Executes a shell command.                                            |
| `StepTypeFetch`         | `fetch`         | yes      | Downloads a URL to a path with optional checksum.                    |
| `StepTypeExtract`       | `extract`       | yes      | Unpacks an archive into a directory.                                 |
| `StepTypePortable`      | `portable`      | yes      | Materializes an app package (AppImage, dmg, archive, binary).        |
| `StepTypeSignal`        | `signal`        | yes      | Sends a cross-platform process signal.                               |
| `StepTypeDependencies`  | `dependencies`  | no       | Synthetic step injected by the app layer at index 0 of `_install`.   |
| `StepTypeExpose`        | `expose`        | no       | Synthetic step appended to `_install`/`_update`, one per `expose` entry. |
| `StepTypeUnexpose`      | `unexpose`      | no       | Synthetic step prepended to `_uninstall` of a target with `expose` entries. |

### `RunStep`

| Field      | Type                    | Notes                          |
|------------|-------------------------|--------------------------------|
| `Command`  | `Overrideable[string]`  | Shell command line.            |
| `Elevated` | `Overrideable[bool]`    | True invokes sudo / runas UAC. |
| `Timeout`  | `Overrideable[string]`  | Duration string (e.g. `30s`).  |

### `FetchStep`

| Field      | Type                   | Notes                                                  |
|------------|------------------------|--------------------------------------------------------|
| `URL`      | `Overrideable[string]` | Source URL.                                            |
| `To`       | `Overrideable[string]` | Destination path.                                      |
| `Checksum` | `Overrideable[string]` | Bare SHA-256 hex digest, no algorithm prefix.          |
| `Timeout`  | `Overrideable[string]` | Duration string.                                       |

### `ExtractStep`

| Field     | Type                   | Notes                                                  |
|-----------|------------------------|--------------------------------------------------------|
| `From`    | `Overrideable[string]` | Archive path.                                          |
| `To`      | `Overrideable[string]` | Destination directory.                                 |
| `Timeout` | `Overrideable[string]` | Duration string.                                       |

### `PortableStep`

| Field     | Type                   | Notes                                                                          |
|-----------|------------------------|--------------------------------------------------------------------------------|
| `From`    | `Overrideable[string]` | Package path (AppImage, dmg, archive or bare executable).                      |
| `To`      | `Overrideable[string]` | Destination directory.                                                         |
| `Timeout` | `Overrideable[string]` | Duration string.                                                               |
| `Name`    | `string`               | Optional file name for a bare executable or single-file archive payload. Not overrideable; omitted from JSON when empty. |

### `SignalStep`

| Field     | Type                          | Notes                                                  |
|-----------|-------------------------------|--------------------------------------------------------|
| `Signal`  | `Overrideable[SignalKind]`    | One of `graceful`, `kill`, `interrupt`.                |
| `Timeout` | `Overrideable[string]`        | Duration string.                                       |

`SignalKind` constants: `SignalKindGraceful` (SIGTERM), `SignalKindKill`
(SIGKILL) and `SignalKindInterrupt` (SIGINT). On Windows all three end the
program ([runtime.md](runtime.md#signals)). Never raw POSIX names.

### `DependenciesStep`

A marker step. Its constructor pins `exitOnFailure = true`. The app layer
injects it as Step 0 of every `_install` execution; manifests must not author
it. The wizard never receives it directly — Step 0 progress is reported by the
app layer.

### `ExposeStep` / `UnexposeStep`

Synthetic, never authored, never fatal (`exitOnFailure = false`). `wizard.Plan`
builds one `ExposeStep` per entry of the target's `expose` block — `Kind`
(`cli` \| `desktop`), `Name`, `Path`, `Icon`, `Categories` copied from the entry,
plus `MediaIcon` (the arrow's `media.icon`, the desktop icon fallback) — and
appends them to `_install` and `_update`; it prepends one `UnexposeStep` (no
fields) to `_uninstall`. The wizard runs them; see
[wizard.md § Exposure](wizard.md#exposure).

### `Overrideable[T]`

A generic value type that can vary by `goos/goarch`.

| Field     | Type             | Notes                                                |
|-----------|------------------|------------------------------------------------------|
| `Default` | `T`              | Value used when no OS-specific override matches.     |
| `OSArch`  | `map[string]T`   | Keys: exact `goos/goarch` strings or glob patterns.  |

`Resolve(osArch)` returns the override for `osArch` if present, else `Default`.
After `Step.Resolve(os)` runs on a concrete step, every `Overrideable` field is
collapsed so `OSArch` is empty and `Default` holds the resolved value.

JSON form is forgiving: a scalar JSON value becomes `Default`; an object is
read as a map whose `default` key (if present) becomes `Default` and whose
remaining keys populate `OSArch`. Marshalling is symmetric — empty `OSArch`
emits the bare scalar, otherwise an object including the `default` key.

### `StepList`

`StepList` is `[]Step` with a custom JSON codec. On unmarshal it reads the
`type` discriminator and dispatches to the right concrete step factory; on
marshal each step writes its own `type` field. This is the wire format Asynx
events use to record step progress.

---

## 13. `Collection` aggregate

A `Collection` is a followed catalog of arrows (formerly known as a "Quiver" at
the entity level — the type was renamed to avoid confusion with the product).
The aggregate captures both the manifest content and the user-local follow
state.

| Field          | Type                  | Notes                                                          |
|----------------|-----------------------|----------------------------------------------------------------|
| `Namespace`    | `Namespace`           | 3-segment namespace, no `@ref`. Aggregate key.                 |
| `FollowedAt`   | `time.Time`           | Set when the collection is first followed.                     |
| `FailedArrows` | `[]Namespace`         | Arrows the collection declares but that failed to translate.   |
| `Meta`         | `CollectionMeta`      | Display metadata.                                              |
| `Arrows`       | `[]CollectionArrow`   | Resolved member arrows.                                        |

`CollectionMeta` fields: `Name`, `Description`, `URL`,
`Maintainers []string`, `Tags []string`, `Media CollectionMedia`. The
`CollectionMedia` value carries `Icon` and `Banner` URLs. There is no version
field — a curated list names no artifact of its own, and each member carries the
ref it is pinned at on its own namespace.

`CollectionArrowEntry` is the raw translator output before namespace derivation
— exactly one of `Path` or `Namespace` is set. After translation each entry
becomes a `CollectionArrow{Namespace, IsLocal}` where `IsLocal` is true for
arrows hosted inside the collection repo (Quiver-hosted) and false for
externally-referenced arrows.

---

## 14. Aggregate relationships

```mermaid
classDiagram
    class Arrow {
      Namespace namespace
      ArrowMeta meta
      Variable[] variables
      PortDef[] netbridge
      map~OS,Target~ targets
      time installedAt
      bool userInstalled
      SelectorKind selectorKind
      Resolved resolved
      Available available
    }
    class ArrowRuntime {
      Namespace ref
      ArrowState state
      Execution execution
      Return lastReturn
      Execution sideRun
      Return lastSideReturn
      Process process
      DepSyncInfo pendingDepSync
    }
    class Collection {
      Namespace namespace
      time followedAt
      Namespace[] failedArrows
      CollectionMeta meta
      CollectionArrow[] arrows
    }
    class Target {
      Requirement requirements
      DependencyEdge[] tools
      DependencyEdge[] services
      map~string,string~ exports
      TargetLifecycle lifecycle
      map~string,Method~ methods
    }
    class TargetLifecycle {
      StepList install
      StepList update
      StepList execute
      StepList stop
      StepList uninstall
    }
    class Method {
      ArrowState[] availableIn
      StepList steps
    }
    class DependencyEdge {
      Namespace namespace
      string constraint
      DepType type
    }
    class CollectionArrow {
      Namespace namespace
      bool isLocal
    }
    Arrow "1" --> "*" Target : per-OS
    Target "1" --> "1" TargetLifecycle
    Target "1" --> "*" Method
    Target "1" --> "*" DependencyEdge : tools / services
    Arrow ..> ArrowRuntime : same Namespace key
    Collection "1" --> "*" CollectionArrow
    CollectionArrow ..> Arrow : may install
```

`Arrow` and `ArrowRuntime` share the same `Namespace` (with selector) but live in
distinct event streams. Neither type imports the other; the app layer
coordinates them. `Collection` is independent — following a collection never
implicitly creates an Arrow; users still install arrows by namespace.

---

## 15. Asynx events and aggregate state

Each command targets exactly one aggregate. The Asynx event payload is an
RFC 6902 JSON Patch describing the diff between the aggregate before the
command applied and the aggregate after. Replay reconstructs current state by
folding the patches in order; periodic snapshots truncate the replay window.

Implications for the domain:

- Aggregates are JSON-serialisable. Polymorphic step types use the
  discriminator-based codec on `StepList` so diffs round-trip correctly.
- `StepProgress` has explicit `MarshalJSON` / `UnmarshalJSON` for the same
  reason — the inner `Step` is interface-typed.
- Display metadata on `Arrow` is updated by emitting an event whose patch
  rewrites the relevant fields; older events stay valid.
- An update is one `arrow.advanced.*` event on the existing aggregate: its
  patch rewrites the manifest fields and `Resolved` and clears `Available`.
- `ArrowRuntime` events flow through one stream per `Namespace` with selector —
  installing two selectors of the same software produces two independent event
  histories.

For the full event catalogue, see [commands.md](commands.md) and
[subscriptions.md](subscriptions.md). For Arrow-manifest semantics that feed
into the `Targets` field, see [manifests/v0/arrow.md](manifests/v0/arrow.md) and
[manifests/v0/versioning.md](manifests/v0/versioning.md).
