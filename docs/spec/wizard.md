# Quiver — Wizard Engine

## Purpose

The Wizard is a step-execution coordinator. Given an arrow namespace, a method (`_install`, `_execute`, `_stop`, `_uninstall`, `_update`), a list of fully resolved steps, and a resolved variables map, the Wizard runs the steps sequentially in a background goroutine and reports progress to the caller through an event channel.

The Wizard is pure infrastructure: it has no knowledge of arrow lifecycle state, asynx aggregates, vault, or any application concept. It receives a `RunRequest`, returns an `Execution` handle, and emits events. The use case / app layer owns variable resolution, manifest interpretation, working-directory allocation, and translating Wizard events into asynx commands.

The package layout under `internal/engine/wizard/`:

| Path | Role |
|------|------|
| `wizard.go` | Public `Wizard` interface, `New` + `WithSandboxHome`, `Start`, `Probe`, `Shutdown`, `PathStatus`, `SetupPath`, and the `Plan` function |
| `programs.go` | `Attach`, which follows a process this wizard didn't start, on a ticker, `Detect`, `EndProcess` |
| `processes.go` | `IsTaken`, `Living` |
| `internal/models/` | `RunRequest`, `Target`, `Event`, `EventKind`, `Execution`, `ExecutionImpl` |
| `internal/step/` | `Handler[S]` generic interface, `Request` carrier |
| `internal/step/run/` | `RunStep` handler — spawns OS processes |
| `internal/step/download/` | `FetchStep` handler — HTTP download via `internal/core/fns` |
| `internal/step/signal/` | `SignalStep` handler — signals the target of its run |
| `internal/step/dependencies/` | `DependenciesStep` handler — calls an injected `Executor` |
| `internal/step/extract/` | `ExtractStep` handler — unpacks an archive into a directory |
| `internal/step/portable/` | `PortableStep` handler — materializes an AppImage, `.dmg`, archive or bare executable as a Quiver-owned app; its `internal/install` places the files, writes `${WORKDIR}/.quiver-apps.json` and anchors paths to the workdir |
| `internal/step/expose/` | `Plan` (the synthetic `expose`/`unexpose` steps of a run) and the `ExposeStep`/`UnexposeStep` bridge to `internal/shelf`: applies a run's expose steps in one shelf pass and reports each entry's outcome; removes the entries owned by the run's workdir |
| `internal/shelf/` | Places and removes an arrow's `expose` entries on the host (CLI commands, desktop entries) and reports/sets up `PATH`. `shelf.go` only orchestrates; `internal/platform.ForOS` composes, once, the OS's strategies from `internal/{cli,desktop/bundle,desktop/xdg,desktop/lnk,pathenv}` over `internal/{host,discover,ownership,fsguard,userpath,models}` (host layout, `auto` resolution, entry ownership, path guards, the Windows user `Path`, shared types); `mocks/` holds the test doubles |
| `internal/stopping/` | A `_stop` run: its signal steps wait for the program to end, and it fails when the program goes on. See [Stopping an arrow](#stopping-an-arrow) |
| `internal/reach/` | The target of a method that runs beside the arrow: its signal steps reach the arrow's program and don't wait for its end |
| `internal/sighting/` | Finds the running program of each arrow in one list of what runs |
| `internal/unpack/` | Archive, AppImage and DMG extraction behind a safety `Guard` (path-escape, symlink, size and entry-count limits); shared by `extract` and `portable`. Its `internal/{archive,appimage,dmg,guard,models}` hold the formats and the guard, `mocks/` the fixture builders |
| `internal/workfs/` | Path containment (`Inside`), relocation, the rename-aside `Swap` shared by `portable`, `unpack` and the shelf, what is set aside and when it goes (`aside.go`), and the reason a file can't be replaced (`ErrInUse`, and `ErrMayBeInUse` where the system doesn't say) |
| `internal/runtime/` | Process spawn/signal sub-engine (see `runtime.md`) |
| `internal/mocks/` | Test doubles |

The `runtime/` subdirectory has its own spec at `runtime.md`; this document describes only the wizard engine itself.

---

## Stateless Architecture

The Wizard keeps no state of an arrow. The `wizard` struct holds:

| Field | Purpose |
|-------|---------|
| `dispatch` | A read-only `StepType → handler` table, filled in `New` |
| `runtime` | The shared process sub-engine |
| `work` | A `shutdown.Group`: admits every run, follower and probe until `Shutdown`. It cancels and waits for the one-shot runs, the runs that hold a surface, the runs beside an arrow, the followers of attached processes and the probes |
| `running` | The runs in flight by the id of their run, so a `_stop` can take over the run it stops. An entry lives as long as its run |
| `stopping` | Runs a `_stop` |

There is no map from a namespace to a run or a process, and no `Cancel(namespace)`. `Start` doesn't check whether another run of the same namespace is going on; the aggregate does.

### Why this matters

Crash recovery and concurrency become trivial. The wizard never has to reconcile in-memory state with persisted state, because there is no in-memory state to reconcile. After a crash and restart, the wizard begins life empty; the app layer is responsible for re-driving any executions that were transient at the time of the crash, and for handing a process that survived to `Attach`.

### Cancel semantics under the stateless model

The wizard exposes no cancel verb. Cancellation is delivered through one of two contexts wired into every running step:

| Source | Effect |
|--------|--------|
| `ctx` passed to `Start(ctx, req)` | When the caller cancels its context, `Start` derives a `runCtx` from it; cancellation propagates through every step handler (timeouts, `proc.Wait`, HTTP download, signal dispatch) |
| `Shutdown(ctx)` | Cancels every run the wizard waits for, and admits no new one |

Stopping an arrow isn't a cancellation. It is a `_stop` run of its own. See [Stopping an arrow](#stopping-an-arrow).

---

## Public Interface

### Wizard

| Method | Behavior |
|--------|----------|
| `Start(ctx, req) Execution` | Launches a goroutine to execute `req.Steps` sequentially; returns the `Execution` handle immediately |
| `Shutdown(ctx) error` | Cancels every run that ends with the daemon, waits (bounded by `ctx`) for them, returns `nil` on success or `ctx.Err()` on timeout |
| `Living(Process) *Process` | The program as it is now, held by one of its processes that lives, or nil when none does. The first process may be gone: what recovery and the refusal of orders ask |
| `Attach(ctx, Process) Execution` | Follows a process this wizard didn't start, on a ticker, and ends the execution as `unknown` when the process is gone. Awaited by `Shutdown`, which releases it without an outcome |
| `Detect(ctx, requests) ([]Detection, error)` | Which of the given arrows have their desktop app running, from one list of programs. See [Finding an app opened outside Quiver](#finding-an-app-opened-outside-quiver) |
| `EndProcess(ctx, Process) error` | Asks a program that was left behind to quit, waits, then ends what is left of it ([runtime.md](runtime.md#ending-a-program)) |
| `IsTaken(pid) bool` | Whether the number is in use, by whomever. Recovery uses it only for rows an older version saved without a birth |
| `PathStatus(ctx) (PathStatus, error)` | Reports whether `~/.quiver/bin` is on `PATH` and which shell files configure it; backs `GET /v0/system/path` |
| `SetupPath(ctx) (PathStatus, error)` | Appends `~/.quiver/bin` to the user's `PATH` (shell rc files, or the user `Path` on Windows, then broadcasts `WM_SETTINGCHANGE` so Explorer and new terminals see it); runs only on explicit user action (`POST /v0/system/path`), never on its own |

`Shutdown` can be called again: it waits for the same runs. After `Shutdown` is invoked, any further `Start` call returns an `Execution` that is immediately finished with `ExecutionOutcomeCancelled`.

### Constructor

`New(depExec stepdeps.Executor, extractMaxBytes int64, opts ...Option) (Wizard, error)`

The first argument is the dependency-step executor function. Passing `nil` makes every `DependenciesStep` a no-op (used in tests and in lifecycles where dependency resolution is delegated outside the wizard). The second is the uncompressed-size cap the `extract` and `portable` handlers enforce (the engine container passes `arrows.extract_max_bytes`). `WithSandboxHome(home)` keeps every exposed entry and the `PATH` the wizard reports inside `home` instead of the user's real home; the engine container passes it whenever it runs under `WithHomeDir`, so tests never touch the real `~/.quiver/bin`, desktop entries or `/Applications`. The constructor builds the runtime sub-engine via `runtime.New()` (which fails with `ErrUnsupportedOS` outside `darwin`/`linux`/`windows`) and the shelf, then registers the built-in handlers in the dispatch table.

### RunRequest

| Field | Meaning |
|-------|---------|
| `ID` | The run's id, the one its row carries |
| `Namespace` | Arrow namespace (used as the `NSKey` in step requests) |
| `Method` | Lifecycle method name (carried through but not interpreted) |
| `Variables` | Fully resolved environment variables; passed verbatim to handlers |
| `Steps` | Resolved domain steps (see `manifests/v0/arrow.md`) |
| `WorkDir` | Absolute working directory for processes and relative `FetchStep` destinations; allocated by `vault` |
| `Process` | The arrow's process, for a `SignalStep` in `_stop` or in a method that runs beside the arrow |
| `Stops` | The id of the run a `_stop` ends |
| `Beside` | The run stands beside a running arrow. It ends with the daemon, because a second run can't be taken back |

The wizard does not look up `WorkDir` or resolve variables — both arrive ready to use. Variable resolution layering happens in the app layer (`internal/app/repositories/runtime/internal/assembler`), not here.

### Execution

The handle returned from `Start` and `Attach`.

| Accessor | Description |
|----------|-------------|
| `Events() <-chan Event` | Everything that happens, in order. The last one is `ended`, and then the channel closes. Nothing is dropped. The channel holds what the steps of a run say, and only the first `pid` of a step waits for its reader: the step goes on when the row has the process |
| `Done() <-chan struct{}` | Closed when the execution has finished. `Outcome()` is valid after this |
| `Outcome() ExecutionOutcome` | `success`, `failed`, `cancelled`, or `unknown` for an attached process. A run that Core cuts short is `cancelled` even when its last step has completed, because what follows a run isn't known to have happened. Empty when an attached process was released because the daemon stops |
| `Left() *Process` | What still runs of the arrow's program after a `_stop`; nil when it has ended |

---

## Events

Eight event kinds, all carried in a single `Event` struct.

| Kind | Fields populated | When emitted |
|------|------------------|--------------|
| `step.started` | `StepIndex` | Before each step's handler runs |
| `step.completed` | `StepIndex` | After a step's handler returns `nil` |
| `step.failed` | `StepIndex`, `Err` | After a step's handler returns a non-nil error and the context is not yet cancelled |
| `pid` | `Process` | Emitted by the run handler while `runtime.Start` waits, as soon as a process runs, and again when another process of the program takes its place; carries its number and birth |
| `unended` | `Process` | Emitted by the `run` handler when a step was killed, by its timeout or a cancel, and a process of its program lives all the same. The row remembers it, and nothing begins on the arrow until it is gone |
| `surface` | `Surface` | Emitted by the `run` handler before it starts a process whose step has a `ui` node, with the interface it opens (`title`, `mode`, `path`, and `dir` for static) |
| `surface.closed` | none | Emitted by the same `run` handler when that process ends, whatever the outcome (exit code, signal, failure to start, timeout, cancel). The socket is released then |
| `ended` | `Outcome` | The last event, before the channel closes |

Nobody hears the events of a probe: its steps run with a nil `Emit`, and every handler takes that for "nobody is listening".

The app layer subscribes to these via `drain` in `internal/app/repositories/runtime/internal/drain.go`, translating each into an asynx command:

| Wizard event | Asynx command |
|--------------|---------------|
| `step.started` | `AdvanceStep{ToStatus: running}` |
| `step.completed` | `AdvanceStep{ToStatus: completed}` |
| `step.failed` | `AdvanceStep{ToStatus: failed, Error: …}` |
| `pid` | `RecordPID{Process: …}` |
| `unended` | `RecordUnended{Process: …}` |
| `surface` | `SetSurface{Namespace, ExecutionID, Surface}`, then a readiness probe records `ready` (see [surface.md](surface.md)) |
| `surface.closed` | `ClearSurface{Namespace, ExecutionID}`, then `CloseSurface` releases the socket. Dropped, with nothing released, when the execution has been superseded; sent through the same version-conflict retry as the other commands |
| `ended` | (loop exits; `EndExecution{Outcome, Left}` follows, or `EndStoppedRun` when a `_stop` has taken the row over by then) |

The Wizard does not call asynx, never knows about step indexing offsets, and never edits aggregate state — the hook layer owns that translation.

A step that can't replace a file of the arrow fails with the first reason the system gave, and names the file. Windows refuses to replace a file another program has open, also one that runs. When it answers with a sharing or a lock violation, the step says that another program has it open. When it answers that the access is denied, which it also does for a matter of rights and for a folder with an open file in it, the step says that access was denied and that another program may have it open. `Swap` only renames the previous folder aside, so a failed move puts it back, and a fetched file takes the place of a running one the same way.

A `fetch` step whose download does not match its declared `sha256` fails with `download.ErrChecksumMismatch`, re-exported as `wizard.ErrChecksumMismatch`; the `step.failed` event's `Err` keeps that chain, so the runtime repository detects it with `errors.Is` and retries the run once against a refreshed manifest (see [usecases.md](./usecases.md#drain-goroutine--wizard--asynx-bridge)). The wizard itself neither retries nor refreshes anything.

---

## Step Types

The dispatch table is fixed at construction time. Eight step types map to eight handlers, and `expose` steps are run by the wizard loop itself (see [Exposure](#exposure)); an unknown step type returns `ErrUnknownStepType` and is reported as `step.failed` (treated as a normal step failure, honoring the step's `ExitOnFailure`).

| Step type | Handler | Description |
|-----------|---------|-------------|
| `run` | `internal/step/run` | Spawns a shell-wrapped command; emits `EventKindPID` after start, and again when another process of the program has to be named; blocks on `Wait` until the program is over, which in `_execute` is when nobody of it is left, and in every other method 30 seconds after its first process has ended at the latest (`stepPatience` in `wizard.go`, handed to the runner) ([runtime.md § Process](runtime.md#process)); non-zero exit returns `ErrNonZeroExit`. When the step has a `ui` node, the handler validates it and emits `EventKindSurface` before starting the process, and defers `EventKindSurfaceClosed` so every way out closes it; it serves nothing. A listening ui requires `ARROW_UI_LISTEN` in `req.Vars` (else `run.ErrNoSocket`, and nothing starts); a `static` ui resolves its directory inside the workdir with symlinks followed, refusing an escape or a non-directory (`run.ErrBadStaticDir`), and is reported ready |
| `fetch` | `internal/step/download` | Downloads URL → `WorkDir`-relative or absolute destination via `internal/core/fns`; expands `${VAR}` references using `req.Vars` |
| `signal` | `internal/step/signal` | Signals the target of the run with a `SignalKind` (graceful/kill/interrupt). In a `_stop` it then waits for the program to end, for its `timeout` at most. Without a target it returns `ErrNoProcess` |
| `dependencies` | `internal/step/dependencies` | Calls the `Executor` injected at `New`; if `nil`, a no-op |
| `extract` | `internal/step/extract` | Unpacks a tar (plain or `.gz`/`.xz`/`.bz2`/`.zst`), zip or single compressed file into a `WorkDir`-anchored directory through `internal/unpack`; refuses an AppImage or `.dmg` with `ErrPortableFormat`, pointing at `portable` |
| `portable` | `internal/step/portable` | Installs an AppImage, `.dmg`, archive or bare executable as a Quiver-owned app (staging directory, ownership marker, swap with rollback), records the apps it produced in `${WORKDIR}/.quiver-apps.json`, then removes the source when it lies inside the workdir |
| `expose` | `internal/step/expose` (batch) | One step per `expose` entry of the target; see [Exposure](#exposure) |
| `unexpose` | `internal/step/expose` | Removes the entries owned by `req.WorkDir`; see [Exposure](#exposure) |

### Exposure

Placing an arrow's `expose` entries on the host is a side effect of running its lifecycle, so it happens inside the wizard run. The wizard plans the steps itself: `wizard.Plan(method, arrow, os, steps)`, which the runtime repository's `plannedAssembler` applies to every assembled run before the run is recorded, so the added steps are recorded like any other. For a target that declares `expose` entries, `_install` and `_update` end with one `expose` step per entry (desktop entries first, then CLI, in declaration order; title `Expose <kind> <name>`), and `_uninstall` starts with one `unexpose` step (`Remove exposed entries`). Neither is ever fatal (`ExitOnFailure` is false).

- **Expose.** When the loop reaches the run's contiguous `expose` steps it applies them in one shelf pass — a macOS `.app` bundle moved out of the workdir relocates CLI entries pointing into it, and the pass prunes the entries of the same bare namespace it did not place — then reports every step on its own: `step.completed` when the entry was placed, or when an `auto` entry resolved to nothing (the event then carries a `Note` such as `nothing exposed: no executable found`, and the skip is logged at info), `step.failed` with an error wrapping `ErrRefused` when the shelf declined it (a name owned by another namespace or by the user, a target outside the workdir, …). A refusal fails its step, never the run. Every non-fatal step failure, an `expose` refusal included, is also logged as a warning (`slog`) with the namespace and step index, so it is visible outside the step progress. Because the steps come last, a fatal failure earlier in the run leaves nothing exposed.
- **Unexpose.** Removes only the entries that point into this run's workdir, plus entries of the same bare namespace whose workdir no longer exists. Ownership lives on each entry — the symlink target, the `X-Quiver-Namespace`/`X-Quiver-Workdir` lines of a `.desktop` file, a Windows user `Path` entry lying inside the namespaces dir, the `quiver:<bare>|<workdir>` description of a Start Menu shortcut, the `net.quiver.namespace` xattr on a macOS bundle — so uninstalling `bat@v1` never removes an entry that `bat@v2` took over. Taking over is by bare namespace: applying `bat@v2` replaces `bat@v1`'s entry of the same name.

`unexpose` is non-fatal like `expose`: a failure in it is logged and the uninstall carries on.

**Auto-discovery (`path: auto`).** The shelf finds the entry's target in the workdir by scanning it (at most four levels deep) and matching executables against the repo name and the entry name.

- *Single-executable fallback.* For a desktop `auto` entry on Windows and Linux, when nothing matches by name but the scan found exactly one executable, that executable is the target, and the entry is named from the manifest entry's `name`. With several unmatched executables the entry is still skipped (it resolves to nothing, which is a completed step carrying a note).
- *Nested bundles (macOS).* A `.app` sitting directly at the workdir root is found as before; when none is, `auto` looks one wrapper directory deep (`<workdir>/<wrapper>/Foo.app`, as many archives unpack) and records and finds the bundle there. Bundles stay opaque: the scan never looks inside a `.app`. A `__MACOSX` directory (what macOS archivers add to a zip, mirroring the real tree with AppleDouble stubs) is never a wrapper: a bundle name inside it is not an app, so the unpacker does not record it and discovery ignores it in records written before that. When several apps remain, the one named like the repository or the entry wins, and names are compared ignoring case, spaces, `-`, `_` and `.` (the repository `PrismLauncher` ships `Prism Launcher.app`); several apps and none matching is still ambiguous and exposes nothing.
- *Helper skip list.* The scan ignores files that are never the app's launcher: `chrome-sandbox`, `chrome_crashpad_handler`, `crashpad_handler`, and shared libraries (`*.dylib`, `*.so`, `*.so.<n>`); and it does not descend into `node_modules`, `resources`, `lib`, `lib64` or `locales` directories (case-insensitive), nor into hidden directories.

Per OS, an entry is placed as follows. **macOS:** a CLI entry is a symlink in `~/.quiver/bin` (an unsigned Mach-O outside a bundle is ad-hoc signed on Apple silicon); a desktop entry moves the `.app` bundle into `/Applications`, else `~/Applications`, and tags it. **Linux:** a CLI entry is a symlink in `~/.quiver/bin`; a desktop entry is a `.desktop` file in `~/.local/share/applications`. **Windows:** a CLI entry appends the folder holding its `.exe` to the user `Path` (`HKCU\Environment\Path`, keeping its `REG_EXPAND_SZ` type and every existing entry, never prepending) and broadcasts `WM_SETTINGCHANGE`, the way winget does — the command is the executable's own name, whatever the entry's `name`, and two entries in one folder share one `Path` entry; `unexpose` drops only the claimed `Path` entries inside the namespaces dir. A desktop entry is a `.lnk` in the `Quiver` Start Menu folder, written and read in pure Go ([MS-SHLLINK]); an entry name Windows cannot hold (a reserved device name such as `CON`, or a trailing dot or space) is refused.

The results travel only as the run's step progress; nothing outside the wizard knows the shelf exists. `PathStatus`/`SetupPath` are the one other door into it.

### Step Request

Every handler receives a `step.Request` derived from the `RunRequest` plus per-execution context.

| Field | Source |
|-------|--------|
| `NSKey` | `req.Namespace.String()` |
| `WorkDir` | `req.WorkDir` |
| `Vars` | `req.Variables` |
| `OSArch` | `runtime.GOOS + "/" + runtime.GOARCH`, computed per call; used to resolve `Overrideable[T]` step fields to their platform-specific value |
| `Target` | What a signal step acts on: the arrow's program, or nil |
| `Placed` | Asked only when a step left something behind: the arrow's apps that are on the machine by then (`shelf.Expected`) |
| `Patience` | How long the step waits for what it left behind. Zero, without an end, in `_execute` |
| `Emit` | The `Execution.Emit` function — handlers use it to push events mid-step (currently only the run handler emits `pid`) |

### Per-step timeouts

`RunStep`, `FetchStep`, `SignalStep`, `ExtractStep`, and `PortableStep` each carry an `Overrideable[string]` `Timeout` field. When non-empty, the handler resolves it for the current OS, parses it as a Go `time.Duration`, and derives a `context.WithTimeout` from the parent context. A `SignalStep` uses it as the time it waits for the program to end. The fetch handler additionally disables the underlying HTTP client's default timeout (`config.WithTimeout(0)`) so the wrapping context deadline becomes the sole authority — preventing the 30s default from firing before a longer step timeout takes effect.

### Step type / handler dispatch

```mermaid
flowchart LR
  A["Start(ctx, req)"] --> B["runSteps loop"]
  B --> C{ctx cancelled?}
  C -->|yes| Z[ExecutionOutcomeCancelled]
  C -->|no| D[emit step.started]
  D --> E[executeStep]
  E --> F{dispatch table}
  F -->|run| RUN[runtime.Start + Wait + ExitCode]
  F -->|fetch| FET[fns.Download]
  F -->|signal| SIG[Target.Signal]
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
  Wiz->>Wiz: spawn goroutine (runCtx tied to ctx, and to Shutdown when the run ends with the daemon)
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

A run is cancelled through its context, by its caller or by `Shutdown`. An arrow is stopped by a `_stop` run.

### Per-execution cancel via caller's context

```mermaid
sequenceDiagram
  participant App as App layer
  participant Wiz as wizard
  participant Exec as Execution
  participant H as Active step handler

  App->>Wiz: Start(ctx, req)
  Wiz-->>App: Execution
  Note over Wiz: runCtx = WithCancel(ctx), also cancelled by Shutdown when the run ends with the daemon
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

The `runSteps` loop checks `ctx.Err()` both before each iteration (skipping unstarted steps) and after each handler returns (suppressing a stale `step.failed` event in favor of the cancel outcome). The final `runSteps` return also re-checks `ctx.Err()` to convert a "success" path into `Cancelled` if the cancel landed mid-final-step.

### Stopping an arrow

`Start` with the method `_stop` names the run it ends in `Stops` and the arrow's process in `Process`.

```mermaid
sequenceDiagram
  participant App as App layer
  participant Stop as _stop run
  participant Run as the run it stops
  participant Prog as the arrow's program

  App->>Stop: Start(ctx, RunRequest{Method: "_stop", Stops, Process, Steps})
  Stop->>Run: Halt: start no further step
  Run-->>Stop: the process of the step that runs now
  loop each signal step
    Stop->>Prog: Signal
    Stop->>Prog: wait for its end, up to the step's timeout
  end
  alt nothing of the program is left
    Stop-->>App: success, Left() is nil
  else it goes on
    Stop-->>App: failed, Left() is what still runs
    App-->>Stop: the row says so
    Stop->>Run: Lift: go on after this step
  end
```

- **The run that is stopped starts nothing while the stop lasts.** `Halt` says so, and answers with the process of the step that is running. If that step hasn't said yet which process it started, `Halt` waits for it, so a stop that comes early reaches the program too. A run that would begin its next step in the meantime waits for the verdict of the stop. When the stop left the program running and the row says so, `Lift` lets the run go on: its next step begins once the program has ended, and its outcome is its own. In every other case `Uphold` keeps it from beginning another step: the program is over, the row couldn't be written, or Core cut the stop short. A run with steps left is then `cancelled`. A step that isn't a program is cut by the halt at once, and that ends its run too. A program that was taken back after a restart is only followed, so nothing begins after it.
- **A signal step waits.** Its `timeout` is how long it gives the program to end, 30 seconds when the manifest names none. If the program goes on, the step has failed, and the next step runs unless `exit_on_failure` says otherwise. That is how an author asks with `graceful` and insists with `kill`.
- **A stop without a signal step waits too.** Steps that ask the program to quit in another way, with a command of its own for example, get the same 30 seconds after the last one.
- **Core doesn't end the program by force.** If it goes on, the stop has failed: `Left()` says what still runs, the row is `running` again with it, and `last_return` says that the stop failed and why. A program that ignores a stop may be saving something, and only its author or the person can decide that it must go.
- **A program nobody runs is a stopped one.** A signal step that finds nothing left has done its work.
- **Core stops while a stop runs.** The stop is cancelled and the arrow's program goes on. The next start of Core takes it back. A program that started after its stop is ended, because no row will ever name it.

A method that runs beside the arrow can have signal steps as well, to have the arrow read its settings again for example. They reach the same program and don't wait.

---

## Crash Recovery

The wizard contributes these primitives to crash recovery; the app layer drives the actual reconciliation.

### Wizard primitives

| Primitive | Behavior |
|-----------|----------|
| `Wizard.Living(process)` | Looks at the whole program: a process of it that lives, or nil |
| `Wizard.Attach(ctx, process)` | Follows the process until it ends |
| `Wizard.EndProcess(ctx, process)` | Ends what nothing can take back: a process with an interface, a method that ran beside its arrow, or a step of an install, an update or an uninstall |

The wizard itself starts empty. `RecoverTransients` (`internal/app/repositories/runtime/internal/recoverer.go`, the rows of the table in `recoverer_row.go`) walks the persisted aggregates and decides. The table is in [runtime.md § After a restart](runtime.md#after-a-restart).

### Finding an app opened outside Quiver

`Detect` takes the arrows with a desktop app (`DetectRequest`: namespace, folder, desktop entries) and answers with the process of each one that runs.

- `shelf.Programs` says which programs those entries put on this machine: the executable of the app in Applications on macOS, the program in the arrow's folder elsewhere, or what the entry names with `process`.
- `internal/sighting` compares them with one list of what runs. The path must lead to the same file. A program of the same name in another folder is never taken for the app.
- **A program whose file was replaced is still the app.** The steps of another version can replace the app while a person has it open. Then it runs from a file that is gone (Linux writes ` (deleted)` behind the path), from a folder that was set aside, or from the program another version had placed. `shelf.Former` names the last two: on macOS the apps in Applications that were set aside for this folder, and elsewhere what `${WORKDIR}/.quiver-app-before` says, which is written when the arrow's app becomes another program in its folder and counts only while that file is gone: one that is still there may be a command by now.
- Of several that match, the oldest is the app.

**What Core replaces isn't deleted while its program runs.** What replaces an app or a folder of the arrow (`expose` on macOS, `portable` everywhere) moves the old one aside, puts the new one in its place, and then removes the old one only when no process has its executable in it (`sighting.UseIn`). Otherwise it is kept as `<name>.quiver-old2`, or the next number that is free; the name without a number exists only during the exchange, so a start after a crash knows which one to put back. It goes when the arrow exposes its entries again, or when the step runs again. An uninstall removes it in any case. When nobody can tell what runs, it stays as well. Not seen are programs of another user of the machine, and a script whose interpreter lies elsewhere. What a step's own command deletes, Core can't keep.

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
  Wiz->>Wiz: work.Stop: admit nothing new, cancel what it holds
  par Exec A
    Wiz->>Exec1: cancel runCtx
    Exec1-->>Exec1: handlers unwind, Finish(Cancelled)
  and Exec B
    Wiz->>Exec2: cancel runCtx
    Exec2-->>Exec2: handlers unwind, Finish(Cancelled)
  end
  Wiz->>Wiz: wait for all of them
  alt ctx not expired
    Wiz-->>App: nil
  else ctx expired first
    Wiz-->>App: ctx.Err()
    Note over Wiz: cleanup continues in background
  end
```

Not every run ends with it. The four one-shot methods (`_install`, `_uninstall`, `_update`, `_stop`) are cancelled and waited for. Every other method, `_execute` and the custom ones, runs a supervised process that outlives the daemon and is followed again by the next one. The group admits those runs and then lets go of them. Two kinds of run end like a one-shot method although their method isn't one: a run that holds a ui surface, because its interface is reached only through this daemon's proxy, and a run beside a running arrow (`Beside`), because only the arrow's own run can be taken back. A follower of an attached process is waited for too, and ends without touching the process.

After the first `Shutdown`, the group admits no new `Start` call: the caller receives an `Execution` already finished with `Cancelled`, no goroutine is spawned, and no handler runs.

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
