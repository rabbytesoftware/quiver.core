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

`libs.WriteFailure` answers an error a use case returned. `apperrors.Describe` finds its row in one table, in `internal/app/errors/describe.go`, and gives the code, the sentence and the detail. `apierr.FailureOf` adds the HTTP status of that code. Both name a code by its constant in `internal/app/errors/codes.go`. The use case layer returns wrapped sentinels (`errors.Is`-friendly); the first row of the table that matches wins.

Clients read `code`. It never changes once released. `error` is for people and may change.

| Sentinel | HTTP status | `code` | `error` |
|---|---|---|---|
| `ErrNotFound` | 404 | `not_found` | `"not found"` |
| `ErrAlreadyExists` | 409 | `already_exists` | `"already exists"` |
| `ErrStateViolation` | 422 | `state_violation` | what was refused and the state, as `"cannot stop: arrow is ready"`, or `"state violation"` |
| `ErrMethodNotFound` | 404 | `method_not_found` | `"method not found"` |
| `ErrFetchFailed` | 502 | `fetch_failed` | `"fetch failed"`, `"fetch failed: the repository is too large"` or `"fetch failed: the manifest is too large"` |
| `ErrInvalidNamespace` | 400 | `invalid_namespace` | `"invalid namespace"` |
| `ErrDependentsExist` | 422 | `dependents_exist` | `"other arrows depend on this arrow"` |
| `ErrPlatformNotSupported` | 422 | `platform_not_supported` | `"no target for the current platform"` |
| `ErrMissingVariable` | 422 | `missing_variable` | the whole error text, which names the variable |
| `ErrReservedVariable` | 400 | `reserved_variable` | the whole error text, which names the variable, setting or channel |
| `ErrInvalidConfig` | 422 | `invalid_config` | the whole error text, which names the variable, setting or channel |
| `ErrInvalidManifest` | 422 | `invalid_manifest` | `"invalid manifest"` |
| `ErrChannelNotFound` | 400 | `channel_not_found` | the whole error text, which names the variable, setting or channel |
| `deptree.ErrCyclicDependency` | 409 | `cyclic_dependency` | `"cyclic dependency"` |
| `ErrInvalidPairingCode` | 400 | `invalid_pairing_code` | `"invalid or expired pairing code"` |
| `ErrUnauthorized` | 401 | `unauthorized` | `"unauthorized"` |
| `ErrFolderInUse` | 422 | `folder_in_use` | `"the folder of this arrow can't be moved; close every program that uses it and try again"` |
| `ErrNoSurface` | 503 | `no_surface` | `"arrow has no open surface"` |
| `ErrOutputNotFound` | 404 | `output_not_found` | `"method has no output"` |
| `ErrExtensionNotAccepted` | 422 | `extension_not_accepted` | `"the extended arrow doesn't accept this extension"`; `detail.namespaces` names the extension and `detail.problems` has every problem as `{"field", "rule", "message"}` |
| `ErrExtensionRemovalFailed` | 422 | `extension_removal_failed` | `"an extension could not be removed"`; `detail.namespaces` names the extension that stayed, `detail.removed` those that are gone, `detail.message` says why |
| `ErrExtensionParentMissing` | 422 | `extension_parent_missing` | `"the arrow this one extends isn't installed or is being changed right now"`; `detail.namespaces` names that arrow |
| `ErrExecutionSuperseded` | 500 | `execution_superseded` | `"internal error"` |
| `ErrStateUnreadable` | 500 | `state_unreadable` | `"the state of this arrow can't be read; remove the arrow and add it again"`; `detail.namespaces` names it |
| anything else | 500 | `internal` | `"internal error"` |

`detail` is present when the error says what it is about: any error with a `Detail()` method fills it. `dependents_exist` has `{"namespaces": [...]}`, the arrows that need this one.

A 5xx is logged with its whole chain, because the answer holds only a constant sentence. `no_surface` is a 503 but its chain isn't logged: an arrow without an open window is an expected state. The request log (§5) still has its line for every request. A 4xx already tells the caller what was wrong and isn't logged. When the client gave its request up, a failure with `context canceled` is no fault either: nobody reads the answer, so it has the status 499 and no body, and its chain isn't logged. The same failure while the client still waits is `internal`.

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

WebSocket routing piggybacks on REST endpoints via a `dispatch` shim: REST handlers and WS handlers register on the **same path**, and a wrapper checks the `Upgrade: websocket` header to route the request. This applies to `GET /arrow`, `GET /arrow/{ns}`, `GET /collection`, `GET /collection/{ns}`, `GET /runtime`, and `GET /runtime/{ns}` — see the catalog below for which methods support WS upgrade.

---

## 6. Endpoint Catalog

The v0 surface mounts four resources under `/v0`: **arrow**, **collection**, **runtime**, and **health**. Lifecycle method invocation lives under `/runtime`, **not** under `/arrow/{ns}/{method}` — that path no longer exists.

### 6.1 Arrow

The Arrow resource manages catalog entries: registration, version checks, manifest seeding, and validation. Every `{ns}` is a catalog identity `namespace@selector` — the selector (a channel, constraint, pinned ref or commit) never changes for the life of the row, so the path stays valid across updates. A refless `{ns}` reaches the preferred catalogued row. See [manifests/v0/versioning.md](manifests/v0/versioning.md). Lifecycle methods (`install`, `execute`, `stop`, `uninstall`, custom methods) belong to the Runtime resource (§6.3).

| Method | Path | Summary | Async? |
|---|---|---|---|
| POST | `/arrow/{ns}` | Register an arrow from an existing manifest in the registry | Sync |
| PATCH | `/arrow/{ns}` | Re-check the selector; advance a row nothing is installed from | Sync |
| DELETE | `/arrow/{ns}` | Deregister an arrow | Sync |
| GET | `/arrow` | List registered arrows (or upgrade to WS for live updates) | Sync |
| GET | `/arrow/{ns}` | Get full detail for a single arrow (or upgrade to WS) | Sync |
| GET | `/arrow/{ns}/manifest` | Get the manifest as its author wrote it | Sync |
| GET | `/arrow/{ns}/readme` | Get the manifest's prose | Sync |
| GET | `/arrow/{ns}/dependents` | List arrows that depend on this one | Sync |
| GET | `/arrow/{ns}/dependencies` | Get the resolved dependency plan | Sync |
| GET | `/arrow/{ns}/channels` | List the channels the repository publishes | Sync |
| GET | `/arrow/{ns}/usage` | Measure the arrow's folder and its moved apps now | Sync |
| POST | `/arrow/{ns}/manifest` | Adopt a raw manifest as a pin of `{ns}`'s own ref | Sync |
| POST | `/arrow/{ns}/adopt` | Register `{ns}` as already installed at a declared ref | Sync |
| POST | `/arrow/{ns}/switch` | Make the arrow follow another selector, keeping its folder | **Async** |
| POST | `/arrow/{ns}/manifest/validate` | Validate a raw YAML manifest without writing it | Sync |

#### POST /arrow/{ns} — Register

Registers the arrow identified by `{ns}`. The ref after `@` is the selector the row follows, classified once against the repository's refs and stored; a refless `{ns}` is registered under the repository's default channel (`stable` when it has stable releases). The manifest is fetched at the commit the selector points at. No request body. Returns **201 Created** with the mutation envelope on success. Re-registering is idempotent and returns 201: an existing row is left as it is, and one that exists only as a dependency is promoted to user-installed. Errors: 400 (invalid namespace, or a selector that names no channel, ref, glob or commit), 404 (manifest or default channel not found), 409 (a concurrent registration of the same identity won the race, or another identity's workdir occupies this identity's path (a directory an earlier layout created under a spelling that differs only by case): remove that identity first), 502 (fetch failed), 500. When Fletcher could not synthesize a manifest for a repository without an `ARROW.md`, the 404 is the same as for any missing manifest; the not-fletchable reason (`host_unsupported`, `no_release_assets`, `no_usable_asset`, `no_digest`, `low_confidence`) stays in the wrapped error chain and never reaches the response.

#### PATCH /arrow/{ns} — Update

Re-checks the row's selector against a live ref snapshot and records what is ahead as `available`. No request body. What happens next depends on the row:

| Row | Effect | `data` |
|---|---|---|
| Current | Nothing | Empty result, no `available` |
| Installed | Stays where it is — only `POST /runtime/{ns}/update` runs update steps | `available: {ref, commit}` |
| Not installed | Advanced in place to `available` at once | `added_deps`, `removed_from_manifest`, `constrained_deps` |

Returns **200 OK** with the mutation-result envelope (`UpdateResultDTO` under `data`: `added_deps`, `removed_from_manifest`, `safe_to_uninstall`, `constrained_deps`, and `available` when set). Errors: 400 (invalid namespace), 404 (not found, or the selector no longer resolves), 409 (advancing an uninstalled row, when another identity's workdir occupies this identity's path (a directory an earlier layout created under a spelling that differs only by case): remove that identity first), 422 (state violation), 502 (fetch failed), 500.

#### DELETE /arrow/{ns} — Remove

Deregisters one catalog row, addressed by its identity (`namespace@selector`) or by the bare namespace, which reaches the preferred catalogued row. The use case layer rejects the call if the runtime is active or if other arrows depend on it. Returns **200 OK** on success. Errors: 404 (not found), 422 (state violation, dependents exist), 500.

#### GET /arrow — List

Returns all registered arrows, grouped by bare namespace. Optional query parameter `user_installed=true|false` filters to user-installed (or non-user-installed) entries. Each item carries one entry per catalog row (`versions[]`) — the same repository can be registered under several selectors.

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
        { "ref": "stable", "resolved_ref": "v1.0.0", "state": "ready", "installed_at": "2026-04-11T15:33:00Z", "last_used_at": "2026-08-01T09:30:00Z" }
      ]
    }
  ]
}
```

`ref` is the selector the row is filed under and is always set. `resolved_ref` is the ref the row resolved to — the version, since an arrow manifest declares none of its own — and is empty only for a row that never resolved one. Whether anything is on disk is `installed_at`'s to say: it is omitted until a successful `_install` or an adoption stamps it, and again after an `_uninstall`. `last_used_at` is stamped when a successful `_execute` run completes, and is omitted while the row has never been run. See [manifests/v0/versioning.md](manifests/v0/versioning.md).

#### GET /arrow/{ns}/usage — Disk usage

Counts the arrow's own folder now, together with the apps that were moved from it to Applications on macOS, and answers with `{bytes, files, measured_at}`. An app counts as long as it is this arrow's: one that was removed by hand, or that another arrow or another version of this one took over, counts nothing and is no error. Its dependencies have their own numbers, and what the app wrote elsewhere isn't counted. A link counts as itself, in the app too.

Asking stores nothing. `usage` on the detail changes after an install or an update that ended well and after an adoption, and a client shows it until this answer arrives. A number stored by a release that didn't count moved apps stays until the next of these. Every request counts by itself, and the count stops when its client leaves. Errors: 400 (invalid namespace), 404 (not in the library), 422 (nothing is installed), 500.

#### GET /arrow/{ns} — Detail

Returns full detail for a single arrow including current state, the active run (if any), and the most recent completed return. Supports WS upgrade — same dispatch as `GET /arrow`.

The DTO (`ArrowDetailDTO`) carries: `namespace`, `name`, `description`, `license`, `state`, `tags`, `installed_at` (omitted while the arrow is not on disk), `last_used_at` (omitted while the arrow has never been run), `user_installed`, `selector_kind` (`pin`, `channel`, `constraint` or `commit`), `resolved_ref`, `installed_commit`, `available` (`{ref, commit}`, omitted when current), `outdated` (true exactly when `available` is set), `origin`, `inference` (omitted unless inferred), `usage` (`{bytes, files, measured_at}`, omitted until it is measured once and while nothing is installed), `active_run` (nullable), `last_return` (nullable). `active_run` and `last_return` each contain a method name, variables map, and step list. `last_return` additionally carries an `outcome` (`success` | `failed` | `cancelled`) and the `execution_id` of the run it ended; `active_run` carries a `pid` for service-style executions.

**Origin and inference.** `origin` is `declared` (the repository ships an `ARROW.md` / `arrow.yaml`) or `inferred` (Fletcher synthesized the manifest). An inferred arrow also carries `inference`:

| Field | Meaning |
|---|---|
| `generator` | Heuristics that produced the manifest, e.g. `fletcher/2` |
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

Body: `{"selector": "nightly", "variables": {"PORT": "8080"}}`. `selector` is what the arrow follows from now on: a channel, a constraint, a tag, a branch or a commit of the same repository. `variables` are values for the update to the new version, and may be left out. What happens in which order is in [versioning.md §1.1](manifests/v0/versioning.md).

| The arrow is | Answer |
|---|---|
| Installed | **202** once its update began. The run is on `/v0/runtime` under the new name |
| Only in the library | **200**. The row was exchanged and nothing is installed |

`namespace` in the answer is the row the arrow has now, **in an error too**. The request takes as long as the install of the new dependencies, not as long as the update, and it goes on when the client leaves.

When the update can't begin or fails, the arrow keeps the new name with the old version installed and working. Asking for the same selector again tries the update again.

| Status | Code | When |
|---|---|---|
| 400 | `invalid_namespace` | `selector` names nothing the repository has. A body that isn't JSON or has no `selector`, and a reserved variable, are 400 too |
| 404 | `not_found` | The arrow isn't in the library, or the version can't be found |
| 409 | `already_exists` | The new version is installed already, or both versions have a folder with files. A new name that is only in the library is no reason to refuse, and neither is the selector the arrow has, as long as another release is installed |
| 422 | `state_violation` | The arrow isn't at rest, or an update of it settles for more than a second. With `detail.namespaces`: these extensions of it aren't at rest |
| 422 | `dependents_exist` | Another arrow needs exactly the selector it leaves. `detail.namespaces` says who. Its extensions are no reason to refuse |
| 422 | `extension_not_accepted` | It is an extension, and no version of the arrow it extends accepts the new release |
| 422 | `platform_not_supported` | The new version has no target for this computer |
| 422 | `missing_variable` | The update needs a value nobody gave. The arrow has the new name already: ask again with the value |
| 422 | `folder_in_use` | The arrow's folder can't be renamed, on Windows because a program uses it as its current directory |
| 502 | `fetch_failed` | The repository can't be read |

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

Returns full detail for one collection. The DTO (`CollectionDetailDTO`) includes: `namespace`, `name`, `description`, `url`, `maintainers[]`, `tags[]`, `media` (icon/banner URLs), `arrows[]` (each with its `namespace`, `resolved` flag, and on resolved entries, `name`/`description`, and `extends`/`extension_type`/`accepts` where they apply), and `followed`. Arrows that failed to resolve during the last follow attempt have `resolved: false` and no further metadata beyond their namespace. Neither the collection nor an entry carries a `version` — the ref is the `@ref` on the `namespace` beside it. Supports WS upgrade. Errors: 404 (not found), 500.

#### GET /collection/{ns}/manifest — Get Manifest (raw)

Returns the cached collection manifest as raw bytes with `Content-Type: application/json`. **This endpoint bypasses the standard envelope** — the response body is the manifest itself. Errors: 404, 500 (these still use the error envelope).

#### POST /collection/{ns}/manifest — Seed

Accepts a raw collection manifest body (YAML or `COLLECTION.md`) and stores it in the vault for the given namespace. Returns **201 Created**. Errors: 400 (failed to read body), 422 (invalid manifest), 500.

#### POST /collection/{ns}/manifest/validate — Validate

Validates a raw collection manifest. Same response convention as the arrow manifest validator: query envelope, **200 OK** when valid, **422** when invalid. The `ValidationResult` shape matches arrow validation but `supported_platforms`/`unsupported_platforms` are empty (collections have no OS targeting).

### 6.3 Runtime

The Runtime resource invokes lifecycle methods on installed arrows and streams execution progress over WebSocket. There is one endpoint that invokes, one that reads what was printed, and two for events; lifecycle methods are **always asynchronous** at the HTTP layer.

| Method | Path | Summary | Async? |
|---|---|---|---|
| POST | `/runtime/{ns}/{method}` | Trigger a lifecycle method on an arrow | Async (202; 200 for an idempotent no-op) |
| GET | `/runtime` | WebSocket — runtime events for all arrows | n/a |
| GET | `/runtime/{ns}` | WebSocket — runtime events for one arrow | n/a |
| GET | `/runtime/{ns}/output` | What a method printed; with an upgrade, followed live | Sync (or WS) |

#### POST /runtime/{ns}/{method} — Execute

Triggers a lifecycle method. The optional JSON body is `{"variables": {"KEY": "value", ...}}` — if no body or invalid JSON, variables default to empty. The handler dispatches to the use case layer based on the method name:

| `{method}` | Use case call |
|---|---|
| `install` | `Install(ns, vars)` — full dependency-resolved install |
| `uninstall` | `Uninstall(ns, vars)` — reverse-deps check + cascade cleanup |
| `execute` | `Execute(ns, MethodExecute, vars)` — run the manifest's `_execute` |
| `stop` | `Stop(ns)` — stop a running execution; ignores body variables |
| `update` / `_update` | `Update(ns, vars)` — the update bracket: re-resolve the selector, stop if running, stage the target manifest, sync dependency changes, run the target's `update` steps, and advance the row in place only if the target is unmoved when they succeed. A row with nothing ahead begins nothing and the response is **200** (idempotent no-op; no runtime event follows). A row whose previous update has not settled — still updating, or its steps ended and its commit has not landed (`settling: true`) — is refused with **422** (state violation) and runs nothing. The only route that runs update steps; see [manifests/v0/versioning.md §8](manifests/v0/versioning.md) |
| anything else | `Execute(ns, method, vars)` — custom user-defined method |

Returns **202 Accepted** with the mutation envelope as soon as the use case layer accepts the command. `install`, and an `update` that brings new dependencies, install the dependencies first and answer after that, which can take minutes. `uninstall` of an arrow with extensions waits for theirs the same way. The work goes on when the client leaves before the answer. The exceptions are idempotent no-ops, answered **200** with the same envelope and followed by no runtime event: `install` of an arrow that is already installed, and `update` of an arrow with nothing newer. Progress is streamed exclusively via the `/runtime` WS endpoints — no polling endpoint exists. Errors: 404 (arrow not found, method not found), 422 (state violation, missing required variable, no platform target, dependents block uninstall), 409 (already running, cyclic dependency, or another identity's workdir occupies this identity's path (a directory an earlier layout created under a spelling that differs only by case): remove that identity first — no step runs, and removing the arrow still succeeds), 502 (fetch failed during install), 500.

#### PATCH and DELETE /runtime/{ns}/download — The download of a run

Core downloads one file at a time, and the others wait in a line. `PATCH` takes `{"paused": bool, "place": int}`, at least one of the two: `paused` holds the download or lets it go on, `place` moves it in the line, where 0 is the front and a place behind the end is the end. The first one that isn't paused loads; who loses its turn keeps what has arrived. `DELETE` cancels it: the run ends as `cancelled` and what has arrived is thrown away. Both answer **204**, 404 when the arrow is unknown or downloads nothing, and `PATCH` 400 for a body with neither field or a place below 0. Where a download stands is on the running step of the runtime (`active_run.steps[].download`, [websocket.md](websocket.md)), which `GET /runtime` gives for every arrow.

#### PATCH and DELETE /runtime/{ns}/download — The download of a run

Core downloads one file at a time, and the others wait in a line. `PATCH` takes `{"paused": bool, "place": int}`, at least one of the two: `paused` holds the download or lets it go on, `place` moves it in the line, where 0 is the front and a place behind the end is the end. The first one that isn't paused loads; who loses its turn keeps what has arrived. `DELETE` cancels it: the run ends as `cancelled` and what has arrived is thrown away. Both answer **204**, 404 when the arrow is unknown or downloads nothing, and `PATCH` 400 for a body with neither field or a place below 0. Where a download stands is on the running step of the runtime (`active_run.steps[].download`, [websocket.md](websocket.md)), which `GET /runtime` gives for every arrow.

#### GET /runtime, GET /runtime/{ns} — WebSocket subscriptions

Pure WebSocket endpoints — `dispatch` is not used because there is no REST equivalent. The handler upgrades unconditionally and pushes `ArrowRuntimeDTO` for matching events. The namespace path acts as a **glob filter** — `*` and `?` patterns are honoured by the broadcaster's filter system (see `internal/api/ws/filter.go`). The DTO carries `namespace`, `state`, `active_run`, and `last_return`. A plain (non-upgraded) `GET` answers the same DTO as a snapshot, and adds `settling: true` for a row whose update has not committed yet ([manifests/v0/versioning.md §8](manifests/v0/versioning.md)). `settling` is a REST-only field: WebSocket events never carry it, so an idle decision (such as the CLI stopping a daemon it booted) must use the REST runtime read. See [websocket.md](websocket.md) for connection semantics, ping/pong, and DTO field details.

#### GET /runtime/{ns}/output — What a method printed

`method` names the method as in the POST above (`execute` when it isn't given), `since` the offset to read from.

```json
{ "method": "execute", "execution_id": "3f0c9a52-7d1e-4b86-9c1f-5a2be08d6e47", "text": "Listening on 8080\n", "next": 18, "reset": false, "running": true }
```

- `execution_id` says whose text this is: the id of the run, the one `last_return.execution_id` has once that run is over. It stays with the text over a restart of Core and a switch, and is left out for a text from before there was this field. A run that a stop ended has no return of its own: `last_return` is the stop's then, with the id of the stop. After a stop that failed, the program goes on under the id of that stop, so its return has that one, and its text keeps the id it began with.
- `text` is what the newest run of the method printed from `since` on, normal and error output together, at most 256 KB at a time. Without `since` it is the newest 256 KB. While the run goes on or more follows, only whole lines are given; a line that alone fills the 256 KB is the exception.
- `next` is what to send as `since` to go on. It stays right over a restart of Core, and it isn't a length: the first run of a method begins at 0, a later one where the one before ended.
- `reset` is true when what `since` meant is gone, because the output was cut to its limit or another run began. The oldest text that is there is given then, and what was read before doesn't belong to it.
- `running` says whether the run still goes on. It is false for a program Core couldn't take back (`detached`). All of the output was read when it is false and `text` is empty.

An app that was opened without Quiver prints to nobody, so it has no output, although the arrow is `running` and `active_run` has a `pid` (and no steps). The answer is then that of the last run Quiver started, with `running: false`, or `output_not_found` when there was none. While its arrow is updated, such an app is in `beside_run`.

Any other run has its output from the moment on at which `active_run` shows a `pid`. Between the 202 of the POST and that, the output of the run before is still there, or none. `execution_id` tells them apart, also when an install ends before its program began. An `_install` or `_update` that is repeated after a checksum mismatch begins its text anew here, under one id for both.

**Secrets.** The values of the variables the manifest declares `sensitive` become `[redacted]`, each line of a longer one by itself, wherever `since` points. A secret that begins before `since` isn't shown from there on. Values of fewer than 4 characters stay, and so does what a program prints in another form (encoded, or broken over two lines), what a dependency exports, what an extension reads from the folder of the arrow it extends, and a value this run doesn't know: one that was given to an earlier run and isn't carried on, or to a method that began beside this run later, and is printed from a file of the app's own, for example.

Errors: 400 (`since` is invalid), 404 (`not_found`: no such arrow; `output_not_found`: the method never ran, or its output was removed), 500. With `Upgrade: websocket` it is followed: [websocket.md §3.5](websocket.md#35-output-channel--v0runtimenamespaceoutput).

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
| GET | `/search?q=&limit=&os=` | Offline search over the catalog and the vault index ("Lane A") |
| POST | `/search/discover` | Start a network discovery pass; **202** with a job id. Body `{"q", "extends", "type"}` |
| GET | `/search/discover/{job}` | Job summary; with `Upgrade: websocket`, the result stream ([websocket.md § 3.4](websocket.md)) |

**Extensions of one arrow.** `extends` (an arrow's namespace without a version) and `type` (one of its types) are optional fields of the body of `POST /search/discover`. The pass then asks the hosts for one topic, `quiver-ext-<name>` ([manifests/v0/arrow.md §3.4](manifests/v0/arrow.md)), instead of the general ones. A candidate is streamed when its manifest extends exactly that arrow, with that type, and a version of the arrow in the library accepts it; every other one counts as skipped. Without a version in the library nothing is compared. An `extends` that isn't one namespace without a version is 400 with `invalid_namespace`, and `type` without `extends` is 400. `GET /search` doesn't know these fields.

**What an arrow extends and accepts.** The arrow list, the arrow detail, search results and the members in a collection's detail carry `extends` and `extension_type` on an extension, and `accepts` on an arrow that takes extensions: `[{key, label, plural}]` in the manifest's order. The list and the detail also have `parent` on an installed extension: the row it is installed in. Each is omitted on every other arrow. Results of the offline search have them only for arrows of the library, and a member of a collection only when its manifest could be read (`resolved`).

**Matching (Lane A, vault lane).** The query is split on whitespace. A vault row matches when every token appears, case-insensitively, as a substring of the arrow's namespace (so the owner and repository name count), name, description, or one of its tags. Trigram FTS only ranks the matches (name above tags above description, then stars); rows it cannot score rank after those it can. This is why a one- or two-character query, a multi-word query, or an arrow whose only match is its repository name is found, and why an arrow a discovery pass indexed is found again by the query that discovered it. The catalog lane still uses a single trigram phrase over name, description and tags.

**Limit.** `limit` (default 25, cap 100) counts arrows, not refs: the vault lane keeps every ref of the best-ranked bare namespaces, and the merged answer is cut to `limit` only after ranking and grouping.

**OS filter.** `os` selects arrows whose compiled targets include that platform, in both lanes. The discovery stream applies the same rule to its own results through `?os=` on the WebSocket, so passing the same value to both keeps them consistent.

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

Core listens before it does anything else, so from that moment on it answers instead of letting a client hang: while it waits for its folder and while it migrates its data ([subscriptions.md § What a starting Core says](subscriptions.md#what-a-starting-core-says)). Until it is ready every other path answers **503** too, with the usual envelope. The one exception is `POST /system/shutdown` over the local socket. A client that reads `starting` asks again, however long it takes; a Core that says nothing at all is the one that hangs.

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
| `POST /v0/arrow/{ns}/switch` | **Async** | **202** (200 when nothing is installed) |
| `POST /v0/arrow/{ns}/manifest/validate` | Sync | 200 (valid) / 422 (invalid) |
| `POST /v0/collection/{ns}/follow` | Sync | 201 |
| `DELETE /v0/collection/{ns}/follow` | Sync | 200 |
| `GET /v0/collection` | Sync (or WS) | 200 |
| `GET /v0/collection/{ns}` | Sync (or WS) | 200 |
| `GET /v0/collection/{ns}/manifest` | Sync (raw bytes) | 200 |
| `POST /v0/collection/{ns}/manifest` | Sync | 201 |
| `POST /v0/collection/{ns}/manifest/validate` | Sync | 200 / 422 |
| `POST /v0/runtime/{ns}/{method}` | **Async** | **202** (200 when there is nothing to do: `install` of an installed arrow, `update` with nothing newer) |
| `PATCH /v0/runtime/{ns}/download` | Sync | 204 |
| `DELETE /v0/runtime/{ns}/download` | Sync | 204 |
| `GET /v0/runtime` | WS only | 101 (Switching Protocols) |
| `GET /v0/runtime/{ns}` | WS only | 101 |
| `GET /v0/runtime/{ns}/output` | Sync (or WS) | 200 / 101 |
| `ANY /v0/ui/{ns}/*path` | Proxy | the arrow's own status; 404 / 502 / 503 as in §6.3.1 |
| `GET /v0/health` | Sync | 200, or 503 while Core is starting |
| `GET /v0/system/path` | Sync | 200 |
| `POST /v0/system/path` | Sync | 200 |
| `POST /v0/system/shutdown` | Sync | 200 |
| `GET /v0/system/platform` | Sync | 200 |

Async endpoints return immediately after the use case layer accepts the command. The client observes execution progress by connecting to the WebSocket feed at `/v0/runtime` or `/v0/runtime/{ns}` ([websocket.md](websocket.md)).

---

## 8. Request Lifecycle

```mermaid
sequenceDiagram
    participant Client
    participant Gin as gin.Engine
    participant MW as Middlewares
    participant Disp as dispatch (REST/WS shim)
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
