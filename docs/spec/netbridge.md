# Quiver — Netbridge

Related specs: [domain.md](domain.md) · [manifests/v0/arrow.md](manifests/v0/arrow.md) · [usecases.md](usecases.md) · [subscriptions.md](subscriptions.md) · [architecture.md](architecture.md)

## 1. Purpose

Netbridge holds two facts about a port of an arrow, and keeps them apart:

| Fact | Lasts | Set by |
|---|---|---|
| **Reserved** — the number belongs to the arrow | As long as the arrow's runtime lives | `Reserve` |
| **Open** — the router sends traffic from the internet to it | As long as the run that needs it goes on | `Expose` |

Reserving never talks to the router. A port is opened when the run whose steps use it has begun, asked for again while that run goes on, and closed when the run has ended, however it ended.

Ports are grouped by an opaque `owner`. The app layer passes the arrow's namespace; Netbridge doesn't interpret it.

The package lives at `internal/engine/netbridge`. `internal/engine/container.go` builds one per process, over the event store `events/netbridge.db`.

---

## 2. Public Interface

Defined in `netbridge.go`:

| Method | What it does |
|---|---|
| `Reserve(ctx, owner, []PortRequest) error` | Gives each named port a number, unless the owner already has one under that name. The router isn't asked. One request that fails doesn't stop the others; the errors are joined. |
| `Expose(ctx, owner, names) error` | Makes the open ports of the owner exactly the ones named: opens those, closes the rest. Calling it again with the same names changes nothing. An empty list closes everything. |
| `Release(ctx, owner) error` | Closes and gives up every port of the owner. |
| `Ports(ctx, owner) ([]ReservedPort, error)` | What the owner holds, by number. `Open` is true only while the router has said yes and the lease it granted hasn't run out. |
| `Reassign(ctx, from, to) error` | Moves every port of one owner to another, with its number, its name and whether it is open. The router isn't asked: nothing changes for it. |
| `Forwards() bool` | Whether this Quiver opens ports at all (`netbridge.enabled`). |
| `StartRenewal(ctx)` / `StopRenewal(ctx) error` | Start and stop asking the router again for every open port. Starting twice is one renewal, and one that was stopped doesn't start again; stopping interrupts the round in progress and waits until it has ended, for as long as its context lasts. |
| `Shutdown(ctx) error` | Stops the renewal, drains the aggregates and closes the read model it opened. Ports stay open on the router: an arrow outlives Core. |

A router that refuses is never an error of `Expose` or `Release`: it is logged, and shows as `Open: false` in `Ports`. What they return is a failure to read or record.

---

## 3. Domain Models

From `internal/domain/netbridge`:

| Type | Fields | Notes |
|---|---|---|
| `Protocol` | `tcp`, `udp`, `tcp/udp` | `tcp/udp` is two mappings and two binds. |
| `PortDef` | `Name`, `Protocol`, `Default`, `Required` | What the manifest declares. `Default` 0 means no preference. `Validate()` checks name, range and protocol; unique names are checked by the manifold ruleset (`ruleset/arrow/netbridge.go`). |
| `PortRequest` | `Name`, `Protocol`, `Preferred` | One port to reserve. |
| `ReservedPort` | `Name`, `Protocol`, `Number`, `Open` | One port as it is now. |

`PortAllocation` (`internal/ports/port_allocation.go`) is the aggregate, private to the engine:

| Field | Notes |
|---|---|
| `Port` | The number, and the aggregate's ID. |
| `Protocol` | |
| `OwnerKey` | |
| `Name` | The name in the manifest. Empty on a port an earlier Quiver allocated, until its owner reserves that number under a name. |
| `Open` | Whether the port should be open. It is recorded **before** the router is asked, so a Core that dies in between finds the port at the next start and closes it. |

---

## 4. Which ports a run opens

The app layer decides, with `methodports.MethodPorts(arrow, target, method)` in `internal/domain/methodports`:

| Method | Reserves | Opens |
|---|---|---|
| `_execute` | Every declared port, except one that a custom method names and the steps of install, update and execute don't | The same |
| A custom method | The ports its steps name | The same |
| `_install`, `_update`, `_stop`, `_uninstall` | The ports their steps name, to write them into a file for example | None |

A program can learn its port from a file that install wrote, and then no step of execute shows it. So a port belongs to `_execute` unless it is clearly only for a custom method.

The same function gives the reservation, the ports a run records and opens, and the ports its consent names. So no run can open a port its consent doesn't name.

---

## 5. Reserving

```mermaid
flowchart TD
    A[Reserve owner, requests] --> B{Owner holds this name?}
    B -- Yes, same protocol or open --> C[Kept as it is]
    B -- Yes, another protocol --> D[Given up, and asked again with the same number]
    B -- No --> E{Owner holds the preferred number without a name?}
    E -- Yes --> F[It gets the name]
    E -- No --> G{Preferred number free?}
    G -- Yes --> H[AllocatePort]
    G -- No --> I[Next free number in the configured range]
    I --> H
    D --> G
```

A number is free when the read model doesn't know it and the operating system lets Netbridge bind it, with TCP, UDP or both. A bind that fails means "in use" and isn't reported.

Before a free number is claimed its aggregate is read. If that one is already claimed, the read model has missed it: it is saved there and the search goes on. After 64 of those in one call the answer is `ErrNoPortAvailable`.

One lock covers reserving, and each command's projection is awaited before the next is sent. Without that, the second port of an arrow could be given the number the first has just taken.

---

## 6. Opening and closing

| Moment | Order |
|---|---|
| Opening | Record `OpenPort`, then ask the router |
| Closing | Ask the router, then record `ClosePort` |

In both orders a port the router may have open is recorded as open. When Core dies in the middle, the next start finds it and settles it again.

`internal/router` talks to the router:

- It looks for one when the first port has to be opened or closed, never at start: a Quiver whose arrows need no ports asks nothing of the network. Each protocol has 5 seconds to answer. When none was found it looks again the next time; one that was found is kept, unless the search was cut short.
- **Open** asks each protocol in order and stops at the first that says yes. It remembers until when the router said the port stays open, counted from the moment before it asked, on the wall clock: a computer that slept has lost its leases too.
- **Close** asks every protocol, because the one that opened the port may have been another process.
- One exchange, over all protocols, has 20 seconds.
- The router is asked one thing at a time, in the order it was told. Whoever asks stops waiting as soon as its context ends. NAT-PMP can't be interrupted, so an exchange that was given up may go on for up to 3 seconds more. The next one waits for it, so a port that is closed can't be opened again by an older request. `Shutdown` waits for it too.
- What a context ended before it was done is never recorded as done: a port whose closing was interrupted stays recorded as open.

A lock covers opening, closing, moving and releasing, so a renewal can't open a port again that is just being closed. Reserving has a lock of its own and never waits for a router.

### Protocols

`internal/strategies`, in the order they are asked:

| Strategy | File | Found when | Mapping |
|---|---|---|---|
| UPnP | `upnp.go` | A gateway answers with a WAN connection | `AddPortMapping` with the lease, in whole seconds. A router that only takes permanent mappings refuses it. |
| NAT-PMP | `natpmp.go` | The default gateway answers `GetExternalAddress` | `AddPortMapping` with the lease. A router may hand out another external port than the one asked for: that mapping is given back and counts as refused, because the arrow would be told a number that doesn't reach it. |

`tcp/udp` is two mappings, and both must succeed. A port that somebody opened on the router by hand isn't detected.

NAT-PMP exchanges have 3 seconds each: the library's own retries take about two minutes on a gateway that doesn't speak it.

---

## 7. Renewal

`internal/renewal` asks again for every port recorded as open: once when it starts, and then each half lease. That keeps a lease from running out, gives a port back to a router that restarted and forgot it, and opens the ones a router refused before.

The app layer starts it after the ports of runs that ended with the last Core have been closed, so the first round can't open them again. It is stopped first thing at shutdown.

### Shutdown

A phase of the shutdown gets a share of the time, about 1.4 seconds for the whole runtime repository. No wait here takes all of what its phase has left (`shutdown.Share`), so the event stores after it can still drain:

| Wait | Has | If the router doesn't answer |
|---|---|---|
| `app.Container` for the renewal | A quarter | The round is interrupted, and `Shutdown` waits for it again |
| `exposure.Stop` for the ports of the runs that just ended | Half | They are interrupted, and it waits until they have ended |
| `Shutdown`, first for the renewal, then its own aggregate, then the router | A quarter for each of the two waits | The aggregate has drained by then |

What wasn't closed is still recorded as open, and is closed at the next start.

A Core that dies leaves its ports open for at most one lease. The next start closes them earlier.

---

## 8. Persistence

The aggregate is keyed by the number. Every command snapshots.

| Command | Refused when | Event |
|---|---|---|
| `AllocatePort{Port, Protocol, OwnerKey, Name}` | The number is claimed | `port.Allocated` |
| `OpenPort{Port}` | Not claimed, or open | `port.Opened` |
| `ClosePort{Port}` | Not claimed, or closed | `port.Closed` |
| `ReassignPort{Port, OwnerKey, Name}` | Not claimed | `port.Reassigned` |
| `DeallocatePort{Port}` | Not claimed | `port.Deallocated` |

`internal/projections` follows `port.*`: `port.Deallocated` deletes the row and every other event saves it. The row lives in the events database itself when that is SQLite (`bind.Host`), so it is readable the moment `Send` returns, and a write that fails drops the event with it. With an injected or in-memory store it is an ordinary subscription.

`store.PortStore` adds `FindByPort`, `FindByOwner` and `FindByName` to the generic store. Production uses `NewPortHosted`, which also copies in the rows an earlier release kept in `store/netbridge_ports.db`. `NewPortSQLite` and `NewPortMemory` are for a builder without a hosted event store, and for tests.

---

## 9. How the app layer uses it

| Moment | What happens |
|---|---|
| A manifest is read | The ruleset checks each `PortDef` and that names are unique. |
| A method is assembled | `Reserve` for the ports this method uses. The manifest's `default` is preferred, or the number the caller gave for that name. Then every reserved port of the arrow is a variable of the steps, with its number. A port that is `required` and has no number stops the start; others are skipped and logged. |
| A run has begun, or ended | `Expose` with the ports that the runtime row says are open, by `runtime/internal/exposure`. It reads the row at that moment instead of trusting the event, so events that arrive late or twice can't leave a port open. |
| A method runs beside nothing, or fails, is stopped or killed | The same: its end closes what it opened. |
| Core starts | After the rows are recovered, `Expose` for every arrow Core knows: a run that ended with Core has none. Then renewal starts. An arrow that still runs (`detached`) keeps its ports. |
| Core shuts down | Renewal stops, and the runs that end with Core close their ports. An `execute` that outlives Core keeps them. |
| Uninstall | Nothing: the numbers stay with the arrow, so a reinstall gets the same ones. |
| The runtime is forgotten (Reset, or the arrow is removed) | `Release`. When it fails the runtime isn't forgotten, so it can be tried again. |
| An arrow becomes another row | `Reassign`. |

An arrow never waits for a router. Everything in `exposure` happens beside the run, and a router that is slow or gone delays neither a start nor Core's own start.

---

## 10. Configuration

| Key | Default | Effect |
|---|---|---|
| `config.netbridge.enabled` | `true` | Off: numbers are still reserved, nothing is ever opened, no router is looked for, and no method asks for internet access. |
| `config.netbridge.ephemeral_port_start` | `49152` | First number of the range that is searched. |
| `config.netbridge.ephemeral_port_end` | `65535` | Last number of that range. |
| `config.netbridge.lease` | `1h` | How long a router is asked to keep a port open. It is asked again after half of it. |

They are read when Netbridge is built, so a change needs a restart.

The builder (`builder.go`) needs an event store and a snapshot store. The rest is optional: `WithDatabasePath`, `WithStore`, `WithStrategies`, `WithForwarding`, `WithEphemeralPortRange`, `WithLease`, `WithRenewalTicks` and `WithClock`. The last four replace configuration and time in tests.

---

## 11. Errors

| Error | When |
|---|---|
| `ErrNoPortAvailable` | No number in the range is free. |
| `ErrPortOutOfRange` | The preferred number is outside 1–65535. |
| `ErrBuildFailed` | A store is missing, or the aggregate can't be built. |

`router.ErrRefused` and `strategies.ErrOtherPort` stay inside the engine: they are logged.

---

## 12. Package layout

```
internal/engine/netbridge/
├── netbridge.go       # The interface and its implementation
├── builder.go         # Construction and defaults
├── allocation.go      # Which number is free
├── errors.go
└── internal/
    ├── ports/         # PortAllocation, the aggregate
    ├── commands/      # allocate, open, close, reassign, deallocate
    ├── projections/   # port.* → the read model
    ├── store/         # PortStore: hosted, SQLite, memory
    ├── router/        # Finds a router, opens and closes, remembers until when
    ├── renewal/       # Asks again, each half lease
    ├── strategies/    # UPnP and NAT-PMP
    └── mocks/
```

Tests never reach a router. The engine's own tests pass `WithStrategies` fakes, other packages use `internal/mocks.Netbridge`, and the integration kit turns forwarding off in its home and refuses to run otherwise.

---

## 13. Invariants

- A port is open only while a run that names it goes on, or for one lease after Core died.
- A port the router may have open is recorded as open.
- Opening or closing never fails a run.
- A number stays with its arrow, under its name, for as long as the arrow's runtime lives.
- No method opens a port its consent doesn't name.
