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
| `Reserve(ctx, owner, []PortRequest) error` | Gives each named port a number. Without a number from the person a name keeps the one it has. With one the reservation moves to it. When a number a person gave, or the one a name keeps, can't be had, the whole call is refused with a `PortTakenError` before anything has changed. The router isn't asked. Any other request that fails doesn't stop the rest; the errors are joined. |
| `CheckNumbers(ctx, owner, []PortRequest) error` | Whether `Reserve` could give the numbers these requests choose. It changes no reservation, and it doesn't try a number the owner holds: the program that listens on it may be the owner's own. |
| `Expose(ctx, owner, names) error` | Makes the open ports of the owner exactly the ones named: opens those, closes the rest. Calling it again with the same names changes nothing. An empty list closes everything. The router is asked to close all of them at once, so one that has vanished is waited for only once, and then to open one after another. It returns when the router has answered, or when its context ends. |
| `Release(ctx, owner) error` | Gives up every port of the owner. The ones that are open are closed afterwards; the caller doesn't wait for the router. |
| `Ports(ctx, owner) ([]ReservedPort, error)` | What the owner holds, by number. `Open` is true only while the router has said yes and the lease it granted hasn't run out. |
| `Reassign(ctx, from, to) error` | Moves every port of one owner to another, with its number, its name and whether it is open. The router isn't asked: nothing changes for it. |
| `Forwards() bool` | Whether this Quiver opens ports at all (`netbridge.enabled`). |
| `StartRenewal(ctx)` / `StopRenewal(ctx) error` | Start and stop asking the router again for every open port. Starting twice is one renewal, and one that was stopped doesn't start again; stopping interrupts the round in progress and waits until it has ended, for as long as its context lasts. |
| `Shutdown(ctx) error` | Stops the renewal and every question to a router, drains the aggregates and closes the read model it opened. Ports stay open on the router: an arrow outlives Core. |

A router that refuses is never an error of `Expose` or `Release`: it is logged, and shows as `Open: false` in `Ports`. What they return is a failure to read or record, or `ErrStopped` after `Shutdown`.

---

## 3. Domain Models

From `internal/domain/netbridge`:

| Type | Fields | Notes |
|---|---|---|
| `Protocol` | `tcp`, `udp`, `tcp/udp` | `tcp/udp` is two mappings and two binds. |
| `PortDef` | `Name`, `Protocol`, `Default`, `Required` | What the manifest declares. `Default` 0 means no preference. `Validate()` checks name, range and protocol; unique names are checked by the manifold ruleset (`ruleset/arrow/netbridge.go`). |
| `PortRequest` | `Name`, `Protocol`, `Preferred`, `Chosen` | One port to reserve. `Preferred` is tried first and may be replaced by another number. `Chosen` is the number a person gave: it is this one or none. 0 means not given, for both. |
| `PortTakenError` | `Name`, `Number`, `NotClosedYet` | A number that can't be had: a person gave it, or the name holds it and another program listens on it. `NotClosedYet` says that nobody else has it: the owner opened it for another protocol, and the router hasn't closed that yet. |
| `ReservedPort` | `Name`, `Protocol`, `Number`, `Open` | One port as it is now. |

`PortAllocation` (`internal/ports/port_allocation.go`) is the aggregate, private to the engine:

| Field | Notes |
|---|---|
| `Port` | The number, and the aggregate's ID. |
| `Protocol` | |
| `OwnerKey` | |
| `Name` | The name in the manifest. Empty on a number its owner gave up while the router still had it open, and on a port an earlier Quiver allocated, until its owner reserves that number under a name. `Ports` leaves nameless ones out. |
| `Open` | Whether the router may have the port open. It is recorded **before** the router is asked, so a Core that dies in between finds the port at the next start and closes it. |

Which numbers a run **needs** is a third fact, and it is only in memory: `Expose` sets it. A port that is recorded as open and that no run of this process needs is closed. So a Core that starts closes what the last one left open, without a list of who left it.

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

What a run *uses* and what it *opens* are two facts. What it uses is what `MethodPorts` says. What it opens is on the row, as `Ports` of the run, and `ArrowRuntime.Ports()` gives those of every run of the arrow; it is empty for the lifecycle methods, when `netbridge.enabled` is off and for an app opened outside Quiver. A port keeps its number while a run uses it or has it open, so a manifest that changes under a running arrow doesn't move a port the run has open.

A port the method doesn't use is reserved too when the person gave it a number: the run is told that number, but doesn't open it.

---

## 5. Reserving

The number a run is told and the number that is opened are always the same, because both are the reservation.

```mermaid
flowchart TD
    A[Reserve owner, requests] --> B{Can every number that a person gave, or that a name keeps, be had?}
    B -- No --> X[PortTakenError, nothing has changed]
    B -- Yes --> C[The names with a given number leave their old one and get it]
    C --> E{Owner holds this name?}
    E -- Yes --> K[Kept as it is]
    E -- No --> H{Preferred number can be had?}
    H -- Yes --> I[The name gets it]
    H -- No --> J[Next number of the range that can be had]
    J --> I
```

A number a name holds never moves without a number from the person. The person may have written it in the arrow's own files, in the settings of a friend's game or in a router, and Quiver can't change it there. So when another program listens on it, the run is refused and says which number it is. The person closes that program, or gives another number. A manifest that changes the protocol of a port keeps its number too: the reservation gets the new protocol, once the router has closed the number for the old one. Until then the run is refused, and the refusal says so (`NotClosedYet`). An update stops the arrow itself, so it waits for that answer before it goes on (§9). With forwarding off no router is ever asked to close it, so then it isn't waited for.

That wait can last. Quiver counts a number as closed when a router says so, or when Core has seen the whole lease go by. On another network, or with a router that can't be asked, and with Core never on for a whole lease, neither happens. Another number from the person is the way out.

All the numbers are looked at before anything changes, so two names of one arrow can change numbers with each other, and a refused call leaves every reservation as it was. The person's numbers are given out before any default.

A number can be had when both are true:

- **Nobody holds it.** The owner itself may: under the same name, under no name, or under a name that leaves it in this call. A number that is still open for another protocol is held until it is closed.
- **No program listens on it.** `listening.go` tries to listen, with TCP, UDP or both. It tries every address family and the local addresses by themselves, because macOS lets a program listen on all addresses while another one listens on `0.0.0.0` or `127.0.0.1` only. An address on which not even a free port can be had, like IPv6 on a computer without it, says nothing about the number. Neither does one that needs more rights: macOS refuses `127.0.0.1:80` to an ordinary user, but not port 80 on all addresses, and Linux refuses every number below 1024. For TCP `listening.go` then connects to that address on this computer: when something answers, the number is in use. For UDP there is nothing to ask, because a program that gets a datagram doesn't have to answer. So a UDP number below 1024 that another program uses isn't found on Linux, and the arrow's own program fails on it.

A number nobody asked for must also be one Quiver itself could listen on, on all addresses. So where a port below 1024 needs more rights, a default of 80 becomes another number, but a person who gives 80 gets it: the program may have the rights Quiver doesn't have.

A number that a run needs isn't tried: the program that listens on it is the arrow's own. Its name keeps it.

Before a number is judged free its aggregate is read. If that one is claimed, the read model has missed it: it is saved there first.

A number that is given up while the router may have it open loses its name and is closed. Only then can anyone else get it. Until then its owner can take it back.

One lock covers reserving, and each command's projection is awaited before the next is sent. Without that, the second port of an arrow could be given the number the first has just taken. The lock is held for reading and recording only, never while a router is asked, so a start never waits for one.

---

## 6. Opening and closing

| Moment | Order |
|---|---|
| Opening | Record `OpenPort`, then ask the router |
| Closing | Ask the router, then record `ClosePort`, or `DeallocatePort` for a number that was given up |

In both orders a port the router may have open is recorded as open. When Core dies in the middle, the next start finds it and closes it.

`forwarding.go` settles each number by itself: it takes the number's turn (`core/turn`), reads what is recorded and needed at that moment, and then asks the router to open, to close, or nothing. So an older request can't undo a newer one, and one arrow never waits for the router's answer to another. One arrow's numbers are closed at the same time, and then opened one after another: a cheap router may drop a second question, and a port that is refused isn't asked for again before half a lease. An answer to a close that arrives when the port is needed again isn't recorded.

| The router | What happens |
|---|---|
| Refuses to open | The port stays recorded and needed, and is asked for again when it is due |
| Refuses to close, or doesn't answer | The port stays recorded as open, but is never renewed. It is asked to close again at every look (§7), and at the next start. A new router is looked for, and a warning is logged, only once in the time of a lease: a router that refuses every close would otherwise cause a search and a warning every half minute. As long as no router is known, every look does search. A gateway that stops answering in that time is looked for as well (§6). When the lease has certainly run out it counts as closed |
| Never opened it | Nothing is asked when it closes: a mapping of that number is another device's |

Whoever asks stops waiting as soon as its context ends. What a context ended before it was done is never recorded as done: a port whose closing was interrupted stays recorded as open.

`internal/router` talks to the router:

- It looks for one when the first port has to be opened or closed, never at start: a Quiver whose arrows need no ports asks nothing of the network. Each protocol has 5 seconds to answer. One that was found is kept until it refuses: when every known way refuses, it searches again and asks once more. So a router that was replaced, or got another address, is found without a restart.
- UPnP keeps the gateway its own search found (`strategies/gateways.go`), because a search takes seconds and a port that isn't closed is asked for at every look. The next question searches again when:
  - The gateway left the last one unanswered. A refusal is an answer. When the search finds it where it was and it stays silent, it is asked without another search, until the router looks for one itself.
  - This computer no longer has the address the gateway was found from.

  So a replaced router is found at the first question after one that stayed unanswered. It takes up to a lease when it was replaced while the old one was silent already, or when it has the old one's address and refuses.
- One search runs at a time, and whoever needs one meanwhile takes its answer.
- Several gateways can answer: a computer with two network cards may have two routers. The gateway asked is, among those found, the one this process opened that port at while the lease it granted runs; else the one kept from before; else the first that answered. One that left a question unanswered and is found again isn't kept while another is found. So a close goes to the router that has the mapping, and not to one that knows nothing of it. A gateway that refuses to open a port is no longer kept from before, so the next search may take another. After a restart Quiver doesn't know at which of two gateways a port was opened.
- **Open** asks each protocol in order and stops at the first that says yes. It remembers until when the router said the port stays open, counted from the moment before it asked, on the wall clock: a computer that slept has lost its leases too.
- **Close** asks every protocol, because the one that opened the port may have been another process, and each of them has to say yes.
- One try, over all protocols, has 20 seconds.

A refusal can be clear or in doubt. It is in doubt when the router didn't answer, or opened only one of two protocols (`strategies.ErrInDoubt`): the port may be open, so it is closed again later. After a clear one nothing was opened and nothing is closed.

### Protocols

`internal/strategies`, in the order they are asked:

| Strategy | File | Found when | Mapping |
|---|---|---|---|
| UPnP | `upnp.go` | A gateway answers with a WAN connection | `AddPortMapping` with the lease, in whole seconds, to the address of this computer that the gateway answered to. |
| NAT-PMP | `natpmp.go` | The default gateway answers `GetExternalAddress` | `AddPortMapping` with the lease. The router says how long it grants, which may be less. It may also hand out another external port than the one asked for: that mapping is given back and counts as refused, because the arrow would be told a number that doesn't reach it. |

`tcp/udp` is two mappings, and both must succeed.

Quiver deletes only what it made. Before a UPnP mapping is deleted it is read, and it is left alone unless it points at this computer and its description is Quiver's. A mapping that is gone is a success. Some routers don't say whose a mapping is, or don't know how to be asked. Then Quiver deletes a mapping that this process added, for that number and protocol, as long as the time the router granted for it runs and this computer is still on the network it was made on (`grants.go`): on another one the number may be another device's. A network is recognised by two addresses together, the one the gateway sees this computer at and the gateway's own (`network.go`). Two networks where both are the same can't be told apart. After a restart nothing is known about it, so it isn't deleted, and the lease ends it. The strategies are made once, when Netbridge is built, so a new search for a router forgets nothing. NAT-PMP keeps mappings apart by device itself.

Some UPnP routers only open ports for good (fault 725). Those ports stay closed: Quiver always asks for a limited time, so that nothing stays open after it is gone. The reason is logged once.

NAT-PMP exchanges have 3 seconds each: the library's own retries take about two minutes on a gateway that doesn't speak it.

---

## 7. Renewal

`internal/renewal` looks at every port recorded as open: once when it starts, and then every 30 seconds, or each half lease when that is shorter. Looking asks nothing of a router. A port is asked for only when it is due:

| The port | Due |
|---|---|
| Was opened | After half of the time the router granted, which may be less than what was asked |
| Was refused while an earlier lease still runs | After half of what is left of it |
| Was refused otherwise | After half of the lease that is asked for |
| Was refused to close | At the next look |
| Is unknown to this process | At once |

That keeps a lease from running out, gives a port back to a router that restarted and forgot it, opens the ones a router refused before, and closes the ones it refused to close. A port that no run needs is closed in the same round and never renewed. The first round of a start therefore closes everything the last Core left open.

The app layer starts it once the rows are recovered. It is stopped first thing at shutdown.

### Shutdown

A phase of the shutdown gets a share of the time, at least about 1.4 seconds for the whole runtime repository, and more when the phases before it needed less. No wait here takes all of what its phase has left (`shutdown.Share`), so the event stores after it can still drain:

| Wait | Has | If the router doesn't answer |
|---|---|---|
| `app.Container` for the renewal | A quarter | The round is interrupted, and `Shutdown` waits for it again |
| `exposure.Stop` for the ports of the runs that just ended | Half | They are interrupted, and it waits until they have ended |
| `Shutdown`, for the renewal, then for the questions still open, then its own aggregate | A quarter for each of the first two waits | They are interrupted, and the aggregate drains |

What wasn't closed is still recorded as open, and is closed at the next start.

A Core that dies leaves its ports open for at most one lease. The next start closes them earlier.

---

## 8. Persistence

The aggregate is keyed by the number. Every command snapshots. `DeallocatePort` leaves the zero value, which counts as free. It snapshots too: after a snapshot store that failed, the aggregate would otherwise be built from an older one, and a freed number would read as claimed.

| Command | Refused when | Event |
|---|---|---|
| `AllocatePort{Port, Protocol, OwnerKey, Name}` | The number is claimed | `port.Allocated` |
| `OpenPort{Port}` | Not claimed, or open | `port.Opened` |
| `ClosePort{Port}` | Not claimed, or closed | `port.Closed` |
| `ReassignPort{Port, OwnerKey, Name}` | Not claimed | `port.Reassigned` |
| `DeallocatePort{Port}` | Not claimed | `port.Deallocated` |

`internal/projections` follows `port.*`: `port.Deallocated` deletes the row and every other event saves it. The row lives in the events database itself when that is SQLite (`bind.Host`), so it is readable the moment `Send` returns, and a write that fails drops the event with it. With an injected or in-memory store it is an ordinary subscription.

`store.PortStore` adds `FindByPort`, `FindByOwner` and `FindByName` to the generic store. A projection that fails is logged. Production uses `NewPortHosted`, which also copies in the rows an earlier release kept in `store/netbridge_ports.db`. `NewPortSQLite` and `NewPortMemory` are for a builder without a hosted event store, and for tests.

---

## 9. How the app layer uses it

| Moment | What happens |
|---|---|
| A manifest is read | The ruleset checks each `PortDef` and that names are unique. |
| A method is assembled | `Reserve` for the ports this method uses. The number a person gave for that name is `Chosen`; the one of the last run, or else the manifest's `default`, is `Preferred`. Then every reserved port of the arrow is a variable of the steps, with its number, whatever the caller or an earlier run said. A number that can't be had, given or held, refuses the run with `port_taken`, before anything of it starts, its services included. A port that is `required` and has no number stops the start; others are skipped and logged. |
| `_stop` or `_uninstall` is assembled | The ports the arrow holds keep their number and aren't looked at, whatever the person gives: these methods open nothing, and a program that took a number must not keep an arrow from being removed. |
| An install or an update is asked for, and again before the steps of an update begin | `CheckNumbers` with the numbers the person gave for the ports of the manifest that will run (`runtime.Prepare`). A number that can't be had refuses the request, or ends the job; nothing is reserved, and a running arrow runs on. |
| An update has stopped the arrow | Its program is really gone then, or the stop has failed and the update is refused. So the arrow's own program is never the one that listens on a port the update needs. The ports are settled once more and the router's answer is awaited (`exposure.Settle`), for 30 seconds at most, before the target is staged. Without that the update would nearly always reserve before the router has closed a port whose protocol changes, and be refused with the arrow down. A router that doesn't answer in that time doesn't stop the update: only a changed protocol is refused then. |
| A method is assembled while the arrow runs | The ports of the program and of the method that runs keep their number, whatever the person gives: a method beside a server gets the number the server listens on. Any other number the arrow holds isn't looked at either, unless the person gives another one: whoever listens on it, the running arrow is the likely one. |
| A run has begun, or ended | `Expose` with the ports that the runtime row says are open, by `runtime/internal/exposure`: those of the arrow's run, of the method beside it, and of the run a `_stop` is ending. It reads the row at that moment instead of trusting the event, so events that arrive late or twice can't leave a port open. One arrow is settled one at a time; two arrows don't wait for each other. A row that can't be read has no open ports. |
| A run ends, fails, is stopped or killed | The same: its end closes what it opened. |
| Core starts | After the rows are recovered, and the ports of the programs it follows again are settled, renewal starts, and its first round closes every port that no run of this process needs. An arrow whose program Core follows again needs its ports, so they stay open. One that is only `detached` doesn't: Core can't tell when it ends, so its ports would stay open for good. |
| Core shuts down | Renewal stops, and the runs that end with Core close their ports. Those of an `execute` that outlives Core stay open until the next start, or for one lease. |
| Uninstall | Nothing: the numbers stay with the arrow, so a reinstall gets the same ones. |
| The runtime is forgotten (Reset, or the arrow is removed) | `Release`. When it fails the runtime isn't forgotten, so it can be tried again. |
| An arrow becomes another row | `Reassign`, so it keeps its numbers and stays open. It is used from switching to another version on. |

A start never waits for a router. Assembling and beginning a run take one turn per arrow, so a second start can't move the reservation between the two. Everything in `exposure` happens beside the run, except the wait of an update, and a router that is slow or gone delays neither a start nor Core's own start.

---

## 10. Configuration

| Key | Default | Effect |
|---|---|---|
| `config.netbridge.enabled` | `true` | Off: numbers are still reserved, nothing is ever opened, no router is looked for, and no method asks for internet access. |
| `config.netbridge.ephemeral_port_start` | `49152` | First number of the range that is searched. |
| `config.netbridge.ephemeral_port_end` | `65535` | Last number of that range. |
| `config.netbridge.lease` | `1h` | How long a router is asked to keep a port open. A router may grant less. It is asked again after half of what it granted. |

They are read when Netbridge is built, so a change needs a restart.

The builder (`builder.go`) needs an event store and a snapshot store. The rest is optional: `WithDatabasePath`, `WithStore`, `WithStrategies`, `WithForwarding`, `WithEphemeralPortRange`, `WithLease`, `WithRenewalTicks` and `WithClock`. The last four replace configuration and time in tests.

---

## 11. Errors

| Error | When |
|---|---|
| `ErrNoPortAvailable` | No number in the range is free. |
| `ErrPortOutOfRange` | A number is outside 1–65535. |
| `*netbridge.PortTakenError` (`internal/domain/netbridge`) | A number a person gave is held by another arrow or name, or another program listens on it. Or that happened to the number a name holds. Or the owner's own earlier opening, for another protocol, isn't closed on the router yet (`NotClosedYet`). The app layer answers `port_taken`. |
| `ErrStopped` | A router should be asked after `Shutdown`. |
| `ErrBuildFailed` | A store is missing, or the aggregate can't be built. |

`router.ErrRefused` and the errors of `strategies` stay inside the engine: they are logged.

---

## 12. Package layout

```
internal/engine/netbridge/
├── netbridge.go          # The interface, what an owner holds, and recording
├── allocation.go         # Reserve: which name gets which number
├── refusal.go            # Which numbers can't be had, for Reserve and CheckNumbers
├── claim.go              # Whether a number is free, someone else's, or the owner's and not closed yet
├── numbers.go            # What an owner holds, leaves and may have in use while its numbers are judged
├── forwarding.go         # Expose: opens, closes and renews
├── listening.go          # Whether a program listens on a number
├── listening_address.go
├── listen_fn.go
├── candidates.go         # Which protocols answer
├── builder.go            # Construction and defaults
├── errors.go
└── internal/
    ├── ports/         # PortAllocation, the aggregate, and its events
    ├── commands/      # allocate, open, close, reassign, deallocate
    ├── projections/   # port.* → the read model
    ├── store/         # PortStore: hosted, SQLite, memory
    ├── router/        # Finds a router, opens and closes, remembers until when
    ├── renewal/       # The rounds that look at every open port
    ├── strategies/    # UPnP and NAT-PMP
    └── mocks/
```

Tests never reach a router. The engine's own tests pass `WithStrategies` fakes, other packages use `internal/mocks.Netbridge`, and the integration kit turns forwarding off in its home and refuses to run otherwise.

---

## 13. Invariants

- A port is open only while a run of this Core that names it goes on, or for one lease after Core died or the router refused to close it.
- The number a run is told is the number that is opened.
- A port the router may have open is recorded as open.
- A mapping that a router says is another device's is never deleted.
- A number moves only when the person gives another one.
- No lock is held while a router is asked.
- Opening or closing never fails a run.
- A number stays with its arrow, under its name, for as long as the arrow's runtime lives.
- No method opens a port its consent doesn't name.
