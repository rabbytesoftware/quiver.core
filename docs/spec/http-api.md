# Quiver — HTTP API

## Overview

The HTTP API is the external interface to Quiver.core. It is an infrastructure module — it accepts HTTP requests, extracts parameters, calls into the use case layer, and returns responses. It has no knowledge of domain commands, Asynx, or execution internals.

The API is mounted as one or more **versions**. Each version implements a small interface (`Prefix`, `Register`, `WSHandler`) and is plugged into the top-level `api.Container` at startup. v0 is the only version shipping today; future versions will live alongside it under their own prefix without touching the v0 package.

Base path: `/v0`

Related specs: [usecases.md](usecases.md) (the layer this API delegates to), [commands.md](commands.md) (underlying state transitions), [websocket.md](websocket.md) (real-time feed served from the same `/v0` base), [domain.md](domain.md) (aggregate definitions).

---

## 1. Versioning

The current release is **v0**. The `v0` prefix is intentional — it advertises that the surface is unstable and that breaking changes are allowed without bumping a major. Once the API stabilises, a parallel `/v1` package will be added; `/v0` will continue to serve old clients until removed.

`api.Container.New` accepts a variadic list of `api.Version` implementations. Each version owns its routes and its WebSocket handler; the version constructor receives the wired `app.Container` and returns the prefix-scoped REST/WS surface. Adding a new version is a one-line change in the bootstrap and a new sibling package — `v0` is never edited again to add `v1`.

The WebSocket fan-out hub (`api.Hub`) is shared across all versions: each version registers its WS handler with the hub at startup, and the use case layer pushes domain events into the hub which then dispatches to every registered handler. v0 maps domain aggregates to v0 DTOs; v1 will map the same aggregates to v1 DTOs.

---

## 2. Namespace Encoding

Namespaces contain `/` characters that conflict with URL path parsing. To avoid ambiguity, **namespaces are percent-encoded into a single path segment**. The Gin engine is configured with `UseRawPath = true` and `UnescapePathValues = true`, so `%2F` reaches the handler decoded.

| Raw Namespace | Encoded Path Segment |
|---|---|
| `github.com/valve/steamcmd` | `github.com%2Fvalve%2Fsteamcmd` |
| `github.com/valve/steamcmd@v1.0.0` | `github.com%2Fvalve%2Fsteamcmd@v1.0.0` |
| `github.com/char2cs/gaming.quiver/cs2` | `github.com%2Fchar2cs%2Fgaming.quiver%2Fcs2` |

The `{ns}` placeholder in all endpoint definitions below refers to the **encoded** form. A namespace may carry an `@ref` suffix (e.g. `@v1.0.0`, `@main`) — some endpoints require it (`DELETE /arrow/{ns}`), others reject it (`GET /arrow/{ns}/manifest`).

---

## 3. Response Envelope

All JSON responses share a single envelope. The same struct serialises mutation, query, and error responses; only the populated fields differ.

| Field | Type | Mutation | Query | Error |
|---|---|---|---|---|
| `success` | bool | `true` | `true` | `false` |
| `error` | string\|null | omitted | omitted | error message |
| `namespace` | string | resource ns | omitted | resource ns (if known) |
| `code` | string | omitted | omitted | stable name of the error (if it has one) |
| `detail` | object | omitted | omitted | what the error is about (if it says) |
| `data` | any | omitted | result body | omitted |

Examples:

Mutation (write success):

```json
{ "success": true, "namespace": "github.com/valve/steamcmd" }
```

Query (read success):

```json
{ "success": true, "data": [ /* list or object */ ] }
```

Error (any verb):

```json
{ "success": false, "error": "not found", "code": "not_found", "namespace": "github.com/valve/steamcmd" }
```

Two endpoints break the envelope by design and are noted inline in the catalog:

- `GET /health` returns `{"status":"ok"}`, or `{"status":"starting"}` with its reason, with no envelope. On the local socket both also say who started Core.
- `GET /collection/{ns}/manifest` returns the raw cached manifest bytes with `Content-Type: application/json`.

---

## 4. Error Format

`libs.WriteFailure` answers an error a use case returned. `apperrors.Describe` finds its row in one table, in `internal/app/errors/describe.go`, and gives the code, the sentence and the detail. `apierr.FailureOf` adds the HTTP status of that code. Both name a code by its constant in `internal/app/errors/codes.go`. The table is in the app layer because a failed download job carries the same code, sentence and detail. The use case layer returns wrapped sentinels (`errors.Is`-friendly); a sentinel that wraps another one's failure comes first in the table, so a failed service answers `service_failed` whatever made it fail.

Clients read `code`. It never changes once released. `error` is for people and may change.

| Sentinel | HTTP status | `code` | `error` |
|---|---|---|---|
| `ErrNotFound` | 404 | `not_found` | `"not found"` |
| `ErrAlreadyExists` | 409 | `already_exists` | `"already exists"` |
| `ErrStateViolation` | 422 | `state_violation` | what was refused and the state, as `"cannot stop: arrow is ready"` or `"cannot uninstall: github.com/acme/maps@stable is updating"`, or `"state violation"` |
| `ErrMethodNotFound` | 404 | `method_not_found` | `"method not found"` |
| `ErrFetchFailed` | 502 | `fetch_failed` | `"fetch failed"`, `"fetch failed: the repository is too large"` or `"fetch failed: the manifest is too large"` |
| `ErrInvalidNamespace` | 400 | `invalid_namespace` | `"invalid namespace"` |
| `ErrDependentsExist` | 422 | `dependents_exist` | `"other arrows depend on this arrow"` |
| `ErrPlatformNotSupported` | 422 | `platform_not_supported` | `"no target for the current platform"` |
| `ErrMissingVariable` | 422 | `missing_variable` | `"required variable not provided"` |
| `ErrReservedVariable` | 400 | `reserved_variable` | the whole error text, which names the variable, setting or channel |
| `ErrInvalidConfig` | 422 | `invalid_config` | the whole error text, which names the variable, setting or channel |
| `ErrInvalidManifest` | 422 | `invalid_manifest` | `"invalid manifest"` |
| `ErrChannelNotFound` | 400 | `channel_not_found` | the whole error text, which names the variable, setting or channel |
| `deptree.ErrCyclicDependency` | 409 | `cyclic_dependency` | `"cyclic dependency"` |
| `ErrInvalidPairingCode` | 400 | `invalid_pairing_code` | `"invalid or expired pairing code"` |
| `ErrUnauthorized` | 401 | `unauthorized` | `"unauthorized"` |
| `ErrNoSurface` | 503 | `no_surface` | `"arrow has no open surface"` |
| `ErrNoApp` | 422 | `no_app` | `"the arrow installed no app that could be started"` |
| `ErrExecutionSuperseded` | 500 | `execution_superseded` | `"internal error"` |
| `ErrServiceFailed` | 422 | `service_failed` | `"a service of the arrow could not be started"` |
| `ErrPortTaken` | 422 | `port_taken` | names the port, as `"port 25565 is already in use"`, or `"this arrow's earlier opening of port 25565 isn't closed on the router yet"` when nobody else has it |
| `ErrExtensionRemovalFailed` | 422 | `extension_removal_failed` | `"an extension could not be removed"` |
| `ErrDependencyFailed` | in the job | `dependency_failed` | `"a dependency could not be installed"` |
| `ErrExtensionParentMissing` | 422 | `extension_parent_missing` | `"the arrow this extends is not installed"` |
| `ErrExtensionNotAccepted` | 422 | `extension_not_accepted` | `"the arrow this extends does not accept it"` |
| `ErrVersionNeeded` | 422 | `version_needed` | `"other arrows need this version"` |
| `ErrArrowRunning` | 422 | `arrow_running` | `"arrow is running"` |
| `ErrArrowInstalled` | 422 | `arrow_installed` | names what is installed, as `"still installed, uninstall first: github.com/valve/steamcmd@stable"` |
| `ErrMethodRunning` | 422 | `method_running` | `"another method is already running beside the arrow"` |
| `ErrDownloadNotFound` | 404 | `download_not_found` | `"download not found"` |
| `ErrDownloadAlreadyInstalling` | 422 | `download_already_installing` | `"download is already installing"`; when a cancel or a removal is refused because a step of the job still runs, `detail.namespaces` names the arrows whose steps run |
| `ErrDownloadFinished` | 422 | `download_finished` | `"download has already ended"` |
| `ErrDownloadNotFront` | 422 | `download_not_front` | `"download is not at the front of the queue"` |
| `ErrDownloadFailed` | in the job | `download_failed` | `"a file could not be downloaded"` |
| `ErrChecksumMismatch` | in the job | `checksum_mismatch` | `"a file is not the one the manifest names"` |
| `ErrReleaseMoved` | in the job | `release_moved` | `"the version changed while it was downloaded"` |
| `ErrStepFailed` | in the job | `step_failed` | `"a step of the arrow failed"` |
| `ErrInterrupted` | in the job | `interrupted` | `"quiver stopped while the steps ran"` |
| `ErrProgramLeft` | 422, and in the job | `program_left` | names the arrow and the process, as `"a program that the last run of github.com/acme/site@stable left still runs and can't be ended: process 5000"`; `detail` holds `namespace` and `pid` |
| `ErrStateUnreadable` | 500, and in the job | `state_unreadable` | `"the state of this arrow can't be read; remove the arrow and add it again"`; `detail.namespaces` names it |
| `ErrOutputNotFound` | 404 | `output_not_found` | `"method has no output"`, or `"the output of the last run could not be kept: <reason>"` |
| `ErrSearchWordsRequired` | 400 | `search_words_required` | `"searching inside an arrow needs words"` |
| `vault.ErrFoldersUnreadable` | 500 | `folders_unreadable` | `"the list of arrow folders can't be read"` |
| `ErrWorkDirUnavailable` | 500 | `work_dir_unavailable` | `"the folder of the arrow can't be used"` |
| `vault.ErrWorkDirTaken` | 409 | `work_dir_taken` | `"that version already has a folder with files of its own"` |
| anything else | 500 | `internal` | `"internal error"` |

"In the job" means the code is in a download job's `failure` and not in an answer. They have no HTTP status of their own, so they would be 500.

<<<<<<< HEAD
`detail` is present when the error says what it is about: any error with a `Detail()` method fills it. `dependents_exist` has `{"namespaces": [...]}`, the arrows that need this one ([usecases.md §2.4](usecases.md)). `folders_unreadable` has `{"path": …, "backup": …}`, the list that can't be read and its copy: one of them has to be put back, and neither may be deleted ([vault.md](vault.md) §7.2). Stop is the one action that still works then.
=======
`detail` is present when the error says what it is about: any error with a `Detail()` method fills it. `dependents_exist` has `{"namespaces": [...]}`, the arrows that need this one. `arrow_installed` has the same, with the arrows to uninstall first. `extension_not_accepted` has `{"namespaces": [...], "problems": [{"rule", "method", "step", "text"}]}`: the extension, and every reason the arrow it extends has against it ([manifests/v0/arrow.md §3.5](manifests/v0/arrow.md)). Adding an extension takes the newest of its last 10 releases that fits, when its namespace names a channel or a constraint or nothing. Adding one without such a release answers it, and so does an update to a version that no longer fits; the row then keeps the manifest it has.
>>>>>>> 0bde1c23

A 5xx is logged with its whole chain, because the answer holds only a constant sentence. `no_surface` is a 503 but its chain isn't logged: an arrow without an open window is an expected state. The request log (§5) still has its line for every request. A 4xx already tells the caller what was wrong and isn't logged.

A request the handler refuses by itself, such as a malformed body, is answered with `libs.WriteErr` and has no `code`. Neither has the 404 of a route that doesn't exist, which is how a client tells an older Core from a missing arrow. A missing or malformed bearer token does have one: `unauthorized`, like a token Core doesn't know, with a sentence of its own.

The provider and manifold layers have sentinels of their own. The arrow repository turns them into app-layer ones where it resolves a manifest, so a repository without a manifest answers `not_found`, an invalid one `invalid_manifest`, and a remote that can't be read `fetch_failed`. Where a row's next version is resolved, an unknown failure is `fetch_failed` too, because reading a manifest is a request to a remote.

Validation endpoints (`POST /arrow/{ns}/manifest/validate`, `POST /collection/{ns}/manifest/validate`) are special: when the manifest is structurally parseable but fails rule validation, the response is **422** with the **query envelope** (`success: false`, `data: ValidationResult`) — not the error envelope. Callers read `data.errors[]` for the field-level rule failures.

The `apierr` package additionally exposes constructors for the full 4xx/5xx range (`apierr.NotFound`, `apierr.Conflict`, etc.) used by handlers that want to throw a specific code without going through the sentinel-mapper.

---

## 5. Middleware

`api.Container` installs three middlewares on the root engine, applied in order to every request:

| Middleware | Purpose |
|---|---|
| `RequestLogger` | Wraps the handler chain, logs method/path/status/latency/client IP at info (2xx/3xx), warn (4xx), or error (5xx). Emits structured slog records with `type=http_request`. |
| `RequestTimer` | Stashes `time.Now()` in the gin context under `request_start_time` for downstream consumers (currently informational). |
| `RequestRecovery` | Catches panics, logs them with `type=panic_recovery`, and aborts with 500. `http.ErrAbortHandler` is re-panicked so net/http drops the connection: a proxied body cut off mid-copy (an arrow dying mid-response under `/v0/ui`) reaches the client as a transport error, never as a complete-looking truncated body. |

A shared `middleware.Upgrader` (gorilla/websocket) is exposed for WS handlers; in v0 it accepts all origins (no auth).

WebSocket routing piggybacks on REST endpoints via `ws.Dispatch`: REST handlers and WS handlers register on the **same path**, and a wrapper checks the `Upgrade: websocket` header to route the request. This applies to `GET /arrow`, `GET /arrow/{ns}`, `GET /collection`, `GET /collection/{ns}`, `GET /runtime`, and `GET /runtime/{ns}` — see the catalog below for which methods support WS upgrade.

---

## 6. Endpoint Catalog

The v0 surface mounts four resources under `/v0`: **arrow**, **collection**, **runtime**, and **health**. Lifecycle method invocation lives under `/runtime`, **not** under `/arrow/{ns}/{method}` — that path no longer exists.

### 6.1 Arrow

The Arrow resource manages catalog entries: registration, version checks, manifest seeding, and validation. Every `{ns}` is a catalog identity `namespace@selector` — the selector (a channel, constraint, pinned ref or commit) is never changed by an update, so the path stays valid across updates; only a switch gives the arrow a new one. A refless `{ns}` reaches the preferred catalogued row. See [manifests/v0/versioning.md](manifests/v0/versioning.md). Lifecycle methods (`install`, `execute`, `stop`, `uninstall`, custom methods) belong to the Runtime resource (§6.3).

| Method | Path | Summary | Async? |
|---|---|---|---|
| POST | `/arrow/{ns}` | Register an arrow from an existing manifest in the registry | Sync |
| PATCH | `/arrow/{ns}` | Re-check the selector; advance a row nothing is installed from | Sync |
| DELETE | `/arrow/{ns}` | Deregister an arrow | Sync |
| GET | `/arrow` | List registered arrows (or upgrade to WS for live updates) | Sync |
| GET | `/arrow/{ns}` | Get full detail for a single arrow (or upgrade to WS) | Sync |
| GET | `/arrow/{ns}/manifest` | Get the manifest as its author wrote it | Sync |
| GET | `/arrow/{ns}/readme` | Get the manifest's prose | Sync |
<<<<<<< HEAD
| GET | `/arrow/{ns}/dependents` | List the arrows an uninstall or a removal of this version would be refused for | Sync |
=======
| GET | `/arrow/{ns}/dependents` | List arrows that depend on this one: on this selector when `{ns}` has one, on any otherwise | Sync |
>>>>>>> 0bde1c23
| GET | `/arrow/{ns}/dependencies` | Get the resolved dependency plan | Sync |
| GET | `/arrow/{ns}/channels` | List the channels the repository publishes | Sync |
| GET | `/arrow/{ns}/usage` | Measure the arrow's folder now | Sync |
| POST | `/arrow/{ns}/manifest` | Adopt a raw manifest as a pin of `{ns}`'s own ref | Sync |
| POST | `/arrow/{ns}/adopt` | Register `{ns}` as already installed at a declared ref | Sync |
| POST | `/arrow/{ns}/switch` | Make the arrow follow another selector, keeping its data | **Async** |
| POST | `/arrow/{ns}/manifest/validate` | Validate a raw YAML manifest without writing it | Sync |

#### POST /arrow/{ns} — Register

Registers the arrow identified by `{ns}`. The ref after `@` is the selector the row follows, classified once against the repository's refs and stored; a refless `{ns}` is registered under the repository's default channel (`stable` when it has stable releases). The manifest is fetched at the commit the selector points at. No request body. Returns **201 Created** with the mutation envelope on success. Re-registering is idempotent and returns 201: an existing row is left as it is, and one that exists only as a dependency is promoted to user-installed. Errors: 400 (invalid namespace, or a selector that names no channel, ref, glob or commit), 404 (manifest or default channel not found), 409 (a concurrent registration of the same identity won the race), 502 (fetch failed), 500. When Fletcher could not synthesize a manifest for a repository without an `ARROW.md`, the 404 is the same as for any missing manifest; the not-fletchable reason (`host_unsupported`, `no_release_assets`, `no_usable_asset`, `no_digest`, `low_confidence`) stays in the wrapped error chain and never reaches the response.

#### PATCH /arrow/{ns} — Update

Re-checks the row's selector against a live ref snapshot and records what is ahead as `available`. No request body. What happens next depends on the row:

| Row | Effect | `data` |
|---|---|---|
| Current | Nothing | Empty result, no `available` |
| Installed | Stays where it is — only `POST /runtime/{ns}/update` runs update steps | `available: {ref, commit}` |
| Not installed | Advanced in place to `available` at once | `added_deps`, `removed_from_manifest`, `constrained_deps` |

Returns **200 OK** with the mutation-result envelope (`UpdateResultDTO` under `data`: `added_deps`, `removed_from_manifest`, `safe_to_uninstall`, `constrained_deps`, and `available` when set). Errors: 400 (invalid namespace), 404 (not found, or the selector no longer resolves), 422 (state violation), 502 (fetch failed), 500.

#### DELETE /arrow/{ns} — Remove

<<<<<<< HEAD
Deregisters one catalog row, addressed by its identity (`namespace@selector`) or by the bare namespace, which reaches the preferred catalogued row. The use case layer rejects the call if the runtime is active or if another arrow needs this version of it. An arrow whose state can't be read (`state_unreadable`) can be removed, and added again, also when other arrows need it; they get it back with their next install. Returns **200 OK** on success. Errors: 404 (not found), 422 (`state_violation`, dependents exist, or `download_already_installing`; §6.8 says when), 500 (`folders_unreadable` or `work_dir_unavailable` when the removal of its folder can't be written down: the row stays).

#### GET /arrow/{ns}/dependents — Who needs it

The arrows an uninstall or a removal of this version would be refused for now, by the same rule as the refusal ([usecases.md §2.4](usecases.md)): who names this version, and who keeps it for its files. An arrow that names the repository without a version is listed only while no other version is installed. The list is empty when nothing keeps it. A bare `{ns}` reaches the preferred catalogued row. Errors: 404 (not in the catalog), 500.
=======
Deregisters one catalog row, addressed by its identity (`namespace@selector`) or by the bare namespace, which reaches the preferred catalogued row. With the last version of an arrow in the library, every row that extends it goes too (`extends.arrow`), whether it was ever installed or only added. While another version of the arrow stays in the library, no extension goes. A job of any row that goes and is still `queued` or `downloading` is cancelled. An arrow whose state can't be read (`state_unreadable`) can be removed, and added again, also when other arrows need it; they get it back with their next install. An extension whose state can't be read is removed by itself first. Returns **200 OK** on success.

The call never replaces an uninstall, so it is refused while something would be left behind:

| Answer | When |
|---|---|
| `state_violation` | The arrow runs, or the steps of an install or an update run |
| `arrow_installed` | The arrow is installed, or an extension of it is or is being installed. `detail.namespaces` names what has to be uninstalled first |
| `method_running` | A method of the arrow still runs beside it |
| `program_left` | A program that the last run of the arrow, or of an extension of it, left behind is still there. `detail` has its arrow and a process of it |
| `dependents_exist` | Other arrows depend on it, or on an extension that would go with it |
| `download_already_installing` | §6.8 says when |

An arrow whose last run is an uninstall that didn't end well can be removed although it is `ready` or `outdated`: that is the way out when its uninstall always fails.

Errors: 404 (not found), 422 (as above), 500.
>>>>>>> 0bde1c23

#### GET /arrow — List

Returns all registered arrows, grouped by bare namespace. Optional query parameter `user_installed=true|false` filters to user-installed (or non-user-installed) entries. Each item carries one entry per catalog row (`versions[]`) — the same repository can be registered under several selectors. An installed extension also has `parent`, the row it is installed in with its version.

If the request carries `Upgrade: websocket`, the connection is upgraded and the client receives Arrow DTO pushes on catalog changes — see [websocket.md](websocket.md). The WS stream's `user_installed` filter defaults to `true` when unspecified (the REST endpoint has no such default).

Response shape (query envelope, `data` is a list):

```json
{
  "success": true,
  "data": [
    {
      "namespace": "github.com/valve/steamcmd",
      "name": "SteamCMD",
      "description": "...",
      "tags": ["utility"],
      "versions": [
        { "ref": "stable", "resolved_ref": "v1.0.0", "state": "ready", "installed_at": "2026-04-11T15:33:00Z", "last_used_at": "2026-08-01T09:30:00Z", "startable": true }
      ],
      "startable": true
    }
  ]
}
```

`ref` is the selector the row is filed under and is always set. `resolved_ref` is the ref the row resolved to — the version, since an arrow manifest declares none of its own — and is empty only for a row that never resolved one. Whether anything is on disk is `installed_at`'s to say: it is omitted until a successful `_install` stamps it, and again after an `_uninstall`. `last_used_at` is stamped when a successful `_execute` run completes, and is omitted while the row has never been run. See [manifests/v0/versioning.md](manifests/v0/versioning.md).

`startable` is always present: `true` when the arrow has an `execute` with steps for the machine the daemon runs on, `false` when it has none, isn't made for that machine, or can only be started through a desktop app that its install didn't place. While it isn't known whether an app was placed it is `true`. It is the rule `POST /runtime/{ns}/execute` itself refuses by (`method_not_found`, `platform_not_supported`, `no_app`), before anything runs, and it says nothing about `state`: an arrow that isn't installed yet can be `startable`. Each entry of `versions` carries its own. The one beside `name` speaks for the first entry, as `name`, `media` and `compatible_os` do. The `upserted` messages of the stream carry it too, for the row they name.

#### GET /arrow/{ns}/usage — Disk usage

Counts the arrow's own folder now and answers with `{bytes, files, measured_at}`. Its dependencies and extensions have their own numbers, and what the app wrote elsewhere isn't counted. A link counts as itself. On macOS an arrow that offers a desktop app has it moved to Applications, so its folder is nearly empty and the number is small.

Asking stores nothing. `usage` on the detail changes after an install or an update that ended well, and a client shows it until this answer arrives. Two requests for the same arrow at once share one walk of the folder, and the walk stops when the last client that waits for it leaves. Errors: 400 (invalid namespace), 404 (not in the library), 422 (`state_violation`: nothing is installed), 500.

#### GET /arrow/{ns} — Detail

Returns full detail for a single arrow including current state, the active run (if any), and the most recent completed return. Supports WS upgrade — same dispatch as `GET /arrow`.

The DTO (`ArrowDetailDTO`) carries: `namespace`, `name`, `description`, `license`, `state`, `tags`, `installed_at` (omitted while the arrow is not on disk), `last_used_at` (omitted while the arrow has never been run), `user_installed`, `selector_kind` (`pin`, `channel`, `constraint` or `commit`), `resolved_ref`, `installed_commit`, `available` (`{ref, commit}`, omitted when current), `outdated` (true exactly when `available` is set), `origin`, `inference` (omitted unless inferred), `stars` (omitted while unknown), `extends` and `extension_type` (on an extension only), `accepts` (on an arrow that takes extensions only, §6.4), `usage` (`{bytes, files, measured_at}`, omitted until it is measured once and while nothing is installed), `parent` (only on an installed extension: the row it is installed in with its version, e.g. `github.com/char2cs/crowbar@stable`), `active_run` (nullable), `last_return` (nullable), `methods`. `active_run` and `last_return` each contain a method name, variables map, and step list. `last_return` additionally carries an `outcome` (`success` | `failed` | `cancelled`) and the `execution_id` of the run it ended, and `job_id`, the download job that run belonged to (also on a dependency the job installed), which is left out for a run without a job; `active_run` carries a `pid` for service-style executions.

**Methods.** `methods` is what the arrow can do on this computer, in the order to show it: `install`, `update`, `execute`, `stop` and `uninstall` as far as it has them, then its custom methods in the manifest's order. `execute` is there exactly when the arrow is `startable`; `stop` doesn't depend on that. It is `[]` when there is nothing to run here, never null.

| Field | Meaning |
|---|---|
| `name` | What to put in `POST /runtime/{ns}/{method}` |
| `kind` | `lifecycle` or `custom` |
| `available_in` | States a custom method can run in. Omitted when the manifest names none, and for lifecycle methods. |
| `consent.required` | Whether to ask the person before running it |
| `consent.permissions` | What for: `type` (`internet`), `arrow` (whose ports) and `ports` (their names). `[]` when nothing is asked. |

`execute` also names the ports of the services that start with the arrow, each with its own `arrow`. A client that meets a `type` it doesn't know still asks. With `netbridge.enabled` off nothing opens, so nothing is required.

**Names without an underscore.** Runs are stored with the reserved names `_install`, `_update`, `_execute`, `_stop` and `_uninstall`, and `active_run.method` and `last_return.method` keep showing them. In `methods` a client sees them without the underscore, with `kind` telling them from a custom method. The translation happens in one place, `internal/api/v0/dto/method`; nothing below the API knows the other spelling. A custom method keeps its name as the author wrote it.

**Origin and inference.** `origin` is `declared` (the repository ships an `ARROW.md` / `arrow.yaml`) or `inferred` (Fletcher synthesized the manifest). An inferred arrow also carries `inference`:

| Field | Meaning |
|---|---|
| `generator` | Heuristics that produced the manifest, e.g. `fletcher/1` |
| `confidence` | `high` \| `medium` \| `low` |
| `warnings` | Omitted when empty; any of `assumed_arch`, `emulated`, `windows_exe_unverified`, `name_mismatch`, `unpinned_rolling_tag` |
| `platforms` | By `os/arch`: the `confidence` on that platform and its own `warnings`, always a list. Omitted for a manifest made before platforms were kept apart |
| `general_warnings` | The warnings that belong to the whole arrow (`name_mismatch`, `unpinned_rolling_tag`), omitted when empty |

The arrow list items (`GET /arrow`) carry `origin` (always present) and `confidence` (omitted unless the arrow is inferred); discovery search results carry both, each omitted when empty. All of them also carry `host_confidence`, the level on the machine the daemon runs on, omitted when it isn't known, so a card and the arrow's page say the same. Search results from the vault lane (arrows Quiver has cached but not catalogued) report them too: the vault index stores the generator name and both levels.

**Expose results.** Exposure is reported as ordinary steps of the run. An `_install` or `_update` of an arrow that declares `expose` entries ends with one step of type `expose` per entry (title `Expose <kind> <name>`): `completed` when the entry was placed; `completed` with a `note` (for example `nothing exposed: no executable found`) and no `error` when an `auto` entry resolved to nothing — expected when a manifest declares both a `cli` and a `desktop` `auto` entry and the archive holds only one; `failed`, with the reason in `error`, when Quiver declined it — for example a name owned by another arrow or by the user. A failed `expose` step never fails the run. An `_uninstall` of such an arrow starts with one step of type `unexpose` (`Remove exposed entries`).

An uncatalogued namespace resolves live, the way an add would, and reports state `absent` and the `selector_kind` an add would record (best-effort: a remote whose refs cannot be listed leaves it `pin`). Reading a catalogued row whose last version check is older than `arrows.version_check_ttl` launches a new check in the background; the response does not wait for it. Errors: 404 (not found), 422, 502 (fetch failed), 500.

#### GET /arrow/{ns}/manifest — Get Resolved Manifest

Returns the resolved manifest (post-fetch, post-parse) for the arrow at `{ns}`. The DTO (`ArrowManifestDTO`) carries `namespace`, `name`, `description`, `tags`, `variables`, `targets`, and under `manifest` the manifest as its author wrote it: `{metadata, variables, netbridge, targets, readme}`. Row state (selector, resolved and available refs, install and use stamps) is never here; it belongs to the detail. Errors: 404 (not found), 422, 502 (fetch failed), 500.

#### GET /arrow/{ns}/channels — Channels

Lists the channels the repository publishes, for picking a selector at install time: `{channels: [{name, kind, latest, count, members}]}`. `kind` is `ordered` (tags the classifier sorted into a named channel such as `stable` or `beta`, `members` highest first) or `pointer` (a tag the classifier could not place — a rolling tag such as `nightly` — or, only for a repository with no tags at all, the default branch). The order is the one a refless add picks its default channel from: `stable` first, then other ordered channels, then pointers. Errors: 404, 502, 500.

#### POST /arrow/{ns}/manifest — Seed

Accepts a raw manifest in the request body and adopts it as a **pin of `{ns}`'s own ref**: a new user-installed row when the identity is absent, a manifest replacement when it exists. `{ns}` must carry a ref. Used to register an arrow from a local manifest file. `Content-Type: application/x-yaml` is expected but not enforced — the body is read raw via `io.ReadAll`. Returns **201 Created** with the mutation envelope. Errors: 400 (failed to read body, or a namespace without a ref or with an empty ref component), 409 (a concurrent registration of the same identity won the race), 422 (invalid manifest), 500.

#### POST /arrow/{ns}/adopt — Adopt installed

Registers `{ns}` under the identity `POST /arrow/{ns}` would file it under (the ref after `@` is the selector; a refless `{ns}` follows the repository's default channel), but as **already installed at `resolved_ref`** rather than at what the selector points at now. For a client that installed itself and announces the build it runs (Quiver Desktop's own arrow): the next version check then offers the update that build actually needs. Body: `{"resolved_ref": "<ref>"}` (JSON; unknown fields are ignored).

`resolved_ref` is checked against a live ref snapshot. It must be a tag or branch the repository holds (else 404) and one the selector could resolve to (else 400): a member of the channel (a pointer channel, or the default-branch fallback, admits only its own ref), a tag the constraint's glob matches, the pin's own ref, or — for a commit selector — the selector itself or a ref at a commit it prefixes. The manifest is fetched at that ref's commit and written through the same adoption `quiver.core` uses for itself ([versioning.md §10](manifests/v0/versioning.md)): a new user-installed row, an in-place advance when the row stands elsewhere (the identity never changes), or nothing when it is already there. `/adopt` declares the catalog state only and leaves the runtime untouched: a client that also needs the arrow's installed state detected (the `preinstalled:` probe) must `POST /arrow/{ns}` first and then call `/adopt` — the order the tests cover. Returns **201 Created** with the mutation envelope, including when nothing changed. Errors: 400 (invalid namespace, a body that is not JSON, a missing `resolved_ref`, or a ref the selector could never resolve to), 404 (repository or ref not found), 409 (a concurrent registration of the same identity won the race, as for `POST /arrow/{ns}`), 422 (invalid manifest at the ref), 502 (fetch failed), 500.

#### POST /arrow/{ns}/switch — Switch to another version

Body: `{"selector": "nightly", "variables": {"PORT": "8080"}}`. `selector` is what the arrow follows from now on: a channel, a constraint, a tag, a branch or a commit of the same repository. `variables` are values for the new version, as for an update, and may be left out.

| The arrow is | Answer |
|---|---|
| Installed | **202** with `data.job_id`. The switch is a job of the download queue (§6.8). Asking for the same switch again before the job ends answers with the same id |
| Only in the library | **200**. It has its new name already, and there is no job. `namespace` is the row that was made: a short commit is written out, one in capitals is in small letters |

When the job is done the arrow is `{ns}` with the new selector, and the old name is gone. On `/v0/arrow` the new row's message has `replaces` with the old name ([websocket.md](websocket.md)). What happens in which order is in [usecases.md §8.2](usecases.md).

| Status | Code | When |
|---|---|---|
| 400 | `invalid_namespace` | `selector` is empty or names nothing the repository has. A body that isn't JSON or has no `selector`, and a reserved variable, are 400 too |
| 404 | `not_found` | The arrow isn't in the library, or the version it would go to can't be found |
| 409 | `already_exists` | The new name is in the library already |
| 422 | `arrow_running`, `method_running` | It runs, or a method runs beside it |
| 422 | `state_violation` | It is busy, or another job of it waits, also one that was put in the queue at the same moment |
| 422 | `version_needed` | Another arrow names this version, or keeps it for its files. `detail.namespaces` says who |
| 422 | what an update is refused for | A missing value, a port that is taken, no target for this platform |
| 502 | `fetch_failed` | The repository can't be read |
| 409 | `work_dir_taken` | The new version already has a folder with files of its own. Usually found by the job |

Quiver's own arrow follows a channel only (400 `channel_not_found` otherwise). Its switch writes `arrows.self_update_channel`, moves the row at once and answers with the job of an **update**, or 200 when nothing is ahead ([versioning.md §10.2](manifests/v0/versioning.md)).

Every rule is asked again when the job's turn comes. What refuses it then is the job's `failure`, and nothing was changed. While the steps run and the arrow is moved, every other request for the old or the new name answers `state_violation`. When the person has the arrow's app open once the steps have ended, the job stays `installing` and moves nothing. The old name is free meanwhile, so the app can be stopped, and the switch goes on by itself when it has ended.

#### POST /arrow/{ns}/manifest/validate — Validate

Parses and rule-validates a raw YAML manifest **without writing** to the registry. The body is the raw manifest (YAML or whatever the manifold parser accepts). Returns the query envelope (`success: true`/`false` matching `data.valid`) with a `ValidationResult`:

- `valid` (bool) — whether the manifest passed
- `errors[]` — field-level rule violations (`field`, `rule`, `message`); omitted when valid
- `supported_platforms[]` / `unsupported_platforms[]` — OS strings derived from the manifest's targets

Status code: **200 OK** if `valid`, **422 Unprocessable Entity** if not. The 422 response is unusual — it carries the **query envelope**, not the error envelope, because the validation result is itself useful payload.

### 6.2 Collection

The Collection resource (formerly named "Quiver" in earlier specs — renamed in PR #168) manages remote arrow catalogs that users can follow. Following a collection warms the manifest cache of all of its arrows but does not add them to the catalog (the user's library); an arrow enters the catalog only when the user adds or installs it. Internally the route group is registered under a package aliased as `quivers`, but the URL prefix and the public spec name are both `collection`.

| Method | Path | Summary | Async? |
|---|---|---|---|
| POST | `/collection/{ns}/follow` | Follow a collection and cache its arrows | Sync |
| DELETE | `/collection/{ns}/follow` | Unfollow a collection | Sync |
| GET | `/collection` | List collections (or upgrade to WS) | Sync |
| GET | `/collection/{ns}` | Get a collection's full detail (or upgrade to WS) | Sync |
| GET | `/collection/{ns}/manifest` | Get the raw cached collection manifest | Sync |
| POST | `/collection/{ns}/manifest` | Seed a raw collection manifest into the registry | Sync |
| POST | `/collection/{ns}/manifest/validate` | Validate a raw collection manifest | Sync |

#### POST /collection/{ns}/follow — Follow

Follows the collection identified by `{ns}`. The use case layer fetches the collection manifest, then iterates its arrow list — each arrow's manifest is resolved into the vault cache; none is written to the arrow catalog. Per-arrow failures are recorded in the collection's `failed_arrows` list (visible in the detail response) but do not abort the follow operation. `Content-Type` is unused — no request body. Returns **201 Created**. Errors: 404 (collection manifest not found), 409 (already followed), 500.

#### DELETE /collection/{ns}/follow — Unfollow

Stops following the collection; only the follow relationship is removed. Returns **200 OK**. Errors: 404 (not followed), 500.

#### GET /collection — List

Returns the merged list of followed collections plus cached-but-unfollowed collections. Query parameter `followed=true|false` filters the result: `true` returns followed only; `false` returns unfollowed cached only; omitted returns both. Each item carries `namespace`, `name`, `description`, `tags`, `arrow_count`, and a `followed` boolean. Supports WS upgrade.

#### GET /collection/{ns} — Detail

Returns full detail for one collection. The DTO (`CollectionDetailDTO`) includes: `namespace`, `name`, `description`, `url`, `maintainers[]`, `tags[]`, `media` (icon/banner URLs), `arrows[]` (each with its `namespace`, `resolved` flag, and on resolved entries, `name`/`description`), and `followed`. Arrows that failed to resolve during the last follow attempt have `resolved: false` and no further metadata beyond their namespace. Neither the collection nor an entry carries a `version` — the ref is the `@ref` on the `namespace` beside it. Supports WS upgrade. Errors: 404 (not found), 500.

#### GET /collection/{ns}/manifest — Get Manifest (raw)

Returns the cached collection manifest as raw bytes with `Content-Type: application/json`. **This endpoint bypasses the standard envelope** — the response body is the manifest itself. Errors: 404, 500 (these still use the error envelope).

#### POST /collection/{ns}/manifest — Seed

Accepts a raw collection manifest body (YAML or `COLLECTION.md`) and stores it in the vault for the given namespace. Returns **201 Created**. Errors: 400 (failed to read body), 422 (invalid manifest), 500.

#### POST /collection/{ns}/manifest/validate — Validate

Validates a raw collection manifest. Same response convention as the arrow manifest validator: query envelope, **200 OK** when valid, **422** when invalid. The `ValidationResult` shape matches arrow validation but `supported_platforms`/`unsupported_platforms` are empty (collections have no OS targeting).

### 6.3 Runtime

The Runtime resource invokes lifecycle methods on installed arrows and streams execution progress over WebSocket. Lifecycle methods are **always asynchronous** at the HTTP layer.

| Method | Path | Summary | Async? |
|---|---|---|---|
| POST | `/runtime/{ns}/{method}` | Trigger a lifecycle method on an arrow | Async (202; 200 for an idempotent no-op) |
| GET | `/runtime` | Runtime of every arrow; with an upgrade, its events | Sync (or WS) |
| GET | `/runtime/{ns}` | Runtime of one arrow; with an upgrade, its events | Sync (or WS) |
| GET | `/runtime/{ns}/output` | What a method printed; with an upgrade, followed live | Sync (or WS) |

#### POST /runtime/{ns}/{method} — Execute

Triggers a lifecycle method. The optional JSON body is `{"variables": {"KEY": "value", ...}}` — if no body or invalid JSON, variables default to empty. The handler dispatches to the use case layer based on the method name:

| `{method}` | Use case call |
|---|---|
<<<<<<< HEAD
| `install` / `_install` | `Install(ns, vars)` — puts an install job in the download queue; its dependencies are part of it |
| `uninstall` / `_uninstall` | `Uninstall(ns, vars)` — reverse-deps check (`dependents_exist` when another arrow needs this one) + cascade cleanup |
=======
| `install` | `Install(ns, vars)` — puts an install job in the download queue; its dependencies are part of it |
| `uninstall` | `Uninstall(ns, vars)` — reverse-deps check, the extensions of the arrow one after another, then the arrow, + cascade cleanup. The answer comes when the arrow itself begins to uninstall, which can take as long as its extensions take. If the client leaves, the work goes on |
>>>>>>> 0bde1c23
| `execute` | `Execute(ns, MethodExecute, vars)` — start the services it names, then run the manifest's `_execute` |
| `stop` / `_stop` | `Stop(ns)` — ask the arrow's program to quit; ignores body variables. `data` is `{"steps_skipped": bool}`: true when the arrow has stop steps and they couldn't be run, because its folder can't be used and nothing about it was recorded; the program is asked to quit all the same ([vault.md §7](vault.md)). `data` is `null` when the runtime can't be read back; the stop was accepted. If the program goes on, the arrow is `running` again and `last_return` is a failed `_stop` with the reason on its last step |
| `update` / `_update` | `Update(ns, vars)` — re-resolve the selector and put an update job in the download queue. A platform the target has no manifest for, a missing value or a port number that can't be had is refused at once. The app keeps running while its files download; then the job checks the same once more, stops the app, stages the target manifest, syncs dependency changes, runs the target's `update` steps, and advances the row only if the target is unmoved when they succeed. A row with nothing ahead gets no job and the response is **200**. A row whose previous update has not settled (`settling: true`) is refused with **422** (state violation), and so is one with a method running beside it (`method_running`). The only route that runs update steps; see [manifests/v0/versioning.md §8](manifests/v0/versioning.md) |
| anything else | `Execute(ns, method, vars)` — custom user-defined method. On a running arrow it runs beside it, one at a time; a second one is refused with **422** `method_running` |

Returns **202 Accepted** with the mutation envelope as soon as the use case layer accepts the command. For `install` and `update`, `data.job_id` names the job in the download queue (§6.8); asking again while the job isn't finished answers 202 with the same job. The first runtime event of such a job comes after its download, and a failure of the download is only on the job. The exceptions are idempotent no-ops, answered **200** with the same envelope and followed by no runtime event: `install` of an arrow that is already installed, and `update` of an arrow with nothing newer. Progress is streamed via the `/runtime` WS endpoints. Errors: 404 (arrow not found, method not found), 422 (`state_violation`, missing required variable, no platform target, dependents block uninstall, `download_already_installing`; §6.8 says which of the two an uninstall gets, `service_failed`: a service of the arrow could not be started, so the arrow wasn't either; `detail.namespaces` names it, or `port_taken`: a port number in `variables` that another arrow holds or on which a program listens, or the number the arrow already has when another program listens on it now while the arrow is idle; `detail` is `{"name": "GAME_PORT", "port": 25565}` and nothing was started. A value for a port that is no port number is `invalid_config`; for extensions `extension_parent_missing`, `extension_not_accepted` or `extension_removal_failed`, see below), 409 (already running, cyclic dependency, or another identity's workdir occupies this identity's path (a directory an earlier layout created under a spelling that differs only by case): remove that identity first — no step runs, and removing the arrow still succeeds), 502 (fetch failed during install), 500.

**Extensions.** A refusal that comes up after the job was queued is the job's `failure`, with the same code and `detail`.

| `code` | When | `detail` |
|---|---|---|
| `extension_parent_missing` | Install, update, start or a custom method of an extension, and the arrow it extends isn't installed | `namespaces`: that arrow, without a version |
| `extension_not_accepted` | The same methods, and the arrow it extends doesn't accept it. Also an update of an arrow that would strand an installed extension | `namespaces`: the extensions; `problems` as in §4 |
| `extension_removal_failed` | Uninstall of an arrow, and an extension of it couldn't be stopped or uninstalled, or the arrow couldn't go after an extension was gone. The arrow is still installed | `namespaces`: that extension, or the arrow itself when it was refused after an extension was gone; `removed`: those that are gone; `message`: why |

Stop and uninstall of an extension are never refused with these, and every step runs. When a command names a version, a namespace, a value of a dependency or a folder that holds a character a shell reads, or a name Quiver knows that has no value, the program gets the name as it is written there, such as `${REF}`.

#### GET /runtime, GET /runtime/{ns} — Runtime, or its events

A plain `GET` answers the runtime as it is now. With `Upgrade: websocket` the same path pushes `ArrowRuntimeDTO` for matching events. The namespace path acts as a **glob filter** — `*` and `?` patterns are honoured by `ws.GlobMatch`. The DTO carries `namespace`, `state`, `active_run` and `last_return`, and for a method beside the arrow `side_run` and `last_side_return`. The plain answer adds `settling: true` for a row whose update has not committed yet ([manifests/v0/versioning.md §8](manifests/v0/versioning.md)). `settling` is a REST-only field: WebSocket events never carry it, so an idle decision (such as the CLI stopping a daemon it booted) must use the REST runtime read. See [websocket.md](websocket.md) for connection semantics, ping/pong, and DTO field details.

#### GET /runtime/{ns}/output — What a method printed

| Query | Default | Meaning |
|---|---|---|
| `method` | `execute` | The method, as in `POST /runtime/{ns}/{method}`. The answer names it the same way |
| `tail` | 200 | Lines from the end, 5,000 at most. Anything that isn't a number, and a number below zero, counts as the default |

Answers `{method, execution_id, text, truncated, running}`: the text of the method's newest run, normal and error output together. `truncated` is true when something was printed before the text. `running` says whether that run still goes on, and always agrees with the stream: it is true exactly as long as `ended` hasn't come. So it is also true for a program that goes on after a stop that failed. A method that was never run answers 404 `output_not_found`. So does one whose last run couldn't keep its output, because the disk is full for example, and `error` then says why; the run before it isn't shown in its place. An app that was opened outside Quiver has no output of its own, so the last run Quiver started is answered.

With `Upgrade: websocket` the output is followed: see [websocket.md §3.5](websocket.md#35-output-channel--v0runtimenamespaceoutput).

### 6.3.1 UI

Registered from `internal/api/v0/endpoints/ui/routes.go`. Serves the interface an arrow opened with the `ui` node of a `run` step ([surface.md](surface.md)).

| Method | Path | Summary |
|---|---|---|
| ANY | `/ui/{ns}/*path` | Proxy the arrow's open surface |

Behind the same bearer gate as the rest of `/v0`: enforced when the daemon is bound to `tcp://`, a no-op on `unix://`. No extra TCP listener exists for the interface; it rides the daemon's own. Any method is accepted. The `/v0/ui/{ns}` prefix is stripped before the request reaches the surface and the query string is forwarded as net/http sanitises it (parameters it cannot parse, such as ones containing a semicolon, are dropped). WebSocket upgrades ride the same route. `Authorization` and `Cookie` headers are removed before the request reaches the arrow. `{ns}` is resolved through the runtime (`GetRuntime`), so a refless namespace reaches the preferred row like the other routes. A `static` surface answers only `GET` and `HEAD` (405 otherwise).

| Status | When |
|---|---|
| (the arrow's own) | Surface open and answering |
| 404 | Unknown arrow |
| 502 | The arrow's socket does not answer (`arrow surface unavailable`) |
| 503 | The arrow has no open surface (no run opened one, or the run that did has exited) |
| 500 | Any other failure opening the surface |

### 6.4 Search

Registered from `internal/api/v0/endpoints/search/routes.go`.

| Method | Path | Summary |
|---|---|---|
| GET | `/search?q=&limit=&os=&extends=&type=` | Offline search over the catalog and the vault index ("Lane A") |
| POST | `/search/discover` | Start a network discovery pass; **202** with a job id |
| GET | `/search/discover/{job}` | Job summary; with `Upgrade: websocket`, the result stream ([websocket.md § 3.4](websocket.md)) |

**Matching (Lane A, vault lane).** The query is split on whitespace. A vault row matches when every token appears, case-insensitively, as a substring of the arrow's namespace (so the owner and repository name count), name, description, or one of its tags. Trigram FTS only ranks the matches (name above tags above description, then stars); rows it cannot score rank after those it can. This is why a one- or two-character query, a multi-word query, or an arrow whose only match is its repository name is found, and why an arrow a discovery pass indexed is found again by the query that discovered it. The catalog lane still uses a single trigram phrase over name, description and tags.

**Limit.** `limit` (default 25, cap 100) counts arrows, not refs: the vault lane keeps every ref of the best-ranked bare namespaces, and the merged answer is cut to `limit` only after ranking and grouping.

**OS filter.** `os` selects arrows whose compiled targets include that platform, in both lanes. The discovery stream applies the same rule to its own results through `?os=` on the WebSocket, so passing the same value to both keeps them consistent.

**Extensions of one arrow.** `extends` (an arrow's namespace without a version) and `type` (one of its types) are parameters of `GET /search` and fields of the body of `POST /search/discover`. With `extends`:

- `q` has to hold a word, else 400 with `search_words_required`. An `extends` that isn't one namespace without a version is 400 with `invalid_namespace`, and `type` without `extends` is 400.
- `GET /search` stays offline. It answers with the extensions in the library and those that were seen, in a followed collection or by a search, when the arrow they extend accepts them. Each version in the library is asked about, and `versions` lists those that are accepted. An extension without any, such as one that was added before the arrow it extends, is left out, unless another version of it was seen that is accepted: that one is answered, `installed` because the library holds the extension, with no `provenance`. With `os`, only versions for that platform count, and they are judged by their steps there; without it, by their steps on this computer. The live pass takes no `os` when it starts, so it always judges for this computer. That is asked of the versions of the arrow in the library or, when there are none, of the manifest the vault keeps of it. An arrow this computer knows nothing about accepts nothing.
- The pass asks the hosts for one topic, `quiver-ext-<name>`, instead of the general ones, and makes no second search without a topic. A candidate is streamed when its manifest extends exactly that arrow, with that type, and the arrow accepts it; every other one counts as skipped. If neither the library nor the vault has the extended arrow, it is read from its host first.

An extension is an arrow, so one with the topic `quiver-arrow` is in the general search too. The texts and the topic are in [manifests/v0/arrow.md §3.5](manifests/v0/arrow.md).

**What an arrow extends and accepts.** The arrow list, the arrow detail, search results (the home shelves and the stream included) and the members of a collection carry `extends` and `extension_type` on an extension, and `accepts` on an arrow that takes extensions: `[{key, label, plural}]` in the manifest's order. Each is omitted on every other arrow.

**Stream vs. re-query.** Every result a discovery pass streams has been written to the vault index before it is emitted, so the re-query for the same text (same `os`, `limit` large enough for the result set) returns it, keyed by the same bare `namespace`. The stream is unranked and its rows describe only what the pass knew; clients replace it with the re-query once the stream closes. `known` is true when the arrow is already on this machine, in the catalog or as a manifest in the vault index, so every `GET /search` result has it. A client that shows a streamed row over its own list keeps its own row when `known` is true. `installed` is narrower: the catalog holds the arrow. `provenance` is empty when the pass doesn't know it, and `compatible_os` is what the last compile found; the install resolves it again. A contract test (`internal/api/v0/dto/search_contract_test.go`) pins the shared key.

**One shape for both.** A streamed result is built as the same `models.SearchResult` the search builds and goes through the same mapper, so the two cannot drift apart. In a streamed result `installed` follows the catalog alone, never `known`: every pass indexes what it proves, so an arrow somebody only looked at last week is known and still not installed. An arrow the catalog holds is `installed` with no `provenance`, because the pass cannot tell whether it was installed directly, as a dependency or through a followed collection; `seen` there would be a downgrade no client could notice. Every other streamed arrow is `seen`, an arrow of a followed collection included: following one caches its arrows in the vault without catalog rows, and only the search compares them with the followed collections. The home shelves follow the same rule.

**Stars.** `stars` is the number of stars the repository has on its host. It is left out when nobody has learned it, and never sent as 0 in its place. An arrow in the catalog answers with the number on its own row, every other one with the number the search that found it reported. The number adds a small boost to the ranking, never enough to pass an exact name.

#### 6.4.1 Home

Registered from `internal/api/v0/endpoints/home/routes.go`. Query-less recommendations for the desktop home, served from a local snapshot.

| Method | Path | Summary |
|---|---|---|
| GET | `/home` | The shelves and whether a refresh is running |
| POST | `/home/refresh` | Start a refresh; **202** with no body |

`GET /home` answers from the local snapshot and the vault index and never reaches a git host, so it is instant and works offline. Body, wrapped like every query:

```json
{
  "success": true,
  "data": {
    "shelves": [
      {
        "id": "popular",
        "title": "Popular",
        "refreshed_at": "2026-09-30T12:00:00Z",
        "arrows": []
      }
    ],
    "refreshing": false
  }
}
```

`arrows` holds one `SearchResultDTO` each, the same shape `GET /search` returns (`installed` says the catalog holds the arrow; `source` is provenance data, not a label). `refreshed_at` is `null` for a shelf that has never been filled. `shelves` is `[]` when `recommendation.enabled` is false. A client titles a shelf by `title` only and never names a host. `POST /home/refresh` joins a refresh already running; progress is read by polling `GET /home` while `refreshing` is true. Both answer **503** when the daemon was built without discovery. Configuration and refresh algorithm: [usecases.md § 2.5](usecases.md).

### 6.5 Health

A single liveness probe with no envelope. Used by container orchestrators and the Quiver electron client to verify the daemon is running.

| Method | Path | Response |
|---|---|---|
| GET | `/health` | **200 OK** with `{"status":"ok"}` (no envelope) |
| GET | `/health`, until Core is ready | **503** with `{"status":"starting","reason":"its data is being prepared"}` (no envelope). The reason is `another Core still uses this folder` while it waits for its folder |

Core listens before it does anything else, so from that moment on it answers instead of letting a client hang: while it waits for its folder, while it migrates its data, and while it takes back what still runs ([subscriptions.md § What a starting Core says](subscriptions.md#what-a-starting-core-says)). Until it is ready every other path answers **503** too, with the usual envelope and no `code`. The one exception is `POST /system/shutdown` over the local socket. A client that reads `starting` asks again, however long it takes; a Core that says nothing at all is the one that hangs.

**`started_by`.** Whoever starts Core can give it an id in the environment variable `QUIVER_STARTED_BY`, at most 64 letters, digits and hyphens. Both answers then carry it as `started_by`, and so does the one of `POST /system/shutdown`, so the program that started Core can tell its own from another one. It is left out when there is none, and always over `tcp://`. Core takes the variable out of its environment before it does anything else, so nothing an arrow starts has it. Another shape is ignored, and the log says so. A self-update hands the id on to the new Core.

### 6.6 System

Registered from `internal/api/v0/endpoints/system/routes.go`.

| Method | Path | Summary | Async? |
|---|---|---|---|
| GET | `/config` | Read the daemon configuration | Sync |
| PATCH | `/config` | Patch the daemon configuration | Sync |
| GET | `/system/path` | Report whether `~/.quiver/bin` is on `PATH` | Sync |
| POST | `/system/path` | Put `~/.quiver/bin` on `PATH` (explicit user action) | Sync |
| POST | `/system/shutdown` | Ask the daemon to shut down gracefully and return the process to wait for | Sync |
| GET | `/system/platform` | Name the machine the daemon runs on | Sync |

#### GET /system/path — PATH status

Returns the query envelope with a `PathStatusDTO`:

| Field | Meaning |
|---|---|
| `bin_dir` | Absolute path of `~/.quiver/bin`, where `cli` expose entries live on macOS and Linux (on Windows each command's own folder goes on the user `Path` instead) |
| `on_path` | Whether `bin_dir` is on the daemon's current `PATH` |
| `configured` | Whether it is configured to stay there: the Quiver block in the shell rc files on unix, the user `Path` on Windows |
| `files` | Where that configuration is checked and written: the shell rc files on unix, the user `Path` location on Windows (always an array, possibly empty) |

Errors: 500.

#### POST /system/path — PATH setup

Adds `bin_dir` to `PATH` — only ever on this explicit call, never on its own. On unix it appends a block to the shell rc files (never prepends); on Windows it appends to the user `Path` and broadcasts `WM_SETTINGCHANGE`, so Explorer and newly opened terminals pick it up. Idempotent: once configured, calling it again changes nothing. Returns **200 OK** with the updated `PathStatusDTO`. A shell already running does not see the change until it is restarted. The CLI equivalents are `quiver path status` and `quiver path setup`.

Errors: 500.

#### POST /system/shutdown: graceful shutdown

Asks the daemon to leave through the same graceful sequence a SIGTERM takes it through. Returns **200 OK** with a `ShutdownDTO` (`pid`, `exe`, `args`) naming the process that is going away, and with `started_by` when Core was given one, so the caller can wait for that pid and the socket to disappear and then start the same command again. It is what `quiver self-update` uses to replace the daemon's binary, and what the CLI uses to end an idle Core it started. Over `tcp://` it needs a bearer token like every other route.

The local socket takes this from the moment it is bound. A Core that is still starting finishes a migration it has begun, never cuts it off, and leaves then. The request counts once Core has read it: nobody has to wait for the answer, and a sender that has already closed the connection is obeyed all the same.

Errors: 422 (the daemon was built without a way to stop itself), 500.

#### GET /system/platform: the daemon's machine

Returns **200 OK** with `{"platform": "linux/amd64"}`, the operating system and architecture the daemon runs on, in the names a manifest's targets, `compatible_os` and `inference.platforms` use. A client on another machine reads it to know which of an arrow's platforms is the one that counts.

### 6.7 Console

`GET /console/logs` (WebSocket), `GET /console/commands` and `POST /console/exec` (NDJSON stream), behind the same bearer gate as every other route. See [console.md](console.md). `GET /versions` also reports `commit`, `built_at`, `channel` and `features` (`console.v1`).

### 6.8 Downloads

Every install, every update and every switch of an installed arrow is a job in one queue. Its files are downloaded first and then its steps run. One job downloads at a time, and the next one starts while the previous one installs.

| Method | Path | Summary |
|---|---|---|
| GET | `/download` | The queue and the finished jobs. With an upgrade header, the live stream |
| DELETE | `/download` | Clears the finished jobs |
| POST | `/download/{job}/pause` | Pauses the queue. The job must be at the front |
| POST | `/download/{job}/resume` | Lets the queue go on. The same rule |
<<<<<<< HEAD
| POST | `/download/{job}/move` | Body `{"position": 2}`. 0 is "Download now", and also ends a pause. A number past the end means last |
| DELETE | `/download/{job}` | Cancels a job whose steps haven't started, or a switch at any time before its steps ended well |
=======
| POST | `/download/{job}/move` | Body `{"position": 2}`. 0 is "Download now", and also ends a pause unless the job has to wait for another arrow (below). A number past the end means last |
| DELETE | `/download/{job}` | Cancels a job whose steps haven't started |
>>>>>>> 0bde1c23

All of them answer **200**. `GET /download` answers `{"paused": bool, "jobs": [...]}`:

| Field | Notes |
|---|---|
| `id`, `namespace`, `verb`, `target_ref` | `verb` is `install`, `update` or `switch` |
| `switch_to` | Only on a switch: the namespace the row will have |
| `waiting_for` | Only while a switch waits for an open app: the namespace of the arrow whose app has to be closed before the job goes on. The stage stays `installing` |
| `stage` | `queued`, `downloading`, `installing`, then `done`, `failed` or `cancelled` |
| `position` | 0 is the front; `null` once the steps started |
| `files`, `received`, `total` | `received` is what is on the disk. `total` is `null` until the sizes were asked, or when a server doesn't tell |
| `queued_at`, `finished_at` | `finished_at` only on finished jobs |
| `failure` | Only on `failed`: `code`, `message` and `detail`, as in §4 |

The codes of a failed job are `download_failed`, `checksum_mismatch`, `release_moved`, `dependency_failed`, `step_failed`, `program_left`, `state_unreadable` and `interrupted`, or the code of the refusal that ended it. A job's variables are never in an answer.

A job is `installing` from the moment its files are here until the arrow's row is recorded, which can be a moment after its last step. Uninstalling or removing the arrow in that time answers 422, and the code depends on what the arrow is doing:

| Code | When |
|---|---|
| `state_violation` | The arrow is busy itself: it runs, it is being switched, or the steps of an install, an update or an uninstall run. For an uninstall also when nothing is installed |
| `download_already_installing` | The arrow is at rest, but its job isn't finished: it installs a dependency, stages the new version, or records the row. Also for a dependency that a switch is installing. `detail.namespaces` names the arrows whose steps run for the job, when some do |

A job that is still `queued` or `downloading` refuses neither. It is cancelled.

<<<<<<< HEAD
Cancelling a switch whose steps run answers 200 at once. Its steps are ended, what was installed only for it is taken away again, and the job is `cancelled`; the arrow is the version it was. When the steps ended well in the same moment, the switch is done instead and the job is `done`. Once the steps have ended well, cancelling answers 422 like for any other job. If the app is open then, the job stays `installing` and names the arrow in `waiting_for` until it is closed, and the switch goes on by itself. Meanwhile the app can be used, started and stopped; anything that would change the arrow, add the new version or make another arrow need the old one answers 422 `state_violation`.
=======
Uninstalling an arrow whose extension is updated or installed answers `state_violation` too, with `{"namespaces": [...]}`: the arrow of the family that is busy. A job of an extension stays `queued` while its parent, or another extension of it, is updated, installed or uninstalled, and the jobs behind it go on. The job that downloads, or the paused one, is always at position 0: a job that starts to download moves there. A job that has to wait and is moved to 0 while another one downloads or is paused goes behind that one, to position 1, and ends no pause. While nothing downloads and nothing is paused it goes to 0, and the next job that starts to download moves before it.
>>>>>>> 0bde1c23

When nobody can read the state of the job's arrow (`state_unreadable`), its job can be cancelled and the arrow removed at any stage, once no step of that job for a dependency runs any more.

Errors: 400 (no position, or a negative one), 404 (no such job), 422 (it isn't at the front, its steps started, or it is finished), 500.

---

## 7. Async vs Sync Summary

| Endpoint | Behavior | Success Status |
|---|---|---|
| `POST /v0/arrow/{ns}` | Sync | 201 |
| `PATCH /v0/arrow/{ns}` | Sync | 200 |
| `DELETE /v0/arrow/{ns}` | Sync | 200 |
| `GET /v0/arrow` | Sync (or WS) | 200 |
| `GET /v0/arrow/{ns}` | Sync (or WS) | 200 |
| `GET /v0/arrow/{ns}/manifest` | Sync | 200 |
| `GET /v0/arrow/{ns}/readme` | Sync | 200 |
| `GET /v0/arrow/{ns}/dependents` | Sync | 200 |
| `GET /v0/arrow/{ns}/dependencies` | Sync | 200 |
| `GET /v0/arrow/{ns}/channels` | Sync | 200 |
| `GET /v0/arrow/{ns}/usage` | Sync | 200 |
| `POST /v0/arrow/{ns}/manifest` | Sync | 201 |
| `POST /v0/arrow/{ns}/adopt` | Sync | 201 |
| `POST /v0/arrow/{ns}/switch` | **Async** | **202** (200 when nothing of the arrow is installed) |
| `POST /v0/arrow/{ns}/manifest/validate` | Sync | 200 (valid) / 422 (invalid) |
| `POST /v0/collection/{ns}/follow` | Sync | 201 |
| `DELETE /v0/collection/{ns}/follow` | Sync | 200 |
| `GET /v0/collection` | Sync (or WS) | 200 |
| `GET /v0/collection/{ns}` | Sync (or WS) | 200 |
| `GET /v0/collection/{ns}/manifest` | Sync (raw bytes) | 200 |
| `POST /v0/collection/{ns}/manifest` | Sync | 201 |
| `POST /v0/collection/{ns}/manifest/validate` | Sync | 200 / 422 |
| `POST /v0/runtime/{ns}/{method}` | **Async** | **202** (200 when there is nothing to do: `install` of an installed arrow, `update` with nothing newer) |
| `GET /v0/runtime` | Sync (or WS) | 200 |
| `GET /v0/runtime/{ns}` | Sync (or WS) | 200 |
| `GET /v0/runtime/{ns}/output` | Sync (or WS) | 200 |
| `ANY /v0/ui/{ns}/*path` | Proxy | the arrow's own status; 404 / 502 / 503 as in §6.3.1 |
| `GET /v0/download` | Sync (or WS) | 200 |
| `DELETE /v0/download` | Sync | 200 |
| `DELETE /v0/download/{job}` | Sync | 200 |
| `POST /v0/download/{job}/pause`, `/resume`, `/move` | Sync | 200 |
| `GET /v0/health` | Sync | 200, or 503 while Core is starting |
| `GET /v0/system/path` | Sync | 200 |
| `POST /v0/system/path` | Sync | 200 |
| `POST /v0/system/shutdown` | Sync | 200 |
| `GET /v0/system/platform` | Sync | 200 |

Async endpoints return immediately after the use case layer accepts the command. The client observes a download at `/v0/download` and execution progress by connecting to the WebSocket feed at `/v0/runtime` or `/v0/runtime/{ns}` ([websocket.md](websocket.md)).

---

## 8. Request Lifecycle

```mermaid
sequenceDiagram
    participant Client
    participant Gin as gin.Engine
    participant MW as Middlewares
    participant Disp as ws.Dispatch
    participant H as Handler
    participant UC as Usecase
    participant Domain as Domain / Vault / Manifold

    Client->>Gin: HTTP request
    Gin->>MW: RequestLogger -> RequestTimer -> RequestRecovery
    MW->>Disp: c.Next()
    alt Upgrade: websocket header
        Disp->>H: WS handler (broadcaster.Handle)
        H-->>Client: 101 Switching Protocols
        Note over H,Client: keepalive, push DTOs on broadcast
    else plain HTTP
        Disp->>H: REST handler
        H->>UC: read/write call
        UC->>Domain: aggregate ops
        Domain-->>UC: result or sentinel error
        UC-->>H: result or sentinel error
        alt error
            H->>H: libs.WriteFailure(err, ns)
            H-->>Client: status, code, error, detail
        else mutation success
            H-->>Client: libs.WriteMutationOK(status, ns)
        else query success
            H-->>Client: libs.WriteQueryOK(data) or WriteQueryWithStatus(status, data)
        end
    end
```

For async lifecycle methods, the response is decoupled from the actual execution:

```mermaid
flowchart LR
    A[Client: POST /v0/runtime/ns/install] --> B[Handler dispatches to UsecaseRuntime]
    B --> C{Sentinel error?}
    C -- yes --> E[libs.WriteFailure]
    C -- no --> S{Work started?}
    S -- no --> N[200 OK<br/>idempotent no-op,<br/>no runtime event]
    S -- yes --> D[202 Accepted<br/>mutation envelope]
    D -.-> F[Client opens WS<br/>GET /v0/runtime/ns]
    F --> G[Broadcaster pushes<br/>ArrowRuntimeDTO]
    G --> H[Steps stream:<br/>pending -> running -> completed/failed]
    H --> I[Final state<br/>last_return populated]
```

The 202 only signals that the use case layer accepted the command (e.g. state machine allowed the transition); the actual install/execute/stop/update work runs in the runtime engine and is observable only via the WS channel. A 200 means nothing was started (an idempotent no-op), so a client must not wait for runtime events.

---

## 9. Cross-References

- [websocket.md](websocket.md) — full WebSocket protocol, DTO shapes, filter semantics, ping/pong cadence.
- [usecases.md](usecases.md) — the business-logic layer this API delegates to; canonical contract for what each handler does.
- [commands.md](commands.md) — the underlying state-machine commands that lifecycle methods translate into.
- [domain.md](domain.md) — Arrow, Collection, ArrowRuntime aggregates and their fields.
- [manifests/v0/arrow.md](manifests/v0/arrow.md) — manifest YAML schema accepted by the seed/validate endpoints.
- [vault.md](vault.md) — where seeded manifests and cached collections live on disk.
