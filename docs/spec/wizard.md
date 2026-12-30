# Quiver — Wizard Engine

## Purpose

The Wizard is a step-execution coordinator. Given an arrow namespace, a method (`_install`, `_execute`, `_stop`, `_uninstall`, `_update`), a list of fully resolved steps, and a resolved variables map, the Wizard runs the steps sequentially in a background goroutine and reports progress to the caller through an event channel.

The Wizard is pure infrastructure: it has no knowledge of arrow lifecycle state, asynx aggregates, vault, or any application concept. It receives a `RunRequest`, returns an `Execution` handle, and emits events. The use case / app layer owns variable resolution, manifest interpretation, working-directory allocation, and translating Wizard events into asynx commands.

The package layout under `internal/engine/wizard/`:

| Path | Role |
|------|------|
| `wizard.go` | Public `Wizard` interface, `New` + `WithSandboxHome`, `Start`, `Resume`, `Probe`, `Shutdown`, `ReadOutput`, `MoveOutput`, `DropOutput`, `PlaceEntries`, `MovedApps`, `PathStatus`, `SetupPath`, and the `Plan` function |
| `internal/models/` | `RunRequest`, `Event`, `EventKind`, `Execution`, `ExecutionImpl` |
| `internal/probe/` | A probe: refuses one that could only say yes, and runs its steps as a question |
| `internal/supervision/` | What the wizard does about a program that was started earlier: `Resume`, and for a `_stop` taking its program, waiting for it and reporting when it goes on |
| `internal/output/` | The file each method prints into: begins it with a run, keeps it in its limit, reads it, removes it ([runtime.md](runtime.md#what-a-program-prints)). `internal/trim` cuts it, `internal/part` reads a part, `internal/redact` takes the secrets out, `internal/note` keeps what is known of the newest run |
| `internal/step/` | `Handler[S]` generic interface, `Request` carrier |
| `internal/step/sequence/` | Runs the steps of a run one after the other: hands each to the handler of its type, applies the `expose` steps in one pass and gives a `run` step that names `${ARROW_APP}` the exposed app |
| `internal/step/run/` | `RunStep` handler — spawns OS processes |
| `internal/step/download/` | `FetchStep` handler — HTTP download via `internal/core/fns` |
| `internal/step/signal/` | `SignalStep` handler — signals the program a stop is for |
| `internal/step/dependencies/` | `DependenciesStep` handler — calls an injected `Executor` |
| `internal/step/extract/` | `ExtractStep` handler — unpacks an archive into a directory |
| `internal/step/portable/` | `PortableStep` handler — materializes an AppImage, `.dmg`, archive or bare executable as a Quiver-owned app; its `internal/install` places the files, writes `${WORKDIR}/.quiver-apps.json` and anchors paths to the workdir |
| `internal/step/expose/` | `Plan` (the synthetic `expose`/`unexpose` steps of a run), `Place` (the entries again, for a folder that was renamed) and the `ExposeStep`/`UnexposeStep` bridge to `internal/shelf`: applies a run's expose steps in one shelf pass and reports each entry's outcome; removes the entries owned by the run's workdir |
| `internal/shelf/` | Places and removes an arrow's `expose` entries on the host (CLI commands, desktop entries) and reports/sets up `PATH`. `shelf.go` only orchestrates; `internal/platform.ForOS` composes, once, the OS's strategies from `internal/{cli,desktop/bundle,desktop/xdg,desktop/lnk,pathenv}` over `internal/{host,discover,ownership,fsguard,userpath,models}` (host layout, `auto` resolution, entry ownership, path guards, the Windows user `Path`, shared types); `mocks/` holds the test doubles |
| `internal/unpack/` | Archive, AppImage and DMG extraction behind a safety `Guard` (path-escape, symlink, size and entry-count limits); shared by `extract` and `portable`. Its `internal/{archive,appimage,dmg,guard,models}` hold the formats and the guard, `mocks/` the fixture builders |
| `internal/workfs/` | Path containment (`Inside`), relocation, the rename-aside `Swap`, and putting a file in use aside (`Vacate`, `SweepAsides`), shared by `fetch`, `portable`, `unpack` and the shelf |
| `internal/runtime/` | Process spawn/signal sub-engine (see `runtime.md`) |
| `internal/mocks/` | Test doubles |

The `runtime/` subdirectory has its own spec at `runtime.md`; this document describes only the wizard engine itself.

---

## Stateless Architecture

The Wizard holds no per-namespace state. Concretely, the `wizard` struct contains only:

| Field | Purpose |
|-------|---------|
| `sequence` | Runs the steps. Its table from a step type to its handler is filled in `sequence.New` and only read after that |
| `runtime` | The shared process sub-engine |
| `shutdownCtx` / `cancel` | A single root context cancelled by `Shutdown` to abort every active run |
| `wg` | Tracks active `Start` goroutines so `Shutdown` can wait for them |
| `done` | Closed once `wg` drains, signaling `Shutdown` completion |
| `mu` / `shutting` / `shutdownOnce` | Guards re-entrant or post-shutdown `Start` calls |

There is no map of `namespace → cancel`, no map of `namespace → process`, and no `Cancel(namespace)` method. Every `Start` call is independent — the wizard does not even check for duplicate namespaces.

### Why this matters

Crash recovery and concurrency become trivial. The wizard never has to reconcile in-memory state with persisted state, because there is no in-memory state to reconcile. After a crash and restart, the wizard begins life empty; the app layer is responsible for re-driving any executions that were transient at the time of the crash, and for handing a program that survived the crash back through `Resume`.

### Cancel semantics under the stateless model

The wizard exposes no cancel verb. Cancellation is delivered through one of two contexts wired into every running step:

| Source | Effect |
|--------|--------|
| `ctx` passed to `Start(ctx, req)` | When the caller cancels its context, `Start` derives a `runCtx` from it; cancellation propagates through every step handler (timeouts, `proc.Wait`, HTTP download, signal dispatch) |
| `Shutdown(ctx)` | Cancels the wizard-level `shutdownCtx`; via `context.AfterFunc` this also cancels every active `runCtx`, abandoning all in-flight executions |

To stop a running `_execute`, the app layer cancels the per-execution context (or invokes `Shutdown` for a wholesale teardown). The actual graceful-stop semantics — sending `SIGTERM`/`SIGKILL` in a sequence — live in the arrow's `_stop` lifecycle steps, which the app layer dispatches as a separate `Start` call with its own `RunRequest`, whose `SignalStep`s signal the program of the run it stops.

---

## Public Interface

### Wizard

| Method | Behavior |
|--------|----------|
| `Start(ctx, req) Execution` | Launches a goroutine to execute `req.Steps` sequentially; returns the `Execution` handle immediately |
| `Probe(ctx, req) error` | Runs `req.Steps` on the calling goroutine and answers nil only when every one succeeded: no events, no program is followed. A request waits for it, so it ends after 30 seconds whatever its steps say. Without a workdir it runs in a scratch directory of its own, never in the one of the daemon. `Shutdown` cancels it and waits for it, and refuses a later one with `ErrShuttingDown`. What the answer means is in [arrow.md §8.6](manifests/v0/arrow.md) |
| `Shutdown(ctx) error` | Cancels every active execution's root context, waits (bounded by `ctx`) for goroutines to drain, returns `nil` on success or `ctx.Err()` on timeout |
| `Resume(ctx, req) Execution` | Takes back the program saved in `req.PID` and `req.StartedAt` and follows it; the `Execution` ends with `unknown` when the program ends, and at once when it is gone. A program saved without a start time, or whose steps open an interface, is reported as `detached` and not followed. Works also during `Shutdown`, which neither cancels nor waits for it |
| `EndProgram(ctx, ns, pid, startedAt) error` | Ends a program without the steps of a stop, for a row whose run nobody follows any more (recovery). The program is killed with what it started ([runtime.md](runtime.md)) and waited for, 30 seconds in all. One that is gone is no error. One without a start time isn't signalled, and the error says so |
| `WatchApps(ctx, library)` | Looks for open apps at once and then every five seconds until `Shutdown` ([below](#an-app-opened-without-quiver)) |
| `LookForApps(ctx)` | Looks once, and returns when everything found is recorded |
| `PathStatus(ctx) (PathStatus, error)` | Reports whether `~/.quiver/bin` is on `PATH` and which shell files configure it; backs `GET /v0/system/path` |
| `PlaceEntries(ctx, arrow, workDir)` | Places the arrow's `expose` entries again, the way the end of an install does, for a folder that was renamed: a switch calls it through `Runtime.TakeOver`. An app that was moved to Applications before is found there and kept as it is: nothing is written into it, since macOS forbids changing another maker's app once it was opened, so its tag names the old folder until the next update puts a new bundle there. An entry that can't be placed is logged |
| `MovedApps(ctx, workDir) ([]string, error)` | The app bundles in the Applications folders that an uninstall of this workdir would remove, found by the tag they carry. A link there is none, and neither is one that another arrow or another live version took over. None on Linux and Windows, where no app is moved. The engine container gives it to the vault, which counts them with the workdir |
| `SetupPath(ctx) (PathStatus, error)` | Appends `~/.quiver/bin` to the user's `PATH` (shell rc files, or the user `Path` on Windows, then broadcasts `WM_SETTINGCHANGE` so Explorer and new terminals see it); runs only on explicit user action (`POST /v0/system/path`), never on its own |

`Shutdown` is idempotent (`sync.Once`). After `Shutdown` is invoked, any further `Start` call returns an `Execution` that is immediately finished with `ExecutionOutcomeCancelled`.

### Constructor

`New(depExec stepdeps.Executor, extractMaxBytes int64, opts ...Option) (Wizard, error)`

The first argument is the dependency-step executor function. Passing `nil` makes every `DependenciesStep` a no-op (used in tests and in lifecycles where dependency resolution is delegated outside the wizard). The second is the uncompressed-size cap the `extract` and `portable` handlers enforce (the engine container passes `arrows.extract_max_bytes`). `WithSandboxHome(home)` keeps every exposed entry and the `PATH` the wizard reports inside `home` instead of the user's real home; the engine container passes it whenever it runs under `WithHomeDir`, so tests never touch the real `~/.quiver/bin`, desktop entries or `/Applications`. The constructor builds the runtime sub-engine via `runtime.New()` (which fails with `ErrUnsupportedOS` outside `darwin`/`linux`/`windows`) and the shelf, then registers the built-in handlers in the dispatch table.

### RunRequest

| Field | Meaning |
|-------|---------|
| `ID` | The id of the execution, under which a `_stop` finds it while it runs |
| `Stops` | For a `_stop`: the id of the execution it stops |
| `Beside` | For a method beside a running arrow: the id of the arrow's own execution. `PID` and `StartedAt` are its program, for signal steps |
| `Namespace` | Arrow namespace (used as the `NSKey` in step requests) |
| `Method` | Lifecycle method name (carried through but not interpreted) |
| `Variables` | Fully resolved environment variables; passed verbatim to handlers |
| `Steps` | Resolved domain steps (see `manifests/v0/arrow.md`) |
| `WorkDir` | Absolute working directory for processes and relative `FetchStep` destinations; allocated by `vault` |
| `PID`, `StartedAt` | The program a `_stop` is for, or `Resume` takes back, as the `pid` event reported it |

The wizard does not look up `WorkDir` or resolve variables — both arrive ready to use. Variable resolution layering happens in the app layer (`internal/app/repositories/runtime/internal/assembler`), not here.

### Execution

The handle returned from `Start` exposes three accessors.

| Accessor | Description |
|----------|-------------|
| `Events() <-chan Event` | Buffered channel (capacity 16); all step events arrive here, terminated by an `EventKindEnded` event followed by channel close. `Emit` is non-blocking — events dropped on a full buffer are silently lost |
| `Done() <-chan struct{}` | Closed when the execution finishes. `Outcome()` is valid after this fires |
| `Outcome() ExecutionOutcome` | Final outcome (`success`, `failed`, `cancelled`, `unknown`); set under a mutex before the channels close |

Because `Emit` is non-blocking, `EventKindEnded` may be dropped if the consumer falls behind. `Outcome()` is the authoritative completion signal.

---

## Events

Nine event kinds, all carried in a single `Event` struct.

| Kind | Fields populated | When emitted |
|------|------------------|--------------|
| `step.started` | `StepIndex` | Before each step's handler runs |
| `step.completed` | `StepIndex` | After a step's handler returns `nil` |
| `step.failed` | `StepIndex`, `Err` | After a step's handler returns a non-nil error and the context is not yet cancelled |
| `pid` | `PID`, `StartedAt`, `OfStopped` | Emitted by the run handler immediately after `runtime.Start` returns a process. With `OfStopped` it comes from a `_stop`, is never dropped, and names the program of the run it stops, when the request had another one or none |
| `still_running` | `Outcome` | Never dropped, unlike the other events. A `_stop` ended with `Outcome` and its program goes on. The execution doesn't end here: it follows the program and ends with it |
| `detached` | none | `Resume` found a living program that it can't follow |
| `surface` | `Surface` | Emitted by the `run` handler before it starts a process whose step has a `ui` node, with the interface it opens (`title`, `mode`, `path`, and `dir` for static) |
| `surface.closed` | none | Emitted by the same `run` handler when that process ends, whatever the outcome (exit code, signal, failure to start, timeout, cancel). Best-effort like every event: a full channel drops it, and the end of the execution then releases the socket |
| `ended` | `Outcome` | Best-effort terminal event emitted by `Finish` before channels close |

The app layer subscribes to these via `drainExecution` in `internal/app/repositories/runtime/internal/hooks.go`, translating each into an asynx command:

| Wizard event | Asynx command |
|--------------|---------------|
| `step.started` | `AdvanceStep{ToStatus: running}` |
| `step.completed` | `AdvanceStep{ToStatus: completed}` |
| `step.failed` | `AdvanceStep{ToStatus: failed, Error: …}` |
| `pid` | `RecordPID{PID: …, StartedAt: …, OfStopped: …}` |
| `still_running` | `EndExecution{Outcome: …, StillRuns: true}`: the stop is the last return, the run it was stopping goes on |
| `detached` | `RecordDetached` |
| `surface` | `SetSurface{Namespace, ExecutionID, Surface}`, then a readiness probe records `ready` (see [surface.md](surface.md)) |
| `surface.closed` | `ClearSurface{Namespace, ExecutionID}`, then `CloseSurface` releases the socket. Dropped, with nothing released, when the execution has been superseded; sent through the same version-conflict retry as the other commands |
| `ended` | (loop exits; `EndExecution{Outcome: exec.Outcome()}` follows) |

The Wizard does not call asynx, never knows about step indexing offsets, and never edits aggregate state — the hook layer owns that translation.

A `fetch` step whose download does not match its declared `sha256` fails with `download.ErrChecksumMismatch`, re-exported as `wizard.ErrChecksumMismatch`; the `step.failed` event's `Err` keeps that chain, so the runtime repository detects it with `errors.Is` and retries the run once against a refreshed manifest (see [usecases.md](./usecases.md#drain-goroutine--wizard--asynx-bridge)). The wizard itself neither retries nor refreshes anything.

---

## Step Types

The dispatch table is fixed at construction time. Eight step types map to eight handlers, and `expose` steps are run by the loop in `internal/step/sequence` itself (see [Exposure](#exposure)); an unknown step type returns `ErrUnknownStepType` and is reported as `step.failed` (treated as a normal step failure, honoring the step's `ExitOnFailure`).

| Step type | Handler | Description |
|-----------|---------|-------------|
| `run` | `internal/step/run` | Spawns a shell-wrapped command; emits `EventKindPID` after start; blocks on `Wait`; non-zero exit returns `ErrNonZeroExit`. When the step has a `ui` node, the handler validates it and emits `EventKindSurface` before starting the process, and defers `EventKindSurfaceClosed` so every way out closes it; it serves nothing. A listening ui requires `ARROW_UI_LISTEN` in `req.Vars` (else `run.ErrNoSocket`, and nothing starts); a `static` ui resolves its directory inside the workdir with symlinks followed, refusing an escape or a non-directory (`run.ErrBadStaticDir`), and is reported ready |
| `fetch` | `internal/step/download` | Downloads URL → `WorkDir`-relative or absolute destination via `internal/core/fns`; expands `${VAR}` references using `req.Vars`; a half download stays beside the destination for the next try, and `Sweep` removes what is left once a run succeeded ([arrow.md](manifests/v0/arrow.md)). Every `fetch` of the wizard stands in one line (`fns.Line`), with its namespace as the owner: one downloads, the others wait. `Wizard.Downloads()` hands out its control: `TurnOf`, `Change` and `Cancel`. A cancelled download ends the run as `cancelled`, whatever the step's `exit_on_failure` says |
| `signal` | `internal/step/signal` | Sends a `SignalKind` (graceful/kill/interrupt) directly to `req.PID`; returns `ErrNoProcess` if `PID <= 0` |
| `dependencies` | `internal/step/dependencies` | Calls the `Executor` injected at `New`; if `nil`, a no-op |
| `extract` | `internal/step/extract` | Unpacks a tar (plain or `.gz`/`.xz`/`.bz2`/`.zst`), zip or single compressed file into a `WorkDir`-anchored directory through `internal/unpack`; refuses an AppImage or `.dmg` with `ErrPortableFormat`, pointing at `portable` |
| `portable` | `internal/step/portable` | Installs an AppImage, `.dmg`, archive or bare executable as a Quiver-owned app (staging directory, ownership marker, swap with rollback), records the apps it produced in `${WORKDIR}/.quiver-apps.json`, then removes the source when it lies inside the workdir |
| `expose` | `internal/step/expose` (batch) | One step per `expose` entry of the target; see [Exposure](#exposure) |
| `unexpose` | `internal/step/expose` | Removes the entries owned by `req.WorkDir`; see [Exposure](#exposure) |

### Exposure

Placing an arrow's `expose` entries on the host is a side effect of running its lifecycle, so it happens inside the wizard run. The wizard plans the steps itself: `wizard.Plan(method, arrow, os, steps)`, which the runtime repository's `plannedAssembler` applies to every assembled run before the run is recorded, so the added steps are recorded like any other. For a target that declares `expose` entries, `_install` and `_update` end with one `expose` step per entry (desktop entries first, then CLI, in declaration order; title `Expose <kind> <name>`), and `_uninstall` starts with one `unexpose` step (`Remove exposed entries`). Neither is ever fatal (`ExitOnFailure` is false).

- **Expose.** When the loop reaches the run's contiguous `expose` steps it applies them in one shelf pass — a macOS `.app` bundle moved out of the workdir relocates CLI entries pointing into it, and the pass prunes the entries of the same bare namespace it did not place — then reports every step on its own: `step.completed` when the entry was placed, or when an `auto` entry resolved to nothing (the event then carries a `Note` such as `nothing exposed: no executable found`, and the skip is logged at info), `step.failed` with an error wrapping `ErrRefused` when the shelf declined it (a name owned by another namespace or by the user, a target outside the workdir, …). A refusal fails its step, never the run. Every non-fatal step failure, an `expose` refusal included, is also logged as a warning (`slog`) with the namespace and step index, so it is visible outside the step progress. Because the steps come last, a fatal failure earlier in the run leaves nothing exposed.
- **Unexpose.** Removes only the entries that point into this run's workdir, plus entries of the same bare namespace whose workdir no longer exists. A bundle whose tag names an empty workdir counts as one of those: that folder was renamed, and its old name was added again. Ownership lives on each entry — the symlink target, the `X-Quiver-Namespace`/`X-Quiver-Workdir` lines of a `.desktop` file, a Windows user `Path` entry lying inside the namespaces dir, the `quiver:<bare>|<workdir>` description of a Start Menu shortcut, the `net.quiver.namespace` xattr on a macOS bundle — so uninstalling `bat@v1` never removes an entry that `bat@v2` took over. Taking over is by bare namespace: applying `bat@v2` replaces `bat@v1`'s entry of the same name.

`unexpose` is non-fatal like `expose`: a failure in it is logged and the uninstall carries on.

**Auto-discovery (`path: auto`).** The shelf finds the entry's target in the workdir by scanning it (at most four levels deep) and matching executables against the repo name and the entry name.

- *Single-executable fallback.* For a desktop `auto` entry on Windows and Linux, when nothing matches by name but the scan found exactly one executable, that executable is the target, and the entry is named from the manifest entry's `name`. With several unmatched executables the entry is still skipped (it resolves to nothing, which is a completed step carrying a note).
- *Nested bundles (macOS).* A `.app` sitting directly at the workdir root is found as before; when none is, `auto` looks one wrapper directory deep (`<workdir>/<wrapper>/Foo.app`, as many archives unpack) and records and finds the bundle there. Bundles stay opaque: the scan never looks inside a `.app`. A `__MACOSX` directory (what macOS archivers add to a zip, mirroring the real tree with AppleDouble stubs) is never a wrapper: a bundle name inside it is not an app, so the unpacker does not record it and discovery ignores it in records written before that. When several apps remain, the one named like the repository or the entry wins, and names are compared ignoring case, spaces, `-`, `_` and `.` (the repository `PrismLauncher` ships `Prism Launcher.app`); several apps and none matching is still ambiguous and exposes nothing.
- *Helper skip list.* The scan ignores files that are never the app's launcher: `chrome-sandbox`, `chrome_crashpad_handler`, `crashpad_handler`, and shared libraries (`*.dylib`, `*.so`, `*.so.<n>`); and it does not descend into `node_modules`, `resources`, `lib`, `lib64` or `locales` directories (case-insensitive), nor into hidden directories.

Per OS, an entry is placed as follows. **macOS:** a CLI entry is a symlink in `~/.quiver/bin` (an unsigned Mach-O outside a bundle is ad-hoc signed on Apple silicon); a desktop entry moves the `.app` bundle into `/Applications`, else `~/Applications`, and tags it. **Linux:** a CLI entry is a symlink in `~/.quiver/bin`; a desktop entry is a `.desktop` file in `~/.local/share/applications`. **Windows:** a CLI entry appends the folder holding its `.exe` to the user `Path` (`HKCU\Environment\Path`, keeping its `REG_EXPAND_SZ` type and every existing entry, never prepending) and broadcasts `WM_SETTINGCHANGE`, the way winget does — the command is the executable's own name, whatever the entry's `name`, and two entries in one folder share one `Path` entry; `unexpose` drops only the claimed `Path` entries inside the namespaces dir. A desktop entry is a `.lnk` in the `Quiver` Start Menu folder, written and read in pure Go ([MS-SHLLINK]); an entry name Windows cannot hold (a reserved device name such as `CON`, or a trailing dot or space) is refused.

The results travel only as the run's step progress; nothing outside the wizard knows the shelf exists. `PathStatus`/`SetupPath`, `PlaceEntries` for a switch and `MovedApps` for the disk usage are the other doors into it.

### Step Request

Every handler receives a `step.Request` derived from the `RunRequest` plus per-execution context.

| Field | Source |
|-------|--------|
| `NSKey` | `req.Namespace.String()` |
| `WorkDir` | `req.WorkDir` |
| `Vars` | `req.Variables` |
| `OSArch` | `runtime.GOOS + "/" + runtime.GOARCH`, computed per call; used to resolve `Overrideable[T]` step fields to their platform-specific value |
| `PID` | `req.PID` (pre-existing PID for recovery) |
| `Emit` | The `Execution.Emit` function — handlers use it to push events mid-step (currently only the run handler emits `pid`) |

### Per-step timeouts

`RunStep`, `FetchStep`, `SignalStep`, `ExtractStep`, and `PortableStep` each carry an `Overrideable[string]` `Timeout` field. When non-empty, the handler resolves it for the current OS, parses it as a Go `time.Duration`, and derives a `context.WithTimeout` from the parent context. The fetch handler additionally disables the underlying HTTP client's default timeout (`config.WithTimeout(0)`) so the wrapping context deadline becomes the sole authority — preventing the 30s default from firing before a longer step timeout takes effect.

### Step type / handler dispatch

```mermaid
flowchart LR
  A["Start(ctx, req)"] --> B["sequence.Run loop"]
  B --> C{ctx cancelled?}
  C -->|yes| Z[ExecutionOutcomeCancelled]
  C -->|no| D[emit step.started]
  D --> E[executeStep]
  E --> F{dispatch table}
  F -->|run| RUN[runtime.Start + Wait + ExitCode]
  F -->|fetch| FET[fns.Download]
  F -->|signal| SIG[Program.Signal]
  F -->|dependencies| DEP[Executor func]
  F -->|extract| EXT[unpack archive via Guard]
  F -->|portable| POR[install + record apps]
  F -->|unexpose| UNX[shelf.Remove workdir]
  F -->|unknown| UNK[ErrUnknownStepType]
  RUN --> G{err?}
  FET --> G
  SIG --> G
  DEP --> G
  EXT --> G
  POR --> G
  UNX --> G
  UNK --> G
  G -->|nil| H[emit step.completed] --> B
  G -->|err & ctx cancelled| Z
  G -->|err & !ExitOnFailure| I[emit step.failed] --> B
  G -->|err & ExitOnFailure| J[emit step.failed] --> K[ExecutionOutcomeFailed]
```

---

## Variable Resolution Layering

The wizard receives steps already resolved for the host OS — the app layer's assembler walks the manifest, picks the platform target, applies variables, and produces a flat `[]step.Step`. The wizard performs only the small remaining resolutions:

| Resolution | Where it happens |
|------------|------------------|
| Manifest → flat step list (target selection, variable defaults) | App layer (`assembler`) before `Start` |
| Variable map injected into process env | `RunStep` handler — sets `config.Env = req.Vars` |
| `${VAR}` placeholders in fetch URL/destination | `FetchStep` handler — `os.Expand(..., req.Vars)` |
| `Overrideable[T]` per-OS field selection | Each handler — `field.Resolve(req.OSArch.String())` |

The wizard never touches the manifest schema, never reads from vault, and never consults configuration. Everything it needs is in the `RunRequest`.

---

## Execution Flow — Sequence

```mermaid
sequenceDiagram
  participant App as App layer (runtime repo)
  participant Wiz as wizard.Wizard
  participant Exec as Execution
  participant H as Step handler
  participant RT as runtime sub-engine

  App->>Wiz: New(depExec)
  Wiz->>RT: runtime.New()
  RT-->>Wiz: Runtime
  Wiz->>Wiz: register dispatch[Run/Fetch/Signal/Deps/Extract/Portable]
  Wiz-->>App: Wizard

  App->>Wiz: Start(ctx, req)
  Wiz->>Exec: NewExecution()
  Wiz->>Wiz: spawn goroutine (runCtx tied to ctx + shutdownCtx)
  Wiz-->>App: Execution

  loop for each step in req.Steps
    Wiz->>Exec: Emit(step.started, i)
    Wiz->>H: dispatch[s.Type()](runCtx, stepReq, s)
    H->>RT: (Run) Start + Wait
    RT-->>H: Process
    H->>Exec: Emit(pid, P)
    H-->>Wiz: nil | err
    alt err == nil
      Wiz->>Exec: Emit(step.completed, i)
    else err != nil and runCtx.Err() != nil
      Wiz-->>Wiz: outcome = Cancelled, break
    else err != nil
      Wiz->>Exec: Emit(step.failed, i, err)
      alt s.ExitOnFailure()
        Wiz-->>Wiz: outcome = Failed, break
      else
        Note over Wiz: continue loop
      end
    end
  end

  Wiz->>Exec: Finish(outcome)
  Exec->>Exec: emit ended (best-effort) + close channels
  App-->>Wiz: drain Events() loop
  App->>App: send EndExecution{outcome}
```

---

## Cancel / Stop Flow

The wizard has no API for surgical cancellation. Two cancellation paths exist, both tied to contexts.

### Per-execution cancel via caller's context

```mermaid
sequenceDiagram
  participant App as App layer
  participant Wiz as wizard
  participant Exec as Execution
  participant H as Active step handler

  App->>Wiz: Start(ctx, req)
  Wiz-->>App: Execution
  Note over Wiz: runCtx = WithCancel(ctx) + AfterFunc(shutdownCtx)
  par step is running
    Wiz->>H: handler(runCtx, ...)
  and external cancel
    App->>App: cancel(ctx)
  end
  ctx-->>Wiz: cancellation propagates to runCtx
  runCtx-->>H: Done
  H-->>Wiz: error (likely context.Canceled)
  Wiz->>Wiz: detect runCtx.Err() != nil
  Wiz->>Exec: Finish(Cancelled)
  Note over Wiz,Exec: no step.failed emitted when ctx already cancelled
```

The loop of `sequence.Run` checks `ctx.Err()` both before each iteration (skipping unstarted steps) and after each handler returns (suppressing a stale `step.failed` event in favor of the cancel outcome). Its last return also re-checks `ctx.Err()` to convert a "success" path into `Cancelled` if the cancel landed mid-final-step.

### Graceful stop of a running arrow

For a managed arrow, "stop" is not a wizard concern — it is a separate `Start` call from the app layer with `_stop` lifecycle steps:

```mermaid
sequenceDiagram
  participant User
  participant App as App layer
  participant WizExec as Wizard (_execute run)
  participant WizStop as Wizard (_stop run)
  participant Proc as OS process

  User->>App: stop(namespace)
  App->>App: cancel _execute context
  WizExec->>Proc: runCtx cancelled, runtime kills process
  WizExec-->>App: Execution drains, outcome=Cancelled
  App->>App: send EndExecution{Cancelled}
  App->>App: assemble _stop steps (SignalSteps + cleanup)
  App->>WizStop: Start(ctx, RunRequest{Method:"_stop", Stops: runID, PID: lastPID, Steps:[...]})
  WizStop->>Proc: SignalStep → SIGTERM/SIGKILL/SIGINT
  WizStop-->>App: Execution drains, outcome=Success
```

`SignalStep` signals the program the wizard took before the steps of the stop began.

### Which program a stop takes

A saved pid can be missing, because a stop came before it was recorded, or be the one of an earlier step. So a `_stop` first asks the run itself (`internal/supervision`, by `req.Stops`):

1. The run is halted: it starts no further step. This is for good, also when the stop fails, since the row then follows the one program that goes on.
2. The stop waits until the program of the step that runs is known, or the run has ended. A step without a program ends first, and then nothing is left to signal. The halt ends a download at once, whether it waits, is paused or loads, and its half stays for the next try; the run ends as `cancelled`. Only the hash of a file that is already here is taken to its end.
3. A program the row doesn't have yet is reported with `pid` and `OfStopped`, so a failed stop, or a Core that ends during it, still leaves the row with its program.

A run this Core didn't start isn't known here. Its program is the one of `req.PID` and `req.StartedAt`. A stop that `Shutdown` cancels while it waits emits `still_running`.

### A run beside a running arrow

A request with `Beside` runs only while the arrow's own run does (`internal/supervision/internal/beside`). When that one ends, by a stop, by itself, or after this Core took it back, the run beside is cancelled, which ends its program, and waited for. A stop does this before its own first step. It is cancelled at `Shutdown` like a one-shot method.

### Waiting for the program

After the steps of `_stop` the wizard waits until the program has ended (on macOS and Linux its whole process group), up to the `timeout` of the last signal step that has one, else 30 seconds. If the program goes on, the last step fails with a message that names the pid. Nothing is ended by force that the manifest didn't ask for.

A stop that fails or is cancelled while the program goes on emits `still_running` and follows the program until it ends, so its end is reported by the execution the row now holds. A program that was saved without a start time is never signalled and the steps of the stop don't run: it emits `still_running` and `detached`. When `Shutdown` cancels that, the execution ends with `cancelled` and the row stays `running` for the next start. The run being stopped has its own execution, whose progress the row no longer takes; neither waits for the other.

### An app opened without Quiver

`internal/appwatch` finds the apps of installed arrows that run although Core didn't start them. It asks its `Library` (the runtime repository) for the work folder of each installed arrow, compares the programs that run with the apps in them, and tells the library which arrow's app is open, with its pid and start time. What it means for the row is the library's matter. From then on the program is taken with `Resume` and stopped like one that Core started.

- **What is compared.** The executable of the arrow's desktop entry, as `${ARROW_APP}` has it (`shelf.OwnApp`): in the bundle in Applications on macOS, the target of the entry elsewhere. Both paths must lead to the same file, so a program with the same name elsewhere never counts. Of several copies the oldest is the app.
- **What is never found.** An arrow without a desktop entry; a launcher or script, whose program is another file; an app that two installed arrows name; on macOS a bundle that belongs to another version of the arrow; a program whose path can't be read, such as another user's; an app that was opened from a folder which has since been renamed or set aside. On Linux and macOS an app is still found when only its file was replaced.
- **One list for all arrows.** Linux and Windows read the path of every process. macOS lists the user's processes with one `sysctl` and asks for the path only where the name fits.

### Process registry — none

`internal/supervision` knows the runs that go on, by id and only for a stop to find them. There is no registry of processes: the runtime sub-engine signals through the OS, after checking the start time.

---

## Crash Recovery

The wizard contributes two primitives to crash recovery; the app layer drives the actual reconciliation.

### Wizard primitives

| Primitive | Behavior |
|-----------|----------|
| `Wizard.Resume(ctx, req)` | Decides whether the saved program is still ours and alive, and follows it (see [runtime.md](runtime.md)) |
| `RunRequest.PID`, `StartedAt` | Let a freshly constructed wizard act on a program that survived a crash without ever having spawned it |

### App-layer flow on startup

```mermaid
flowchart TD
  S[runtime repo Start] --> L[listArrows]
  L --> P[for each persisted namespace<br/>preload aggregate]
  P --> ST{aggregate.State}
  ST -->|Running| RA[recoverRunning]
  ST -->|Installing<br/>Uninstalling<br/>Updating<br/>Draining| RI[RecoverInterrupted command]
  ST -->|Absent/Ready/Detached/Removed/Outdated| OK[no action]
  ST -->|Stopping| ST2[RecoverInterrupted command<br/>→ the run being stopped, state=Running]
  ST2 --> RA
  RA --> CHK{what wizard.Resume reports}
  CHK -->|nothing yet| RUN[stays Running, followed to its end]
  CHK -->|detached| DET[RecordDetached command<br/>→ state=Detached]
  CHK -->|ended| END[EndExecution unknown<br/>→ state=Ready]
  RI --> RST[transient state reset<br/>→ Ready or Absent]
```

The wizard itself starts empty; `RecoverTransients` (in `internal/app/repositories/runtime/internal/recovery.go`) walks the persisted aggregates and either:

- **Resumes** — for a `Running` aggregate, and a `Stopping` one with a saved program, `Wizard.Resume` takes the program back and the same drain as after a start writes what it reports.
- **Recovers interrupted** — for any namespace stuck in another transient state (`Installing`/`Uninstalling`/`Updating`/`Draining`, or `Stopping` without a saved program), a `RecoverInterrupted` command resets the aggregate back to a stable state, after the program of an install, uninstall or update was ended.

The PID and start time are persisted through the `RecordPID` asynx command (sent by `drainExecution` when the wizard emits `EventKindPID`). On the next boot, those fields are the only bridge from the previous wizard generation to the new one.

### Wizard stateless refactor consequences

| Before PR #155 | After PR #155 |
|----------------|---------------|
| Wizard held `executions map[ns]CancelFunc` | No map; cancel via caller's `ctx` |
| Wizard held `processKeys map[ns]string` | No map; `SignalStep` signals the program of `req.PID` and `req.StartedAt` |
| `Cancel(namespace)` method on Wizard | Removed; no method |
| Recovery had to reconcile in-memory wizard state with persisted state | Wizard starts empty; recovery only touches persisted aggregates |
| `SignalStep` looked up a `Process` handle by key | `Runtime.Take` finds the program by pid and start time |

---

## Shutdown

`Shutdown(ctx)` is the only wizard-wide control verb.

```mermaid
sequenceDiagram
  participant App
  participant Wiz as wizard
  participant Exec1 as Active Execution A
  participant Exec2 as Active Execution B

  App->>Wiz: Shutdown(ctx)
  Wiz->>Wiz: shutdownOnce: shutting=true; cancel(shutdownCtx)
  par AfterFunc on Exec A
    Wiz->>Exec1: cancel runCtx
    Exec1-->>Exec1: handlers unwind, Finish(Cancelled)
  and AfterFunc on Exec B
    Wiz->>Exec2: cancel runCtx
    Exec2-->>Exec2: handlers unwind, Finish(Cancelled)
  end
  Wiz->>Wiz: wg.Wait → close(done)
  alt ctx not expired
    Wiz-->>App: nil
  else ctx expired first
    Wiz-->>App: ctx.Err()
    Note over Wiz: cleanup continues in background
  end
```

After the first `Shutdown`, the `shutting` flag short-circuits new `Start` calls — they receive an `Execution` already finished with `Cancelled`, no goroutine is spawned, and no handler runs.

Only `_install`, `_uninstall`, `_update`, `_stop` and a method beside a running arrow are cancelled and waited for. `_execute` and every other custom method outlive the daemon: a program that still runs when it comes back is what `Resume` is for. An execution whose steps open an interface is the exception and ends with the daemon, because the interface is reached only through this daemon's proxy and can't be handed to the next one.

---

## Error Handling

The wizard returns no domain-wrapped error type. Step handlers return raw errors (sentinels where useful, e.g. `ErrNonZeroExit`, `ErrNoProcess`, `ErrInvalidSignal`); the wizard delivers them verbatim in the `step.failed` event's `Err` field. The app layer is responsible for any logging, classification, or user-facing translation.

The sentinels exposed at the public boundary are `ErrUnknownStepType` (re-exported from `internal/models`), surfaced when the dispatch table has no entry for a step's type, `ErrShuttingDown` and `ErrVacuousProbe`. A refused `expose` entry's `step.failed` error wraps `internal/step/expose.ErrRefused`.

---

## Cross-References

| Topic | Spec |
|-------|------|
| Process spawn, signaling, OS abstraction | [`runtime.md`](runtime.md) |
| Step types, manifest grammar, lifecycle methods | [`manifests/v0/arrow.md`](manifests/v0/arrow.md) |
| Use-case orchestration, assembler, hook drainage | [`usecases.md`](usecases.md) |
| Asynx command surface (`BeginExecution`, `AdvanceStep`, `RecordPID`, `EndExecution`) | [`commands.md`](commands.md) |
| Subscription topology (`runtime.begun.*`) and crash recovery wiring | [`subscriptions.md`](subscriptions.md) |
