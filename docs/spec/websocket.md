# Quiver — WebSocket Protocol

## Overview

The WebSocket layer is a one-way notification pipe. When Asynx events fire, projection handlers in the repository layer call the version-agnostic `WebSocketHub`. The hub fans out to every registered API-version subscriber (today only `v0`). Each version's WS handler maps the domain aggregate to its versioned DTO and pushes it to clients connected to the matching channel. The WS layer has no business logic — it only filters, maps, and delivers.

Clients connect to resource-scoped endpoints. The endpoint URL **is** the subscription — no subscribe/unsubscribe protocol, no room joins. Connect and receive. Filtering is performed server-side via path parameters and query strings.

Base path: `/v0`

Related specs: [subscriptions.md](subscriptions.md) (Asynx handlers and the projection wiring), [domain.md](domain.md) (aggregate definitions), [http-api.md](http-api.md) (REST endpoints sharing the same routes).

---

## 1. Design Principles

- **URL-as-subscription** — no room joins, no subscribe/unsubscribe messages. Connect to an endpoint, receive pushes.
- **Aggregate push model** — every push is the full versioned DTO for the corresponding aggregate. The state tells the client what happened. WS DTOs are intentionally narrower than REST detail responses — they carry only fields that come from the aggregate itself, not composite views.
- **No initial snapshot** — client fetches current state via REST, then connects WS for incremental updates.
- **One-way pipe** — server to client only. The server `readPump` reads any client frames purely to detect disconnects; payload is discarded. Pong frames are processed by gorilla's pong handler and reset the read deadline.
- **Fire and forget** — no delivery guarantees, no message IDs, no acknowledgement. Slow consumers drop messages (see § Hub Semantics).
- **No auth in v0** — `CheckOrigin` returns true for all origins; no token validation.
- **Protocol-level heartbeat** — RFC 6455 ping/pong (opcodes 0x9/0xA), not application-level.
- **HTTP/WS shared routes** — the GET endpoints for arrows, runtime, and collections accept both REST and WS clients. A `dispatch` helper inspects the `Upgrade` header on each request and routes to the WS broadcaster or the REST handler.
- **Versioned** — REST and WS share the same `/v0/` routes today. Future API versions can register additional subscribers on the same hub and reshape DTOs independently.

---

## 2. Namespace Encoding

Namespaces contain `/` characters that conflict with URL path parsing. They are **percent-encoded into a single path segment** — same rule as REST ([http-api.md § Namespace Encoding](http-api.md#1-namespace-encoding)). Gin's router is configured with `UseRawPath = true` and `UnescapePathValues = true` so the encoded segment is captured intact then decoded into the route parameter.

| Raw Namespace | Encoded Path Segment |
|---|---|
| `github.com/valve/steamcmd` | `github.com%2Fvalve%2Fsteamcmd` |
| `github.com/char2cs/gaming.collection/cs2` | `github.com%2Fchar2cs%2Fgaming.collection%2Fcs2` |

The `{namespace}` placeholder in all endpoint definitions below refers to the **encoded** form. Once captured by Gin, the raw namespace is matched against pushed aggregates using `path.Match` (Go glob), so callers may also send literal glob patterns (e.g. `github.com/user/*`) as the path segment to subscribe to multiple namespaces.

---

## 3. Channel Catalog

| Endpoint | DTO Pushed | Scope |
|---|---|---|
| `ws://host/v0/arrow` | `arrowEventDTO` | All arrows — catalog changes |
| `ws://host/v0/arrow/{namespace}` | `arrowEventDTO` | Single arrow (or glob) — catalog changes |
| `ws://host/v0/runtime` | `ArrowRuntimeDTO` | All arrows — runtime/execution events |
| `ws://host/v0/runtime/{namespace}` | `ArrowRuntimeDTO` | Single arrow (or glob) — runtime/execution events |
| `ws://host/v0/download` | `QueueEventDTO`, `ProgressDTO` | The download queue |
| `ws://host/v0/runtime/{namespace}/output` | `output.EventDTO` | One method of one arrow — what it prints |
| `ws://host/v0/collection` | `collectionEventDTO` | All collections — follow/unfollow events |
| `ws://host/v0/collection/{namespace}` | `collectionEventDTO` | Single collection (or glob) — follow/unfollow events |
| `ws://host/v0/search/discover/{job}` | `SearchResultDTO` | One discovery job — verified search results |
| `ws://host/v0/console/logs` | log frames | The daemon's own log records — see [console.md](console.md) |

Every arrow and collection message carries an `event` field (`"upserted"` or `"removed"`) so clients can act without re-fetching. Runtime messages carry no `event` field — the `state` field already communicates what happened.

The download channel is not about one arrow, so it has no namespace form. See § 3.5.

The Arrow channel additionally honours a `user_installed` query filter (see § 4.1). Other channels expose no filters today.

---

### 3.1 Arrow Channel — `/v0/arrow` and `/v0/arrow/{namespace}`

Pushes an `ArrowDTO` whenever the catalog mutates: an arrow is added, takes over from another version of itself, is advanced to a new version, has its manifest refreshed, is marked installed or uninstalled, has a version check recorded, learns another number of stars, has its folder measured after an install or an update, is promoted to user-installed, is used, or is forgotten. Routes are registered in `internal/api/v0/endpoints/arrows/routes.go` via `ws.Dispatch`, which forwards to the WS broadcaster when the request carries `Upgrade: websocket`.

<<<<<<< HEAD
**Triggers:** `arrow.added.*`, `arrow.retargeted.*`, `arrow.advanced.*`, `arrow.manifest_refreshed.*`, `arrow.installed.*`, `arrow.uninstalled.*`, `arrow.available_checked.*`, `arrow.stars_checked.*`, `arrow.measured.*`, `arrow.app_recorded.*`, `arrow.user_installed.*`, `arrow.last_used.*`, plus the asynx `OnForget` hook when an arrow is deleted.
=======
**Triggers:** `arrow.added.*`, `arrow.advanced.*`, `arrow.manifest_refreshed.*`, `arrow.installed.*`, `arrow.uninstalled.*`, `arrow.available_checked.*`, `arrow.stars_checked.*`, `arrow.measured.*`, `arrow.user_installed.*`, `arrow.last_used.*`, `arrow.dropped.*`, `arrow.needed.*`, plus the asynx `OnForget` hook when an arrow is deleted.
>>>>>>> 0bde1c23

It also pushes an `upserted` frame with `user_installed: false` when a cached manifest that had expired is served and then refreshed from its host in the background, or when a view of a refless namespace answered from the vault is re-checked behind the answer and the namespace now stands at another commit, for an arrow that has no catalog row. The frame is the signal to re-read `GET /v0/arrow/{ns}` and any collection that lists it.

The payload carries no version or row state: a client that needs `resolved_ref`, `available` or `usage` re-reads `GET /v0/arrow/{ns}`. `stars` is left out while the number is unknown. `startable` is on every `upserted` message and on no `removed` one. When an install, an update or a failed start shows that the arrow has no app to start, an `upserted` message says so.

When an arrow is switched to another version, the `upserted` frame of the new row carries `replaces`, the namespace of the row it takes over from, and a `removed` frame for that row follows. A client can keep the arrow selected and open across the two. No other frame of the row carries it.

```json
// upserted (add, advance, refresh, install, version check, ...)
{ "event": "upserted", "namespace": "github.com/char2cs/gaming.collection/cs2@v1.0.0",
  "name": "CS2 Server", "description": "...", "tags": ["fps"],
  "media": { "icon": "", "banner": "" }, "user_installed": true,
  "last_used_at": "2026-08-01T09:30:00Z", "stars": 1240, "startable": true }

// removed (OnForget)
{ "event": "removed", "namespace": "github.com/char2cs/gaming.collection/cs2@v1.0.0",
  "name": "", "description": "", "tags": null,
  "media": { "icon": "", "banner": "" }, "user_installed": false }
```

#### `user_installed` filter

The Arrow broadcaster registers a single filter on the `user_installed` query parameter:

| Query | Behaviour |
|---|---|
| _omitted_ | Default `"true"` — only user-installed arrows are pushed. |
| `?user_installed=true` | Same as default. |
| `?user_installed=false` | Only dependency arrows (not user-installed) are pushed. |

The filter compares with `ExactMatch` against `strconv.FormatBool(a.UserInstalled)`. There is no "all arrows" mode in v0 — every connection chooses one side.

---

### 3.2 Runtime Channel — `/v0/runtime` and `/v0/runtime/{namespace}`

Pushes an `ArrowRuntimeDTO` on every transition or progress tick of an arrow's lifecycle. This is the high-frequency channel — `runtime.step_advanced` fires as often as the wizard advances steps.

**Triggers:** `runtime.begun.*`, `runtime.ended.*`, `runtime.inherited.*`, `runtime.recovered.*`, `runtime.detached.*`, `runtime.pid_recorded.*`, `runtime.outdated.*`, `runtime.outdated_cleared.*`, `runtime.step_advanced.*`, `runtime.side_begun.*`, `runtime.side_advanced.*`, `runtime.side_ended.*`.

```json
{ "namespace": "github.com/user/cs2", "state": "running",
  "active_run": { "method": "_install", "pid": 1234, "steps": [...], "variables": {...} },
  "last_return": null }
```

Routes are registered in `internal/api/v0/endpoints/runtime/routes.go`. Without the upgrade the same paths answer the runtime as it is now ([http-api.md §6.3](http-api.md#63-runtime)).

---

### 3.3 Collection Channel — `/v0/collection` and `/v0/collection/{namespace}`

Pushes a `collectionEventDTO` whenever a collection is followed or unfollowed.

**Triggers:**
- `collection.followed` — broadcasts the full collection aggregate.
- Asynx `OnForget` (unfollow) — broadcasts a `"removed"` event with only namespace populated.

Routes are registered in `internal/api/v0/endpoints/collections/routes.go` via the same `dispatch` helper as arrows.

```json
// upserted (followed)
{ "event": "upserted", "namespace": "github.com/char2cs/gaming.collection",
  "name": "Gaming Collection", "description": "...", "tags": ["gaming"], "followed": true }

// removed (unfollowed)
{ "event": "removed", "namespace": "github.com/char2cs/gaming.collection",
  "name": "", "description": "", "tags": null, "followed": false }
```

The DTO is intentionally minimal in v0 — `media`, `arrows`, `maintainers`, and `failed_arrows` are not pushed over WS. Clients fetch full collection detail via `GET /v0/collection/{namespace}` after a notification.

---

### 3.4 Discovery Channel — `/v0/search/discover/{job}`

Streams the verified results of one discovery pass (`POST /v0/search/discover` returns the job id). The same path without an `Upgrade` header is the job summary (counts, per-provider failures). The stream carries exactly one payload type, `SearchResultDTO`, the same shape `GET /v0/search` returns.

**Identity.** A client merges streamed frames and `GET /v0/search` rows by `namespace` alone, which is always the bare namespace (no `@ref`). Everything else on a frame — `installed`, `provenance`, `versions`, `stars` — describes what that source knew and may differ between the two; the re-query is the authoritative row.

**Replay.** The job buffers every result it emits. A subscriber that connects after the pass began, or reconnects, first receives the buffered results in emission order, then live ones, with no duplicate and no gap. A job stays replayable until it is evicted (30 seconds after it finishes); a subscriber to an evicted or unknown job receives nothing and is closed immediately.

**Terminal signal.** When the pass finishes, the server flushes every queued frame and closes the socket with close code `1000` and reason `completed`. That close frame is the end-of-stream marker, so no second payload type is needed. Any other close (or none) means the stream was interrupted: reconnect to be replayed. The job summary is readable once the socket has closed.

**Filters.** `os` (e.g. `?os=linux/amd64`) keeps only results whose compiled targets include that platform. This is the same rule `GET /v0/search?os=` applies to the vault lane, and it applies to replayed frames too. Pass the same value to both so the stream and the re-query cover the same set. An unknown platform value selects nothing here (the REST endpoint answers 400).

**Extensions.** A pass started with `extends` streams only extensions of that arrow that it accepts; nothing on the socket chooses them. Their frames carry `extends` and `extension_type`, and a frame of an arrow that takes extensions carries `accepts`, as in `GET /v0/search`.

**Backpressure.** Each subscriber has a 64-frame send buffer. Results are delivered once and cannot be recovered from the wire, so a subscriber that lets the buffer fill is disconnected with close code `1013` (`slow consumer`) instead of silently losing frames; reconnecting replays what it missed. (Replay itself waits for buffer space, so a backlog longer than the buffer is delivered whole.)

**Lifetime.** The pass keeps running while at least one subscriber is attached. After the last subscriber disconnects it is cancelled following a 5-second grace, which lets a dropped client reconnect and resume. A pass that never had a subscriber runs to completion.

### 3.5 Download Channel — `/v0/download`

Two messages, told apart by `event`:

- **`queue`**: `{"event": "queue", "paused": bool, "jobs": [...]}`, the whole queue with the finished jobs. It is sent when a client connects and on every `download.*.local` event. The jobs are the ones `GET /v0/download` answers ([http-api.md §6.8](http-api.md)), so a client is told when a switch begins to wait for an open app (`waiting_for`) and when it goes on.
- **`progress`**: `{"event": "progress", "job_id", "received", "total", "rate", "eta_seconds"}`, only for the job that is downloading, at most once every `downloads.progress_interval` (250 ms). When no byte came for 3 seconds, one more says so: `rate` is 0 and `eta_seconds` is `null`, until bytes come again. The first bytes after that give a speed at once, measured from the last ones before it, so a download that gets a piece every few seconds has a speed too. `rate` is in bytes a second. `total` and `eta_seconds` are `null` when the server doesn't tell the size.

Progress comes from memory and not from an event: the bytes on the disk already hold it. A client that lets its buffer fill is disconnected with `1013`, and gets the whole queue again when it reconnects.

---

### 3.5 Output Channel — `/v0/runtime/{namespace}/output`

What one method of one arrow prints, from `?method=` (`execute` when it isn't given) and `?tail=` lines back (200 when it isn't given, 5,000 at most). The namespace is one arrow here and not a glob. If the arrow or the output doesn't exist, the handshake is refused with a 404 and its code.

```json
{ "event": "output", "method": "execute", "execution_id": "…", "text": "Listening on 8080\n" }
{ "event": "ended", "method": "execute", "execution_id": "…" }
```

- The first `output` is the tail. It is empty when the run has printed nothing yet. What is printed after it follows without a gap.
- `ended` is the last message. The run is over, and the server closes the connection.
- A program that the run left running may still print after `ended`. That text belongs to the run and only `GET` shows it. For the same reason the last lines of a failed step may hold lines of a program that an earlier step left behind.
- A connection that closes without `ended` was cut, for example because Core stopped. Connect again.
- Each connection reads the file at its own speed, so this channel has no broadcaster, and a slow client never slows the program or another client. A client that takes nothing for 10 seconds while more waits for it is cut.
- Core keeps the last `output.max_bytes` of a run. It removes half of that at a time, and what a program prints while it does so comes on top until the next time. When text was removed before a slow client got it, the connection closes without `ended`. Connect again: the new tail begins with the oldest text that is kept, and `GET` says that the output is `truncated`.
- A program that empties its own output, as a script on Linux does that writes to `/dev/stderr`, is followed from the new beginning. On Windows a program can't empty the output it was given.

---

## 4. DTO Definitions

DTOs are produced by the `From()` mappers in `internal/api/v0/dto/`. The same DTOs are reused by REST list/detail endpoints where applicable — but the WS variants are the bare aggregate views and do not include the cross-aggregate fields some REST detail responses synthesise.

### 4.1 `arrowEventDTO`

Every arrow channel message is an `arrowEventDTO` — a single struct that wraps `ArrowDTO` with an `event` discriminant.

| Field | JSON | Type | Notes |
|---|---|---|---|
| Event | `event` | `string` | `"upserted"` or `"removed"`. |
| Namespace | `namespace` | `string` | Decoded namespace (e.g. `github.com/user/repo`). Always populated. |
| Name | `name` | `string` | From `ArrowMeta.Name`. Empty on `"removed"`. |
| Description | `description` | `string` | From `ArrowMeta.Description`. Empty on `"removed"`. |
| Tags | `tags` | `string[]` | From `ArrowMeta.Tags`. Null on `"removed"`. |
| UserInstalled | `user_installed` | `bool` | True for user-intent arrows; false for deps or on `"removed"`. |
| LastUsedAt | `last_used_at` | `string` | RFC3339 timestamp, omitted while the arrow has never completed an `_execute` run. Empty on `"removed"`. |
| Startable | `startable` | `bool` | True when the arrow can be started on the machine the daemon runs on, the same value `GET /v0/arrow` gives. Always present on `"upserted"`, omitted on `"removed"`. |

Clients should branch on `event` first. For `"upserted"`, upsert the payload into the local store. For `"removed"`, remove the entry by `namespace`. The non-namespace fields on a `"removed"` message carry no meaning.

`license`, `url`, `maintainers`, `credits`, `requirements`, `dependencies`, `variables`, `netbridge`, `targets`, `installed_at`, etc. are **not** projected onto the WS DTO. `last_used_at` is the one timestamp exception, so desktop clients can show recency without a REST round trip. Clients needing the rest of those fields call REST.

### 4.2 `ArrowRuntimeDTO`

| Field | JSON | Type | Notes |
|---|---|---|---|
| Namespace | `namespace` | `string` | Mapped from `ArrowRuntime.Ref` (the runtime aggregate's identity is `Ref`, which holds the same namespace string). |
| State | `state` | `string` | One of: `absent`, `installing`, `updating`, `ready`, `running`, `stopping`, `draining`, `detached`, `uninstalling`, `removed`, `outdated` (see [domain.md § ArrowState](domain.md#3-arrowstate-and-the-runtime-state-machine)). |
| ActiveRun | `active_run` | `RunRecordDTO \| null` | `omitempty` — `null` when no execution is in progress. |
| LastReturn | `last_return` | `ReturnDTO \| null` | `omitempty` — `null` when no execution has completed yet. |
| SideRun | `side_run` | `RunRecordDTO \| null` | `omitempty` — the method that runs beside the running arrow. |
| LastSideReturn | `last_side_return` | `ReturnDTO \| null` | `omitempty` — how the last of those ended. |

`settling` (an update that has not committed yet) is a REST-only field of `GET /v0/runtime[/{ns}]`: WebSocket events do not carry it, so idle decisions must use the REST runtime read ([http-api.md](http-api.md)).

**`RunRecordDTO`** (active execution):

| Field | JSON | Type | Notes |
|---|---|---|---|
| Method | `method` | `string` | `_install`, `_execute`, `_stop`, `_uninstall`, `_update`, or a custom method. |
| PID | `pid` | `int` | `omitempty` — set after `runtime.pid_recorded`. |
| Variables | `variables` | `map[string]string` | `omitempty` — resolved variables for this run. |
| Steps | `steps` | `StepProgressDTO[]` | `omitempty` — current step progress. |
| StepsSkipped | `steps_skipped` | `bool` | `omitempty` — a stop whose steps couldn't be run ([vault.md §7](vault.md)). |
| Surface | `surface` | `SurfaceDTO \| null` | `omitempty`, `{mode, path, ready}` of the interface the run opened; the served directory is never exposed. See [surface.md](surface.md). |

**`ReturnDTO`** (last completed execution):

| Field | JSON | Type | Notes |
|---|---|---|---|
| ExecutionID | `execution_id` | `string` | `omitempty` — the run this return ended. Two returns of one method are the same run exactly when their IDs match; empty for a return recorded before returns carried one. A client waiting for the run it just started compares against the return it read before starting it. |
| JobID | `job_id` | `string` | `omitempty` — the download job the run belonged to ([http-api.md §6.8](http-api.md)), also on a dependency that job installed. A run without a job has none, so after another run ended it is gone. |
| Method | `method` | `string` | Method that completed. |
| Outcome | `outcome` | `string` | `success`, `failed`, `cancelled`, or `unknown` for a process Core couldn't see the end of. |
| Variables | `variables` | `map[string]string` | `omitempty`. |
| Steps | `steps` | `StepProgressDTO[]` | `omitempty` — final step states. |
| StepsSkipped | `steps_skipped` | `bool` | `omitempty` — as in the run it ended. |

**`StepProgressDTO`**:

| Field | JSON | Type | Notes |
|---|---|---|---|
| Index | `index` | `int` | |
| Status | `status` | `string` | `pending`, `running`, `completed`, `failed`. |
| Title | `title` | `string` | Extracted by re-marshalling the underlying `Step` and reading its `title` JSON field. |
| Type | `type` | `string` | `run`, `fetch`, `signal`, `dependencies`, etc. — from `Step.Type()`. |
| Error | `error` | `string \| null` | `omitempty`. |
| Output | `output` | `string` | `omitempty` — the last lines a failed `run` step printed. |

### 4.3 `collectionEventDTO`

Every collection channel message is a `collectionEventDTO` — a single struct that wraps `QuiverDTO` with an `event` discriminant.

| Field | JSON | Type | Notes |
|---|---|---|---|
| Event | `event` | `string` | `"upserted"` or `"removed"`. |
| Namespace | `namespace` | `string` | Always populated. |
| Name | `name` | `string` | From `Collection.Meta.Name`. Empty on `"removed"`. |
| Description | `description` | `string` | From `Collection.Meta.Description`. Empty on `"removed"`. |
| Tags | `tags` | `string[]` | From `Collection.Meta.Tags`. Null on `"removed"`. |
| Followed | `followed` | `bool` | False on `"removed"`. |

The underlying Go type wrapping the WS payload is named `collectionEventDTO` (embedding `QuiverDTO`, which retains the legacy name in code; the domain type is `Collection`). Clients should branch on `event` first — same pattern as arrows.

---

## 5. Event-to-Push Mapping

The mapping is implemented in two places: the arrow repository's own subscribers (`RegisterReactions` in `internal/app/repositories/arrow/internal/reactions.go`), and runtime + collection projections in `internal/app/repositories/hub_projections.go`'s `RegisterHubProjections`.

### Arrow catalog feed — `Asynx[Arrow]`

| Event topic | Where wired | Push | `event` field |
|---|---|---|---|
| `arrow.added.*` | catalog projection | `arrowEventDTO` | `"upserted"` |
| `arrow.retargeted.*` | catalog projection | `arrowEventDTO` with `replaces` | `"upserted"` |
| `arrow.advanced.*` | catalog projection | `arrowEventDTO` | `"upserted"` |
| `arrow.manifest_refreshed.*` | catalog projection | `arrowEventDTO` | `"upserted"` |
| `arrow.installed.*`, `arrow.uninstalled.*` | catalog projection | `arrowEventDTO` | `"upserted"` |
<<<<<<< HEAD
| `arrow.available_checked.*`, `arrow.stars_checked.*`, `arrow.measured.*`, `arrow.app_recorded.*`, `arrow.user_installed.*`, `arrow.last_used.*` | catalog projection | `arrowEventDTO` | `"upserted"` |
=======
| `arrow.available_checked.*`, `arrow.stars_checked.*`, `arrow.measured.*`, `arrow.user_installed.*`, `arrow.last_used.*`, `arrow.dropped.*`, `arrow.needed.*` | catalog projection | `arrowEventDTO` | `"upserted"` |
>>>>>>> 0bde1c23
| `OnForget(Arrow)` | catalog projection | `arrowEventDTO` | `"removed"` |

The broadcast is gated on the read-model write — if it fails, no broadcast fires.

### Runtime feed — `Asynx[ArrowRuntime]`

| Event topic | Repository hook | Push |
|---|---|---|
| `runtime.begun.*` | `OnRuntimeBegun` | `ArrowRuntimeDTO` |
| `runtime.ended.*` | `OnRuntimeEnded` | `ArrowRuntimeDTO` |
| `runtime.inherited.*` | `OnRuntimeInherited` | `ArrowRuntimeDTO` |
| `runtime.recovered.*` | `OnRuntimeRecovered` | `ArrowRuntimeDTO` |
| `runtime.detached.*` | `OnRuntimeDetached` | `ArrowRuntimeDTO` |
| `runtime.pid_recorded.*` | `OnRuntimePIDRecorded` | `ArrowRuntimeDTO` |
| `runtime.outdated.*` | `OnRuntimeOutdated` | `ArrowRuntimeDTO` |
| `runtime.outdated_cleared.*` | `OnRuntimeOutdatedCleared` | `ArrowRuntimeDTO` |
| `runtime.step_advanced.*` | `OnRuntimeStepAdvanced` | `ArrowRuntimeDTO` |
| `runtime.side_begun.*`, `runtime.side_advanced.*`, `runtime.side_ended.*` | `OnSideChanged` | `ArrowRuntimeDTO` |

`runtime.step_advanced` is the highest-frequency event — fires twice per wizard step (pending → running, running → completed/failed).

### Download feed — `Asynx[downloadjob.Queue]`

| Source | Repository hook | Push | `event` field |
|---|---|---|---|
| `download.*.local` | `OnChanged` | `QueueEventDTO` | `"queue"` |
| the bytes of the current download, no event | `OnProgress` | `ProgressDTO` | `"progress"` |

### Collection feed — `Asynx[Collection]`

| Event topic | Repository hook | Push | `event` field |
|---|---|---|---|
| `collection.followed` | `OnCollectionFollowed` | `collectionEventDTO` (full aggregate) | `"upserted"` |
| `OnForget(Collection)` | `OnCollectionUnfollowed` | `collectionEventDTO` (namespace only) | `"removed"` |

Note: `collection.followed` is a single literal topic (not pattern-based), because the FollowCollection command uses a fixed event name. Unfollow flows through asynx's `OnForget` hook.

---

## 6. Connection Lifecycle

### 6.1 Handshake

```mermaid
sequenceDiagram
    autonumber
    participant Client
    participant Gin as Gin Router
    participant Dispatch as dispatch()
    participant Broadcaster as ws.Broadcaster
    participant Upgrader as gorilla.Upgrader

    Client->>Gin: GET /v0/arrow/{ns}\nUpgrade: websocket
    Gin->>Dispatch: route handler
    Dispatch->>Dispatch: c.GetHeader("Upgrade") == "websocket"
    Dispatch->>Broadcaster: forward to WS handler
    Broadcaster->>Upgrader: Upgrade(Writer, Request)
    alt upgrade fails
        Upgrader-->>Client: 400 Bad Request
    else upgrade ok
        Upgrader-->>Client: 101 Switching Protocols
        Broadcaster->>Broadcaster: BuildPredicate(ns, filters)
        Broadcaster->>Broadcaster: register filteredClient
        Broadcaster->>Broadcaster: spawn writePump goroutine
        Broadcaster->>Broadcaster: enter readPump loop
    end
```

Dispatching:
- Arrow, Collection and Runtime routes use `dispatch(rest, ws)` — the same path serves REST GET when the request has no `Upgrade: websocket` header, and WS when it does.
- `GET /v0/runtime/{ns}/output` does the same, and streams from the file instead of a broadcaster.

Failure responses:

| Condition | Response |
|---|---|
| `Upgrade` header missing on a WS-only route, or upgrade negotiation fails | `400 Bad Request` |
| Path doesn't match any registered route | `404 Not Found` (Gin default) |

There is no `404` for "namespace not found" — the namespace path parameter is treated as a glob and matched against pushed events at runtime, so unknown namespaces simply receive nothing. The output channel is the exception (§3.5).

### 6.2 Steady State

The server pushes JSON text frames whenever events arrive. Clients send nothing useful — `readPump` reads incoming frames purely to detect close events and pong activity. Any payload sent by the client is discarded.

### 6.3 Heartbeat

Defined in `internal/api/ws/client.go`:

| Constant | Value | Role |
|---|---|---|
| `pingInterval` | 30 s | `writePump` ticker — sends ping frames. |
| `pongTimeout` | 60 s | `readPump` deadline — extended on pong, expires connection if silent. |
| `writeTimeout` | 10 s | Per-frame write deadline. |
| `sendBuffer` | 64 | Per-client send channel capacity. |

`SetPongHandler` resets the read deadline by `pongTimeout` whenever a pong arrives. If 60 s elapses with no pong (and no other client traffic), `NextReader` errors and `readPump` returns, triggering teardown.

### 6.4 Disconnect & Reconnect

Either side may close. Termination paths:
1. Client closes — `readPump.NextReader` errors, returns.
2. Pong timeout — `readPump` read deadline expires, returns.
3. Server-side write error or push frame failure — `writePump` returns, deferred `conn.Close()` runs.

After `readPump` returns, the broadcaster `Handle` removes the client from its map and closes `cl.done`, which signals `writePump` to exit.

There is no reconnection protocol. Clients reconnecting must:
1. Fetch current state via REST (`GET` endpoints).
2. Re-establish the WebSocket connection.

This pattern ensures missed events during the disconnect window are reconciled by the REST snapshot.

---

## 7. Hub Semantics

### 7.1 Two-tier hub

The hub is split across two packages so the app layer can broadcast without importing the API layer:

| Type | Location | Role |
|---|---|---|
| `apphub.WebSocketHub` (interface) | `internal/app/hub/hub.go` | Three methods: `BroadcastArrow(ArrowEvent)`, `BroadcastArrowRuntime(ArrowRuntime)`, `BroadcastCollection(CollectionEvent)`. App-layer projections depend on this interface. |
| `apphub.Hub` (struct) | `internal/app/hub/hub.go` | Implements `WebSocketHub`. Holds a slice of `Subscriber`s under an `RWMutex`. Fans broadcasts out to every registered subscriber. |
| `apphub.Subscriber` (interface) | `internal/app/hub/hub.go` | Three methods: `PushArrow(ArrowEvent)`, `PushArrowRuntime(ArrowRuntime)`, `PushCollection(CollectionEvent)`. Implemented by each API version's WS handler. |
| `apphub.ArrowEvent` | `internal/app/hub/hub.go` | Embeds `domain.Arrow` with a `CatalogEventKind` (`CatalogUpserted` / `CatalogRemoved`). Carries the semantic distinction between catalog mutations and deletions. |
| `apphub.CollectionEvent` | `internal/app/hub/hub.go` | Embeds `domain.Collection` with a `CatalogEventKind`. Same pattern as `ArrowEvent`. |
| `api.Hub` / `api.WSVersion` | `internal/api/hub.go` | Type aliases for `apphub.Hub` and `apphub.Subscriber` so api-layer wiring code can refer to them by their api-layer names. `api.NewHub()` returns an `*apphub.Hub`. |

Fan-out: when a projection calls `hub.BroadcastArrow(ArrowEvent{Kind: CatalogUpserted, Arrow: ...})`, the hub iterates its subscribers under `RLock` and invokes `PushArrow(evt)` on each. `v0/ws.Handler.PushArrow` forwards to the underlying `apiws.Broadcaster[apphub.ArrowEvent]`, which serializes to `arrowEventDTO` and routes per-channel.

### 7.2 Per-version broadcaster

Each version's `Handler` (today only `v0/ws.Handler`) wraps three `apiws.Broadcaster[T]` instances — one per aggregate — defined by a `StreamDef[T]`:

| `StreamDef` field | Purpose |
|---|---|
| `Namespace(T) string` | Extracts the aggregate's identity for path-glob matching. |
| `Serialize(T) ([]byte, error)` | Marshals the event to its versioned DTO via `dto.ArrowEventDTOFrom` / `dto.CollectionEventDTOFrom`. |
| `Filters []FilterDef[T]` | Optional query-parameter filters (only Arrow has one — `user_installed`). |

The Arrow broadcaster is `Broadcaster[apphub.ArrowEvent]` and the Collection broadcaster is `Broadcaster[apphub.CollectionEvent]`. The `Serialize` function for each switches on `Kind` to produce the correct `arrowEventDTO` or `collectionEventDTO`.

`BuildPredicate` composes the path-glob test (`path.Match` over `c.Param("ns")`) with the active filters into a single predicate. Each connected client carries its own predicate; on every push, the broadcaster evaluates each client's predicate and writes the serialized payload only to those that match.

### 7.3 Slow-consumer policy

Each client has a `send chan []byte` of capacity 64. `Push` performs a non-blocking send, and what a full buffer does is set per stream by `StreamDef.Overflow`:

| Channel state | `OverflowDrop` (arrow, runtime, collection) | `OverflowDisconnect` (discovery, downloads) |
|---|---|---|
| Buffer space available | Frame queued for `writePump`. | Frame queued for `writePump`. |
| Buffer full | Frame dropped and logged at warn level. | Client closed with `1013`; reconnect replays. |

The broadcaster never blocks on a slow client. Drop suits streams whose next event supersedes the lost one and whose clients reconcile via REST. Disconnect suits streams that can replay what a client missed.

`StreamDef` also carries three optional hooks for such streams: `Replay(key)` (what the key already emitted), `Seq(event)` (per-key ordering, used to stitch replay to live frames) and `Done(key)` (a channel that, once closed, flushes the subscriber and closes with `1000`).

### 7.4 Mid-connection lifecycle

Connections survive arbitrary domain-state changes:

- **Namespace deletion (Arrow forgotten)** — the `OnForget` hook fires a broadcast with `Kind: CatalogRemoved`, producing an `arrowEventDTO` with `event: "removed"`. Clients use this to remove the entry from their local store without re-fetching. Clients connected to the now-defunct namespace channel keep the connection open; they simply receive no further messages until a new aggregate matching the glob appears.
- **Namespace creation** — clients already connected to a glob (e.g. `/v0/arrow/github.com/user/*`) automatically begin receiving pushes for newly-added matching arrows; no reconnect needed.
- **Slow consumer** — see § 7.3. Connection stays alive; messages drop.
- **Server shutdown** — connections close at the TCP level; clients re-fetch via REST and reconnect.

---

## 8. Event Fan-out Diagram

```mermaid
sequenceDiagram
    autonumber
    participant Cmd as Asynx command\n(e.g. AdvanceStep)
    participant Asynx as Asynx[ArrowRuntime]
    participant Proj as repositories.RegisterHubProjections
    participant Hub as apphub.Hub
    participant V0 as v0/ws.Handler
    participant BR as Broadcaster[ArrowRuntime]
    participant C1 as Client A\n(/v0/runtime)
    participant C2 as Client B\n(/v0/runtime/github.com%2Fuser%2Fcs2)
    participant C3 as Client C\n(/v0/runtime/other%2Fns)

    Cmd->>Asynx: Send → emits runtime.step_advanced.github.com/user/cs2
    Asynx->>Proj: invoke OnRuntimeStepAdvanced subscriber
    Proj->>Hub: hub.BroadcastArrowRuntime(rt)
    Hub->>V0: PushArrowRuntime(rt)
    V0->>BR: Broadcaster.Push(rt)
    BR->>BR: serialize → ArrowRuntimeDTO JSON
    BR->>BR: evaluate each client's predicate
    BR->>C1: predicate(rt) = true → enqueue
    BR->>C2: predicate(rt) = true → enqueue
    BR-xC3: predicate(rt) = false → skip
```

---

## 9. Open Questions

| # | Question | Default if unresolved |
|---|---|---|
| 1 | Should `runtime.step_advanced` pushes be throttled/coalesced server-side? | No throttling in v0 — clients accept high-frequency pushes or rely on the slow-consumer drop policy. |
| 2 | Should the unfollow `QuiverDTO` carry a `removed: true` flag instead of being a sentinel with empty meta? | Resolved — all arrow and collection messages now carry an `event` field (`"upserted"` / `"removed"`). Clients branch on `event`, not on empty meta. |
| 3 | Should there be a `ws://host/v0/collection/{namespace}/arrows` endpoint scoping arrow events to a collection's arrow list? | No in v0 — clients connect to per-arrow channels or filter client-side. |
| 4 | Maximum connections per client / total? | No limit in v0. |
| 5 | Authentication / origin enforcement? | None in v0 — `CheckOrigin` returns true for all origins. |
