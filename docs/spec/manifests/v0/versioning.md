# Arrow Versioning Model

This document describes how Quiver identifies an Arrow, what it records about the version
that is installed, how it notices that something newer exists, and how an update moves an
installed Arrow forward. It supplements [arrow.md](./arrow.md), [../../domain.md](../../domain.md),
[../../manifold.md](../../manifold.md), [../../deptree.md](../../deptree.md), and
[../../vault.md](../../vault.md).

The model in one paragraph: a catalog row is keyed by `namespace@selector`, where the
selector is **what the user follows** — a channel (`crowbar@stable`), a constraint
(`crowbar@v1.*`), a pinned ref (`crowbar@v1.2.0`) or a commit. An update never changes the
selector; only a switch that the user asks for does (§1.1). **What is installed** is state inside the row (`Resolved`), and **what
is ahead** is state inside the row too (`Available`). Every update is one in-place
`advance` of that same row; there are no successor rows.

---

## 1. Identity: `namespace@selector`

A Quiver `Namespace` is a string of the form:

```
domain/user/repo[/auid][@selector]
```

For a catalog row the `@selector` suffix is part of the identity, and it is the key on
every route, aggregate, cache entry and read model. It is the request the user made, not
the answer the remote gave: `crowbar@stable` stays `crowbar@stable` while the ref it
resolves to moves from `v1.2.0` to `v1.3.0`. An API client holding `crowbar@stable` never
loses it to an update.

`Namespace` exposes the following accessors over the suffix:

| Method | Returns |
|---|---|
| `BareNamespace()` | The namespace without the suffix (`domain/user/repo[/auid]`) |
| `Ref()` | The substring after `@` — for a catalog row, its selector — or `""` if absent |
| `IsGlob()` | `true` if `Ref()` contains `*` |
| `WithRef(ref)` | A new `Namespace` with `ref` replacing any existing suffix; `WithRef("")` returns the bare namespace |

A row is never keyed by a bare namespace. A refless request (`quiver add
github.com/char2cs/crowbar`) is given a selector before the row is written — the
repository's default channel (§6) — so the identity exists from day one.

A dependency declaration resolves the same way: one without a version lands on its
repository's default channel, and a row that exists is left as it is.

### 1.1 Switching to another version

`POST /v0/arrow/{ns}/switch` makes an installed arrow follow another selector in place:
`crowbar@stable` becomes `crowbar@nightly-latest`. A row is named after what it follows, so
the arrow gets a new name. Everything that belongs to it goes along: its folder with its
data, its ports, what its methods printed, its last run, when it was added, installed and
last used, and whether the user asked for it. From the new version come the manifest, the
release (`Resolved`), the kind of the selector and the dependencies. An older version is
allowed.

A switch runs the new version's `update:` steps, or its `install:` steps when it has none, as
a job of the download queue. The row is written only after they ended well, so a switch that
fails leaves the arrow as it was. [usecases.md §8.2](../../usecases.md) has the rules and the
order of the moves. An arrow that is only in the library has nothing to run and is renamed at
once.

**Two rows are still two arrows.** `crowbar@stable` and `crowbar@nightly-latest` can both be in
the library, each with a folder and a runtime of its own, and an arrow can't be switched to a
name that is taken. **A plain update still never changes what a row follows.** Only a switch
does, and nothing starts one but the user.

quiver.core's own row goes another way (§10.2).

---

## 2. Selectors

### 2.1 Kinds

| Kind | Example | Follows |
|---|---|---|
| `channel` | `crowbar@stable`, `crowbar@nightly-latest` | The channel's latest member; a pointer channel (a rolling tag) is itself |
| `constraint` | `crowbar@v1.*` | The highest matching tag |
| `pin` | `crowbar@v1.2.0`, `crowbar@main` | Exactly that ref; a tag or branch that moves to another commit is still detected |
| `commit` | `crowbar@3f2a9c1` | Exactly that commit; never outdated |

Channels are the buckets `GET /v0/arrow/{ns}/channels` lists. How a tag is sorted into a
channel is the tag-name classifier in
`internal/engine/manifold/resolver/resolvers/channel.go`: a tag with a numeric-dot version
core and no suffix belongs to `stable`; a suffix names the channel (`v2.0.0-beta.1` is
`beta`); every tag the classifier cannot place is its own **pointer** channel, named after
itself (`nightly`, `nightly-latest`). A repository with no tags at all lists its default
branch as a single pointer channel.

A prefix before the core names the channel too (`beta-26.5-4` is `beta`) when it is a known
channel word — `alpha`, `beta`, `canary`, `dev`, `edge`, `hotfix`, `insiders`, `next`,
`nightly`, `preview`, `rc`, `stable` — or, for any other prefix, when the repository's
unknown prefixes differ from tag to tag (a prefix every tag shares, such as `v` or a
project name, is noise). Behind a channel word, a `YYYY-MM-DD` date stands in for a
version core, with an optional `.N` patch after it, so a dated release groups under its
channel instead of becoming a pointer channel of its own. Only a real date of this century
counts (year 2000–2099, month 1–12, day 1–31): `stable-1999-01-01` or `stable-9999-99-99`
is no date. A date with no channel word in front (`2026-01-02`, `snapshot-2026-01-02`) is
not a version either: it stays a standalone pointer channel and is never ranked against a
repository's semver releases. The date is recognised before a dotted core, so the
names quiver.core's own release workflows publish for a dated series
(`.github/scripts/release-tag.sh`, pinned by `tests/releasetags`) all group correctly:
`beta-2026-09-27`, `beta-2026-09-27-1` (a rebuild), `stable-2026-09-27`,
`stable-2026-09-27.1` (a patch), `hotfix-2026-09-27.1`, `hotfix-2026-09-27.1-1`.

Within a channel, members are ranked by core, then by the numeric ordinal of a suffix
(`beta-26.5-4` above `beta-26.5-3`), then by tag name, so two equal-rank spellings (`v1.2`
and `v1.2.0`) always settle the same way. A date core ranks as `YY.MM.DD.patch` — its year
within the century — so it orders among calendar-versioned `YY.M` tags by release month,
and a later date outranks every patch of an earlier one:
`stable-26.5.1` < `stable-2026-09-27` < `stable-2026-09-27.1` < `stable-2026-10-01` <
`stable-26.11`. A channel that holds dated tags picks one order, so its order stays
total: when every other member is a semantic version (major below 20, such as `v2.0.0`),
those rank above every date, so a third-party `stable-2019-05-01` never outranks `v2.0.0`;
when any member is calendar-like (major 20 or more, as quiver.core's `26.x`), the whole
channel ranks numerically on one calendar, dates as `YY.MM.DD` — in
`v1.0.0`, `v21.0.0`, `stable-2025-01-01` the date is the head. A dated-only channel orders
by date.

### 2.2 Parse rule

`manifold.ClassifySelector(selector, snapshot)` decides the kind against the repository's
ref snapshot (§5.1), in this order:

| Step | Rule | Kind |
|---|---|---|
| 1 | A selector with an empty path component (leading `/`, trailing `/`, or `//`) names nothing | error |
| 2 | Equal to a listed channel name (an ordered channel wins over a pointer channel of the same name) | `channel` |
| 3 | An exact tag or branch name — a tag wins over a branch of the same name — or an explicit `refs/tags/<name>` / `refs/heads/<name>` escape | `pin` |
| 4 | Contains `*`, `?` or `[` and is a valid `path.Match` pattern | `constraint` |
| 5 | 7–40 hexadecimal characters that name no ref | `commit` |
| 6 | Anything else | error — `ErrUnknownSelector`, surfaced as `ErrInvalidNamespace` (400) |

Step 2 runs before step 3 on purpose: a rolling tag such as `nightly-latest` is both a tag
and a pointer channel, and on the snapshot it is classified against both readings follow
the same ref. A repository tag literally named `stable` is shadowed by the `stable` channel;
install it with `crowbar@refs/tags/stable`.

A commit selector is catalogued in lower case: `crowbar@ABCDEF1` and `crowbar@abcdef1` are
one identity, `crowbar@abcdef1`, and either spelling names that row: every verb, every
catalog read (detail, manifest, readme) and a dependent's orphan cleanup of a dependency it
declared in another case. Every other kind keeps its exact spelling. Adopting (§10.1) a namespace whose selector has an empty path component
is refused with `ErrInvalidNamespace` (400), the same as step 1, so no seed or collection
member can alias another identity's workdir.

The implementation is `internal/engine/manifold/versioning/internal/selector/selector.go`.

### 2.3 The kind is stored

The kind is decided once, when the row is created, and stored on it as
`Arrow.SelectorKind`. It is authoritative from then on: a later tag push that would
classify the same string differently never changes what an existing identity means.

The stored kind is refined by the ref the selector named at that moment, because the
family alone cannot say it: after someone pushes a tag `develop`, the string `develop`
names both a branch and a tag, and after CI publishes `nightly-2026.09.30`, the string
`nightly` names both a rolling tag and an ordered channel.

| Stored kind | Family (wire) | Follows | Looks up refs in |
|---|---|---|---|
| `channel:ordered` | `channel` | The newest member of the ordered channel of that name | Tags |
| `channel:pointer` | `channel` | The rolling tag of that name | Tags |
| `channel:branch` | `channel` | The `HEAD` branch a tagless repository was added from | Branches |
| `pin:tag` | `pin` | Exactly that tag (`refs/tags/` escape stripped) | Tags |
| `pin:branch` | `pin` | Exactly that branch (`refs/heads/` escape stripped) | Branches |
| `constraint` | `constraint` | The highest matching tag | Tags |
| `commit` | `commit` | That commit | — |

`ClassifySelector` returns the refined kind; `Target`, `Drift`, `Admit` and the update
commit's re-check (`manifold.RefCommit`, §8.2 step 7) read only where the stored kind says
the row's refs live. A branch pin therefore never reads a same-name tag, a pointer channel
never turns into the ordered channel of its name, and a tag pin whose tag was deleted is
not found rather than silently following a branch. The wire reports the family (§11).

Rows stored before the refinement carry the unrefined kinds and keep the dynamic reading
they were created with: a zero-value `pin` is the identity's tag, else its branch (an
escape still says which); an unrefined `channel` is the ordered channel of its name, else
the rolling tag, else the default branch it settled on (§5.2).

The zero value of `SelectorKind` is `pin`. A row with no stored kind — any row written
before the selector model existed — behaves as a pin of its identity's ref, so old data
keeps working without a migration. On the wire the zero value is spelled `"pin"`, never
`""` (§11).

### 2.4 Selectors in manifests

The same syntax is valid wherever a namespace appears — at the top level (`quiver add ...`)
or inside a manifest's `tools:` / `services:` lists.

```yaml
tools:
  - github.com/valve/steamcmd              # refless -> the repository's default channel
  - github.com/valve/steamcmd@v1.2.3       # pin
  - github.com/valve/steamcmd@v1.*         # constraint

services:
  - github.com/char2cs/myapp/database@v2.*
```

A dependency edge carries the selector the dependent **declared** (`DependencyEdge.Constraint`,
falling back to the edge namespace's own ref), never the ref it resolves to today. The row a
declared dependency installs is `bare@<declared selector>`; a bare declaration is catalogued
through the same refless resolution as a top-level add (§6) the first time it is installed.
See `graph.dependencyIdentity` and `arrow.AddDependency`.

---

## 3. Row state

Everything that changes as versions move lives inside the row:

| Field | Type | Meaning |
|---|---|---|
| `SelectorKind` | `SelectorKind` | How the identity's selector is followed (§2.3) |
| `Resolved` | `Resolved{Ref, Commit, Fingerprint}` | What is installed: the ref name, its full commit, and a fingerprint |
| `Available` | `*Available{Ref, Commit}` | What the last check found ahead of `Resolved`; `nil` when current |
| `UserInstalled` | `bool` | Whether a user asked for this row directly (`true`) or it was pulled in as a dependency (`false`) |
<<<<<<< HEAD
| `InstalledAt` | `time.Time` | When `_install` last succeeded; zero until then and again after `_uninstall` |
| `AppPlaced` | `*bool` | Whether the install or update placed an app that can be started; `nil` when not known |
=======
| `InstalledAt` | `time.Time` | When what is on disk was put there: `_install` succeeded, or an adoption recorded another commit or version (§10); zero until then and again after `_uninstall` |
>>>>>>> 0bde1c23

- `Resolved` is set when the row is created (from the target the selector pointed at) and
  moved only by an advance (§8) or an adoption (§10). `Fingerprint` is the commit today:
  nothing verifies a release-asset checksum yet, so every writer stamps the commit there.
- "Outdated" is derived, not stored: a row is outdated exactly when `Available` is set.
  The API's `outdated` field is that derivation (§11).
- `InstalledAt` answers "is it on disk"; `Resolved` answers "which version". A row that was
  catalogued but never installed has a `Resolved` and a zero `InstalledAt`.

The runtime aggregate keeps its own `outdated` **state** — the badge Quiver Desktop reads.
It is reconciled from the row: whenever a check records `Available`, the runtime is moved
`ready → outdated` (`badge.Set`) or back (`badge.Clear`) to match the row
as it stands at that moment, never the answer the check computed. The end of any execution
re-derives it the same way, except the end of `_update`, whose badge the update bracket
re-derives once its commit has landed (§8.2 step 7). While a row is settling, a check that
lands (a detail read's passive check, a `PATCH`) records what it found but leaves the badge
alone for the same reason: the row still names the target about to be stamped. The update
re-derives the badge once more before it lets the row go for every check it held in the
meantime, so a newer release recorded during the settle is never left with a stale badge.

---

## 4. Multi-version coexistence

Different selectors of one repository are different rows, and every layer keys them
independently. There is no conflict resolution and no SAT solving.

| Layer | Keying |
|---|---|
| Arrow aggregate (`asynx`) | Full `namespace@selector` (`Namespace.String()`) |
| Vault manifest cache | Full `namespace@selector`, percent-encoded into one flat filename (§12) |
| Vault workdir | Full `namespace@selector`, the selector as one directory segment under `namespacesPath` (§12) |
| Runtime aggregate | Full `namespace@selector` — each row has its own lifecycle state |
| Dep edge graph | `(from_namespace, from_version, to_namespace, to_version)` tuples, versions being selectors |
| Catalog read model | Bare namespace key, with one version row per selector for grouping |

`pkg@v1.*` and `pkg@v2.*` are two rows. Both can be installed, both can be running, and
removing one does not affect the other. Two selectors that resolve to the same ref today
(`pkg@stable` and `pkg@v1.3.0`) are still two rows, each with its own workdir and runtime.

```mermaid
classDiagram
    class Namespace {
        <<string>>
        +BareNamespace() Namespace
        +Ref() string
        +WithRef(ref) Namespace
    }

    class Arrow {
        +Namespace Namespace
        +ArrowMeta meta
        +Targets map~OS~Target
        +SelectorKind SelectorKind
        +Resolved Resolved
        +Available *Available
        +UserInstalled bool
        +InstalledAt time.Time
        +AppPlaced *bool
    }

    class Resolved {
        +Ref string
        +Commit string
        +Fingerprint string
    }

    class Available {
        +Ref string
        +Commit string
    }

    class DependencyEdge {
        +Namespace Namespace
        +Constraint string
        +Type DepType
    }

    Arrow --> Namespace : keyed by ns@selector
    Arrow --> Resolved : installed
    Arrow --> Available : ahead, nil when current
    DependencyEdge --> Namespace : declared selector
```

---

## 5. Remote view and drift

### 5.1 One snapshot per check

Everything Quiver knows about a remote comes from one `RefSnapshot`: a single ref
advertisement (`git ls-remote`, in memory through go-git) folded into

| Field | Content |
|---|---|
| `Tags` | tag name → commit; an annotated tag is peeled to the commit it points at |
| `Branches` | branch name → commit |
| `Head` | the branch the remote's `HEAD` points at, when it names one |

Channels, constraint matches, pins and commits are all derived from that one value, so a
decision can never combine two inconsistent views of the remote. `Manifold.Snapshot` caches
it per bare namespace for the manifold cache TTL (tied to `arrows.version_check_ttl`,
default `1h`); `Manifold.FreshSnapshot` reads it live and refreshes the cache. A refless
resolve (its channel is chosen from the refs), every version check and the update commit use `FreshSnapshot`;
an install with a selector uses `Snapshot`, and asks once more with `FreshSnapshot` when the
selector names nothing in it, because the release may be newer than the cached list.

### 5.2 Target and drift

`manifold.Target(kind, selector, snapshot)` names what a selector points at right now, and
`manifold.Drift(kind, selector, resolved, snapshot)` compares it with `Resolved`. Both are
pure functions (`internal/engine/manifold/versioning/internal/drift/drift.go`):

| Kind | Target | Outdated when |
|---|---|---|
| `channel` | The channel's latest member (a pointer channel: its own ref) | Target ref or commit differs from `Resolved` |
| `constraint` | The highest matching tag (§5.3) | Target ref or commit differs |
| `pin` | The same ref (escape stripped) at its current commit, read as a tag or a branch as the stored kind says (§2.3) | Its commit moved |
| `commit` | The commit itself | Never |

- A row with an empty `Resolved.Commit` reports outdated once — unknown is not current.
  After the next advance it carries a commit and behaves normally.
- A row that settled on a repository's default branch (a refless add of a repository with
  no tags, stored as `channel:branch`) keeps following that branch after the repository
  publishes its first tag, even though the branch is no longer listed as a channel. An
  unrefined `channel` row does the same only for the `HEAD` branch it itself resolved to,
  so an ordered channel or a deleted pointer tag never turns into a same-name branch.
- A selector never crosses its own bounds: `v1.*` never drifts to `v2.0.0`.
- An ordered selector never offers a downgrade: a target its own order ranks below the
  installed tag is not an update. A channel compares only tags of one channel (each read on
  its own: `v1.2.0-rc.1` is `rc`, `v1.2.0` is `stable`); a constraint uses the order it
  picks its target in (§5.3), so a `v1.*` row on `v1.2.0-rc.1` or `v1.2.0-1` is offered
  `v1.2.0`. The guard needs the installed tag to still exist: an installed tag the snapshot
  no longer holds (a yanked release, a deleted tag) has no rank, and the channel's or
  constraint's current head is offered, even when it is older. A tag that moved under the
  same name, a pointer channel and a pin follow their ref whichever way it moved.
- A row whose ordered channel is no longer listed under its name — a later tag made the
  classifier regroup the repository's tags, as `beta-2.0` could once turn `release-1.x` from
  `stable` into a `release` channel — follows the ordered channel that holds its installed
  tag today, instead of failing every check. Only if no channel holds it is there no answer.
- Any resolution error produces no answer, and nothing is written.

### 5.3 Stable semver and constraint ranking

A tag is **stable semver** when it is two or three non-negative integer components with
an optional leading `v` — `1.2`, `v1.2.3`. Anything carrying a prerelease component is not:
`v1.2.0-rc.1`, `2.0.0-beta`, `nightly`. `resolvers.IsStableSemver` is the single definition.

A constraint's matches are ranked by `resolvers.HighestMatch`: stable-semver matches sort
numerically descending and always rank ahead of the rest, which sort lexicographically
descending. Equal-rank matches (`v1.2`, `v1.2.0`, `1.2.0`) are ordered by tag name,
descending, so the answer never depends on what else the repository holds. Matches behind a
channel word (`stable-26.5.1`, `stable-2026-09-27`, `beta-26.5-4`) rank after the
stable-semver ones in their channel's order (§2.1), so `crowbar@stable-*` picks what the
`stable` channel would, not the lexically largest name; every other match keeps the
lexicographic order. Partitioning rather than degrading the whole set to string order is what keeps
`v1.10.0` above `v1.9.0` when an unrelated `nightly` tag also matches. Branches are never
searched, and a constraint no tag matches is rejected.

### 5.4 When checks run

| Trigger | Snapshot | Writes |
|---|---|---|
| `GET /v0/arrow/{ns}` on a catalogued row whose last check is older than `version_check_ttl` | fresh | `Available`, detached from the request |
| `PATCH /v0/arrow/{ns}` | fresh | `Available`; may advance an uninstalled row (§8.1) |
| Opening an update bracket (§8.2) | fresh | `Available` |
| Core boot (`CheckVersionNow` on its own row, §10.2), whatever `version_check_ttl` says | fresh | `Available`, detached |
| Periodic: within a minute of daemon start, then every `arrows.version_check_interval` (default `6h`, each run pushed back by up to a tenth of it; `0s` turns it off), for every installed row under the same TTL claim as a detail read — a row checked within `version_check_ttl` is skipped (`Arrow.CheckInstalledVersions`) | fresh, one row at a time | `Available`; the badge follows |

A check records its answer only when it differs from the row's current `Available`, and
only while the row still holds the `Resolved` the answer was judged against:
`RecordAvailable` carries that `Resolved` and is refused if the row has moved since (an
update committed in between). A refused or conflicting write is re-read and re-judged, up to
three attempts, so an answer about a version the row has already left is never recorded.
The runtime badge is then reconciled from the row (§3).

`arrow/internal/versioncheck` holds these rules:

- **The badge follows the row, not the answer.** The answer may be about a row an update has
  advanced since. So after each check the row is read again, and a row that can't be read
  changes nothing.
- **It is reconciled every time,** also when the answer didn't change and nothing was written.
  A badge that had come to differ would otherwise stay wrong. For the same reason, a badge that
  couldn't be written is only logged: the next check repairs it.
- **An update that settles keeps its badge** (`HoldBadgeWhile`). Its row still names the target
  it is about to stamp, and the update sets the badge itself once its commit has landed.
- **No answer writes nothing.** A host that can't be reached says neither "current" nor "behind".
- **A check outlives the request that started it,** for 30 seconds at most. It reads its row from
  the aggregate, because a command that just changed the row may not have reached the read model.

A check reads refs only: whether a target's manifest can be fetched is learned when someone acts
on it (an update stages it, an install of an absent row or a catalog advance reads it). A fetch
that definitively finds no manifest at the target records so in the vault — a not-found marker at
the target's ref, for its commit — and a check does not offer a target so marked; the update
bracket judges the row again when it cannot fetch its target, so a target no update can install
stops being offered right after the first attempt. A read of that same commit (an add, a preview,
the details of a repository an add just failed on) answers not found from the marker without
asking the host. The marker never replaces a cached manifest, so a pin whose ref is a row's own
identity keeps its installed manifest. A tag that moves names another commit and is judged
afresh.

A branch of a repository that ships no manifest has no release of its own, so a selector naming
it (a branch pin) is not found at add: the draft Fletcher would build for it comes from a release
tag, which is not what the branch holds (see [manifold.md §4.1](../../manifold.md)). The release
itself stays addressable by its tag, by a channel, or by a pointer tag.

---

## 6. Refless resolution

`quiver add github.com/char2cs/crowbar` names no selector. `ResolveInstall` reads the
snapshot and asks `manifold.DefaultChannel` for one, which returns the first entry of the
deterministic channel order `manifold.ChannelsOf` produces:

| Order | Channel |
|---|---|
| 1 | `stable`, when the repository has at least one stable-classified tag |
| 2 | Other ordered channels (`beta`, `rc`, …), by name |
| 3 | Pointer channels (unclassified tags such as `nightly`), by name |
| 4 | The `HEAD` branch — listed only when the repository has no tags at all |

The row is then written as `bare@<that channel>` with the channel's refined kind
(`channel:ordered`, `channel:pointer` or `channel:branch`, §2.3). A
repository with no tags and no `HEAD` branch has no default channel, and the add fails with
not found.

There is no latest-release shortcut. Earlier versions asked the git host for its
"latest release" permalink before listing refs; that path is gone. Every refless add is
decided from the tag snapshot alone, on any git host, with no API quota involved.

A default channel whose target serves no manifest — a definitive not found, such as a
latest release that ships neither a manifest nor assets Fletcher can draft one from — does
not end the add. `ResolveInstall` then tries the other listed channels in the same order,
and finally the `HEAD` branch (catalogued as a `pin:branch` on it), and returns the original not
found only if every one of them fails. Any other failure (transport, rate limit, invalid
manifest) is returned at once, and a namespace that names a selector never falls back.

A refless namespace is also accepted by every other route. Once the catalog holds rows for
that repository, `ResolveCatalogued` maps the bare namespace to the preferred row —
user-installed first, then the most recently installed — so `quiver run
github.com/char2cs/crowbar` reaches `crowbar@stable`. A bare namespace the catalog does
not hold resolves, for read-only previews (`GET /arrow/{ns}`, `/manifest`, `/readme`),
exactly the way an add would.

### 6.1 The literal `@latest`

`latest` has no special meaning. `pkg@latest` is classified like any other selector: a
channel if the repository publishes a `latest` tag or channel, a pin if it names a branch,
otherwise an unknown selector. Manifests that mean "the repository's default" should write
the refless form.

---

## 7. The ref is the version

There is no version field anywhere — not on either manifest, not on either aggregate, not on
an Arrow's or a Collection's API responses. **The resolved ref is the version.** For a
catalog row that is `Resolved.Ref`; the identity's selector is what the user follows, which
is not a version (`stable` names no release).

A manifest used to restate the ref in `metadata.version`, which meant editing the value in
the same commit that got tagged. When that edit was missed the failure was silent: a
repository tagged `v1.2.0` whose manifest still said `nightly` produced a URL that was a
perfectly good `200` for the *nightly* build, recorded under `v1.2.0`, with nothing to
detect the disagreement. Quiver exposes facts; the resolved ref is a fact, and a version
string derived from it is an inference belonging to whoever owns the naming convention.

`version:` is therefore not part of the `arrow@v0` authored surface — see
[arrow.md §3](./arrow.md#3-top-level-structure). Leaving the key in an existing manifest is
inert and non-breaking: the schema still lists the property so it does not trip
`additionalProperties`, no Go type models it, and the value is discarded during translation.

`collection@v0` is the same, for a stronger reason. An arrow at least *had* a version to
restate; a collection is a curated list, and a list is not an artifact. Nothing is fetched
at a collection's `metadata.version`, nothing resolves against it, and every member already
carries the selector it follows on its own namespace. The field named nothing, so it is gone
under the identical tolerate-and-ignore rule — see
[collection.md §3.1](./collection.md#31-metadata-fields).

### 7.1 `${REF}`

Steps read the version through the `${REF}` built-in
([arrow.md §10.1](./arrow.md#101-built-in-variables)). There is no `${VERSION}` built-in and
no ref-to-version transform. The assembler picks, in order:

| Situation | `${REF}` |
|---|---|
| During `_update` | The target ref the update began toward: the `Available.Ref` the bracket staged, even when a later check has recorded a newer `Available` |
| Otherwise, when the row has a `Resolved.Ref` | `Resolved.Ref` |
| Otherwise (a row with nothing resolved, such as a seed without a commit) | The identity's own ref, `ns.Ref()` |

`${REF}` is never the selector of a channel or constraint identity: `crowbar@stable`
installs with `${REF} = v1.2.0`, so a release-asset URL built from it names a real release.
`preinstalled:` probes use the same `Resolved.Ref`, falling back to `ns.Ref()`.

`${REF}` is computed for every run and never remembered. The variables a previous run
returned (`LastReturn.Variables`) carry answers forward — a declared variable's value, an
undeclared one a caller passed — but never a built-in (`${REF}`, `${WORKDIR}`,
`${INSTALL_PATH}`, `${ARROW_NAMESPACE}`, `${PLATFORM}`) nor a dependency's value
(`<namespace>.<name>`): a row advanced since (by `PATCH`, §8.1) or a failed update's
target left in the last run must never lend its `${REF}` to another release's steps.

---

## 8. Update flow (`advance`)

Every update is one in-place operation on the same aggregate. `AdvanceArrow` (event
`arrow.advanced.<ns>`) replaces the row's manifest with the one at the target commit, sets
`Resolved` to the target and clears `Available` — except that an update's commit keeps an
`Available` naming something other than the target it stamps (a newer release a check
recorded while the update's steps ran stays offered). An adoption (§10) always clears it
for the next check to judge. Identity, runtime aggregate and workdir are
untouched; the update steps overwrite files in place. Before every advance the vault
manifest cache for the identity is replaced with the manifest fetched at the target commit
(`ns.WithRef(commit)`; hosts serve raw files by SHA). On a host that cannot serve a SHA (one
reached only by cloning, such as a self-hosted git server) the fetch falls back to the
RESOLVED ref — the target's ref, never the identity's selector, which for `pkg@stable` or
`pkg@v1.*` names no git ref. That ref may move between the snapshot and the fetch, which is
why the update bracket's snapshot re-check verifies the commit afterwards, before it stamps
anything (see [manifold.md §2](../../manifold.md#2-public-api)). An add or an adoption on such
a host has no re-check: the row records the snapshot's commit, so a moving tag that advanced in
between is offered as an update by the next check.

Three entry points reach it: the two below, and an install of a row nothing is installed from
whose `Available` is set (an installed row that recorded a release ahead and was then
uninstalled). Under the row's bracket, before its dependencies are resolved, the install judges
the row again against a fresh ref snapshot (`CheckAvailable`) and advances it in place to what
stands ahead now, so a release cut since the recorded check is the one installed, and `${REF}`
and, after the install, `Resolved` name it: an install acts on the freshest target of its
selector. A re-check that cannot reach the remote falls back to the recorded `Available`; a
re-check that finds nothing ahead any more advances nothing. A target whose manifest cannot be
read (not found, unreachable) never blocks the install; the row installs what it records and the
failure is logged. Only the row being installed is advanced: a dependency is installed at the
release its own row records.

### 8.1 `PATCH /v0/arrow/{ns}` — check, and advance only what is not installed

`ArrowUsecase.Update` re-resolves the row against a fresh snapshot and records `Available`
(§5.4). Then:

| Row | Result |
|---|---|
| Current (`Available` is nil) | Nothing changes; the result is empty |
| Installed (runtime in any state but absent/removed) | The row stays where it is; the result carries `available` |
| Not installed | The row is advanced at once — there are no update steps to run for bits nobody installed — and the result reports the dependency diff (`added_deps`, `removed_from_manifest`, `constrained_deps`) |

The advance of a row that is not installed takes the row's bracket (the one §8.2 serializes
updates with) and reads the runtime state again inside it. An install of a row that is not
installed takes the same bracket before it plans its dependencies and holds it through
`BeginInstall`. An install that starts during the advance therefore plans and assembles the
advanced manifest, and an advance that reaches a row whose install is under way finds it
installed and moves nothing. Only a row that still needs an install takes its bracket: an
update that installs the dependencies its target gained never waits on the bracket of an
installed row, which may be its own or another update's.

The request takes no body. It never runs update steps.

### 8.2 `POST /v0/runtime/{ns}/update` — the update bracket

This is the only path that runs a manifest's `update:` steps. `RuntimeUsecase.Update` (and
`Execute` with `_update`) hands the row to the lifecycle repository
(`repositories/lifecycle`): its bracket (`internal/bracket`) opens the update, and the
settling of the run's end (`internal/settle`, reacting to `runtime.ended`) closes it:

```mermaid
sequenceDiagram
    autonumber
    actor User
    participant U as lifecycle repo
    participant A as arrow repo
    participant M as manifold
    participant R as runtime repo

    User->>U: POST /runtime/{ns}/update
    U->>A: CheckAvailable(ns)
    A->>M: FreshSnapshot + Drift
    A-->>U: Available (nil -> nothing to do, HTTP 200 no-op)
    U->>A: FetchTarget(ns, target), the row untouched
    U->>R: Prepare(order), could it run?
    U-->>User: 202 with the job in the download queue
    U->>R: Fetch the target's files into the holding folder, the app still running
    U->>A: TargetUnmoved(ns, target), before the steps
    U->>U: open per-row bracket
    U->>A: FetchTarget(ns, target)
    A->>M: manifest at target commit
    U->>R: Prepare(order) once more
    Note over U,R: refused up to here: nothing was stopped
    U->>R: stop and wait, if running
    U->>R: SettlePorts (the router closes what the arrow had open)
    U->>A: MarkDropped(each dependency the target doesn't name)
    U->>A: StageTarget(ns, target manifest)
    A-->>U: target manifest staged (arrow.manifest_refreshed)
<<<<<<< HEAD
    U->>R: MarkOutdated + install added deps, if the target's deps differ
=======
    U->>R: YieldNames(each of those that nothing else needs, and the other versions of what is new)
    U->>R: MarkOutdated + dep sync, if the target's deps differ
    Note over U,A: what is installed anew is marked as well
    U->>R: RegainNames(everything the target needs that is installed)
>>>>>>> 0bde1c23
    U->>R: BeginUpdate (target's update: steps, ${REF} = target ref)
    R-->>U: runtime.ended (_update)
    U->>A: TargetUnmoved(ns, target)
    A->>M: FreshSnapshot
    alt target ref still at target commit
        U->>A: Advance(ns, target) (arrow.advanced)
        U->>U: look at what is marked, once no job installs
    else target moved during the update
        U->>R: RegainNames(whatever made way for this update, the newest first)
        U->>A: MarkNeeded(each of those that is marked)
        U->>A: StageTarget(ns, installed manifest) (from the job's folder)
    end
    U->>R: take away the deps nothing needs, SettleDepSync
    U->>R: ReconcileVersionBadge (from the row as it stands)
```

1. **One job.** A row has one unfinished job in the download queue. Asking again while it is
   queued, downloading, running its steps or recording answers 202 with the same job, so the update steps
   never run twice toward one target. Brackets of one row are also serialized up to
   `BeginUpdate`, and with the installs and catalog advances of that row (§8.1).
2. **Re-resolve.** The last check may be an hour old, so the target is resolved again
   against a fresh snapshot and recorded as `Available`. Nothing ahead: nothing to do, and
   the request is answered **200** as an idempotent no-op (no runtime event follows)
   instead of 202.
   A runtime not in `ready`, `outdated` or `running` is refused with a state violation (422).
   `FetchTarget` reads the manifest at the target commit and changes nothing. One that can't be
   read refuses the update, and the row is judged again, so a target without a manifest stops
   being offered. `runtime.Prepare` then refuses what the target's manifest shows already: no
   target for this platform (`platform_not_supported`), a value its update steps need and the
   request doesn't give (`missing_variable`), or a port number in the request that can't be had
   (`port_taken`). Each is answered with 422. Then the target's files are downloaded. If the
   target moved by the time they are here, the job is planned once more for the new one; if it
   moves again, the job fails with `release_moved`. A host that doesn't answer that question
   doesn't fail the job: it goes on with the version that was downloaded, and the log says so.
3. **Check once more, then stop.** The job reads the manifest and asks `runtime.Prepare` again:
   a port may have been taken while the files came. When the host doesn't answer within 10
   seconds, the manifest that was read before for the same commit counts: the job keeps it in
   its folder (`target.json`). An answer that it is gone or wrong still
   ends the job. A refusal ends the job, and the arrow runs
   on. The manifest of what is installed is then written to the same folder
   (`installed.json`); if it can't be written the update fails here, and the arrow runs
   on. Only then a running arrow is stopped, and the bracket waits for the stop to finish. It
   also waits for the router's answer to closing the arrow's ports (`runtime.SettlePorts`),
   because a port whose protocol the target changes can only be had once it is closed. It waits
   for 30 seconds at most, and goes on when the router hasn't answered: most updates change no
   protocol.
4. **Stage the target manifest.** `StageTarget` takes the manifest step 3 read, so nothing is
   fetched while the arrow is down. It replaces the vault cache and sends `RefreshManifest`
   (`arrow.manifest_refreshed.<ns>`). `Resolved` and `Available` are left alone, so the
   row still says what is installed while the target's own `update:` steps are assembled.
<<<<<<< HEAD
5. **Dependencies.** Dependencies the target gained or lost, by full name, are recorded on
   the runtime (`MarkOutdated`) with what an earlier update left. The gained ones are
   installed before the update begins, each after what it needs itself; services are started
   once all are there. The lost ones stay for now: the installed release needs them until the
   target is in place. A target that gains a dependency on the row itself, or whose dependencies form a cycle the graph sees, is refused as an
   invalid manifest (422) before anything is installed.
=======
5. **Dependencies.** What the target gained is installed before the update begins
   (`MarkOutdated`, then the sync). What it lost is only marked, on the dependency's own row
   (`Dropped`), before the target manifest is staged, and stays installed until step 7. So a
   failed update has lost nothing. A changed selector (`lib@v1.*` to `lib@v2.*`) is both: the
   row of the new one is installed and the old row is marked. When the same row answers to both
   declarations, as for one without a selector, nothing changes. A declaration
   without a selector that is lost means one row (`DependencyEdge.Meant`): the installed one it
   resolves to, leaving out what an update brought that isn't recorded yet (`Brought`). The rows the installed version names are worked out once, before
   anything is marked, and kept with its manifest, so a restore knows them after a crash as well.
   A row the user asked for isn't marked. Two updates that drop the same row go one after the
   other: the job of the second stays `queued` until the first is recorded or undone, as one whose
   family is busy. What is installed anew for the target is marked
   too, until the target is recorded. A marked dependency that nothing
   else needs gives up its commands and app entries until the update is over
   ([wizard.md](../../wizard.md#exposure)), so the new version can take one over. A target that
   gains a dependency on the row itself, or whose dependencies form a cycle the graph sees, is
   refused as an invalid manifest (422) before anything is installed.
>>>>>>> 0bde1c23
6. **Begin.** The target is remembered in memory for this row and `BeginUpdate` runs the
   target manifest's `update:` steps with `${REF}` set to that remembered target's ref
   (§7.1), never to an `Available` a check recorded while the bracket was staging.
7. **Commit on success.** When `_update` ends successfully, the target is re-resolved
   against a fresh snapshot. The target ref is looked up where the row's stored kind says
   its refs live (`manifold.RefCommit`): an escaped branch pin `@refs/heads/master` reads
   the branch even when a tag `master` exists. Only if the target ref still stands at the
   target commit is the row advanced; a newer release a check recorded while the steps ran
   stays in `Available` and keeps being offered. If the target moved while the steps ran,
   the installed bits may not be the target's, so nothing is stamped and the row stays
   outdated, and the job fails with `release_moved`. The worst case is an extra update, never a
   wrong stamp or a missed one.
   The question has a limit of 10 seconds. A host that can't be reached, or that doesn't
   answer in time, doesn't undo an update that ran: the row is recorded at the target of the
   job. The same after a crash of Core between the end of the steps and the record: the next
   start records the target without asking. A tag that moved meanwhile is found by the next
   ordinary check, since the row holds the commit that ran.
   Either way the runtime's version badge is then re-derived from the row as it stands
   (`ReconcileVersionBadge`): `ready` when nothing is available, `outdated` otherwise.
   The badge is re-derived here, once, and not when `_update` ends: until the commit lands
   the row still names the target as available, and reading it then made the runtime go
   `ready → outdated → ready` right after every update.
<<<<<<< HEAD
   Just before the badge, the dependencies the update touched are taken away if nothing needs
   them in that version ([deptree.md §6.4](../../deptree.md)). One that can't be taken away
   yet is remembered on the runtime, and the next start of Core, or the next update or uninstall
   of the row, tries again.
   When the steps succeeded and nothing is stamped (the target moved, the refs can't be read, the
   time ran out), none of them is taken away: the files on disk are the target's, and may need
   what it added, while the row still names what the installed release needs. They stay in
   `KeptDeps` ([commands.md](../../commands.md)) until an update of the row commits. Until then
   no other arrow's stop, uninstall or update takes them away either.
=======
   Once the row is recorded, the marked dependencies are let go, as soon as no job installs
   (`lifecycle/internal/dropping`).
>>>>>>> 0bde1c23
8. **Failure** stamps nothing: `Resolved` and `Available` stay as they were, and the
   manifest of the installed release is staged on the row again (the one step 3 kept,
   replacing the target manifest step 4 staged), so an install or
   execution that follows runs the installed release's own steps for its own `${REF}`. The
   same restore follows a commit that stamps nothing because the target moved (step 7). It begins
   by giving whatever made way for this update its names back, and ending the marks of what the installed
   version names; a name that
   can't be moved is logged and doesn't keep the manifest from being put back. What was installed for
   the target alone goes again; what was there before, or what something else needs by then, stays. The
   host has no part in it, so it also works when the host doesn't answer. When Core ends in
   the middle of an update, the next start does the same before the job ends with
   `interrupted`, but only once the step that ran has ended ([runtime.md](../../runtime.md#after-a-restart)): the arrow is `ready`, or `outdated` by its badge, on the version it had,
   and Start, Stop and Uninstall run that version's steps. A kept manifest counts only for
   the version the row says is installed, so a row that moved on meanwhile (§10.2) is left
   alone. The kept manifest goes only when the update is recorded, when the installed manifest
   is back on the row, or when the arrow is uninstalled or gone (an uninstall that fails keeps it). A restore that fails leaves it in the
   job's folder, whatever becomes of the job, and the next start tries once more. It isn't
   tried again in the same run, because a later try could overwrite the target a new update
   has staged by then; only a job that is still `installing` is. Then what the target
   had added is taken away as in step 7, but for what an earlier update kept; when no installed
   manifest was put back, the target's dependencies stay too. The badge is then re-derived from
   the row, as in step 7. A bracket that fails from step 4 on but before its update began (staging replaced
   the cache and then failed, a dependency the target gained fails to sync, `BeginUpdate` is
   refused, the caller gives up) restores the installed manifest the same way before it
   answers, inside the bracket and under a context of its own: no run began, so nothing
   would end to restore it. A caller that gives
   up while `BeginUpdate` is being accepted is checked against the runtime first: if the run
   began (the runtime reads `updating`, or its end already took the target), nothing is
   restored or undone — the run owns the outcome and its end settles the row.

The commit runs detached from the event handler that observes `runtime.ended`, because
clearing the badge waits on the same runtime event queue the handler is delivered on.

Detached is not untracked. A read of `settling` looks at the remembered target first and at the running
commits second: the commit is registered before the target is released, so no read falls between the
two. From `BeginUpdate` until its commit (or its restore, step 8)
has landed, the row is **settling**: `GET /v0/runtime` reports `settling: true` even once the runtime reads
`ready` or `outdated`, and the CLI never idle-stops a daemon with a settling row, nor one with a job that waits, downloads or installs (a paused queue may be stopped: it goes on where it was). A graceful
shutdown drains the commits in flight before any aggregate or store closes, under a budget
of its own (30 s in the daemon); a commit that begins after the drain started is refused,
and one the budget runs out on is aborted. An aborted settling writes nothing more. A
commit that runs out of its own time (`commitTimeout`, 2 min) outside a shutdown stamps
nothing either, but it still restores the installed manifest (step 8) and re-derives the
badge, under a short context of its own, so the badge never stays `ready` on a row that
has something available. Every such restore — including a bracket's own after a failure
before its update began — is tracked like a commit: a drain waits for it, a drain that
gives up aborts it, and one that would begin after the drain started is refused. Either way, and when the daemon dies outright,
nothing is stamped: the row stays outdated at what it had installed, the next start puts its
manifest back (step 8), and the next update runs the update steps again. That is the same worst case as a target that moved.

quiver.core's own row is not special: its update run ends before the daemon is replaced
(§10.3), so step 7 commits the target as for any row, and its job is done. If the swap then
rolls back, the old build's boot adopts its own state (§10.2), which moves the row back onto
what is running, and the update is offered again. The job in the list stays done. A job
that was still open when Core ended is concluded at the next start before the running build
adopts itself (`Lifecycle.RecoverJobs`), so what runs has the last word on the row. One whose
run was cut off by the shutdown the new binary asked for waits until the running build has adopted
itself and answers: it is done when the row is at the job's target then, and `interrupted` when
a new build that never answered was rolled back. One that answered and was rolled back afterwards leaves
it done, as above. When Core
ended between the steps and the record of its own update, the swap was rolled back, and the
store fails at that start as well, the row names the new version until the next start.

---

## 9. Removal

`Arrow.Remove` calls `axArrow.Forget(ns.String())` against the full identity. The catalog
projection deletes the matching version row from the bare-keyed read model, and drops the
parent row when no versions remain. The forget cascade drops the row's dependency edges,
forgets its runtime aggregate and deletes its vault workdir.

Removing `pkg@v1.*` does not touch `pkg@v2.*`.

The use-case-layer `ArrowUsecase.Remove` adds two guards on top:

- The runtime must not be in an active state.
- `graph.GetDependents(ns)` must be empty — no other catalogued arrow needs this
  version ([usecases.md §2.4](../../usecases.md)).

`UserInstalled` is informational here; a dependency-only row with no dependents can be
removed.

---

## 10. Adoption

### 10.1 `Adopt`

`Arrow.Adopt(ns, kind, resolved, manifest, filename)` is the one way to register something
that is already installed, from manifest bytes the caller holds, without touching the
network. It requires a namespace with a selector and a manifest filename.

| Row | What `Adopt` does |
|---|---|
| Absent | Caches the manifest and writes a new user-installed row with `kind` and `resolved` |
| Present, `Resolved` differs | Replaces the cache and advances the row (`arrow.advanced`) |
| Present, `resolved` has no commit and names the row's own `Resolved.Ref` | Not an advance: the row keeps the commit it learned; only a changed manifest is refreshed |
| Present, only the manifest differs | Replaces the cache and refreshes the manifest (`arrow.manifest_refreshed`) |
| Present, identical | Nothing |

An existing row that is not user-installed is promoted (`SetUserInstalled`): whoever adopts
a row installed it.

An adoption that moves a row to another commit or version stamps `InstalledAt`, also when only the
ref is known, and so does one with a commit that creates the row: what is on disk was put there now, and no job says so. A client can tell by it that
a failed update from before is over. The arrow's size is measured again, as after an install. The
same version announced again changes nothing.

An adoption is never refused because of an extension, neither one that is adopted nor one that
is installed in the adopted arrow ([usecases.md §8.1](../../usecases.md)).

Two callers use it besides core registration:

- `POST /v0/arrow/{ns}/manifest` (seed) adopts the posted manifest as a **pin of its own
  ref**, with `Resolved{Ref: ns.Ref()}` and no commit. Seeding the same identity again
  replaces the row's manifest. A seeded row has no commit, so its first version check
  reports it outdated if the ref exists upstream (§5.2). Once an update has stamped the
  ref's commit, seeding the same ref again keeps that commit: the row is not offered the
  update it already ran.
- Following a collection adopts each of its local arrows the same way, at the collection's
  ref, and keeps a commit the row already learned the same way.

**Adopting declared state.** `POST /v0/arrow/{ns}/adopt` with `{"resolved_ref": "<ref>"}`
(`Arrow.AdoptInstalled`) lets a client that installed itself declare what it runs, so its
row is behind when the running build is. `{ns}` settles the identity and kind exactly as
`POST /v0/arrow/{ns}` does (refless → default channel). `resolved_ref` is then admitted
against a fresh snapshot (`manifold.Admit`) so the row's state can never contradict its
identity: a channel admits its members (a pointer channel, or the default-branch fallback,
only its own ref), a constraint the tags its glob matches, a pin its own ref, a commit
selector itself or a ref at a commit it prefixes. A ref the remote does not hold is not
found; one the selector could never resolve to is an invalid namespace. The manifest is
fetched at that commit and passed to `Adopt` with `Resolved{ref, commit, commit}`, so the
row table above applies unchanged. Nothing is judged inline: the next version check
(the passive one a detail read triggers, or `PATCH`) records what is ahead. `/adopt`
declares the catalog state only and leaves the runtime untouched; a client that also
needs the arrow's installed state detected (the `preinstalled:` probe) must
`POST /v0/arrow/{ns}` first and then call `/adopt` — the order the tests cover.

### 10.2 quiver.core's own row

The build stamps three values through `-ldflags`: `main.version` (the release ref the build
is published under), `main.commit` (the full commit hash) and `main.channel` (the channel the
release pipeline publishes it under: `stable`, `beta`, `hotfix` or `nightly-latest`). An
explicit `arrows.self_update_channel` in the config wins over `main.channel`.

On every boot `selfarrow.EnsureRegistered`:

1. Does nothing for an unstamped build (`version` empty or `dev`).
2. Adopts the embedded `ARROW.md` offline as `quiver.core@<channel>` with
   `Resolved{version, commit, commit}` — kind `channel:pointer` when the build is published
   under the channel's own name (`nightly-latest`), `channel:ordered` when its version is one
   of that channel (`stable-26.5` of `stable`), and `channel` when the setting names another
   channel than the build is from, since only the repository can say what that one is — or as
   `quiver.core@<version>`, a `pin:tag`, when no channel is known.
   An existing row keeps the kind it was stored with, except an ordered one that has to be
   `channel` by this rule: it would go on following the channel of the build, so it is
   written again.
3. Settles the row's runtime: an absent runtime is marked ready; an `outdated` badge left
   over from before this build's own update is cleared when the row has nothing available.
4. Launches an immediate version check.
5. Removes every other `quiver.core` row, such as rows earlier builds filed under a
   resolved ref.

Because the identity is the channel, an update of core keeps `quiver.core@stable` for its
whole life; the boot after an update only moves `Resolved` onto the new build.

**Switching it.** `POST /v0/arrow/{ns}/switch` on this row moves nothing of what an ordinary
switch moves. `lifecycle` asks `selfarrow.Follower`, which writes `arrows.self_update_channel`
and does at once what the next boot would do: the row becomes `quiver.core@<channel>` and the
one before is removed. Then the row is updated like any other (§10.3). So the row, the setting
and the next start agree at every moment. Only a channel can be followed, because that is what
the setting holds; anything else is `channel_not_found`. The switch is refused while an update
of the row waits or runs, and in a build without a version. What would refuse the update, such as a
missing value, is asked before anything is written. When the row can't be moved, or the update can't
be put in the queue after all, the setting and the row go back to what they were. When the update
itself fails later, or is cancelled, the row still follows
the new channel and stays outdated, and updating it tries again.

### 10.3 How core updates itself

Core's own arrow updates like any other: its `ARROW.md` declares ordinary `update:` steps.
A `fetch` downloads the release binary for the platform from the release being updated to
(`${REF}`), checked against that release's published `checksums.txt`
(`checksum: sha256sums:<url>`), and a `run` executes **that new binary** with the hidden
`quiver self-update <binary>` command. Run by the daemon it is about to replace, the command
only starts a detached copy of itself (no stdio, so the run's pipes close) and exits 0: the
update run ends normally and its target is recorded like any arrow's (§8).

The detached copy does the swap, the same on every OS:

1. Calls `POST /v0/system/shutdown` on the local daemon, which answers with its pid,
   executable and arguments and shuts down through its graceful sequence.
2. Waits (up to 90 s, the shutdown phases' budgets add up to about 54 s) for that pid and the
   socket to be gone.
3. Moves the binary at the self path aside as `quiver.old-<n>` in the same directory, then
   puts the new one in its place.
4. Starts the new daemon, detached, with the recorded arguments and its own environment, and
   waits up to 30 s for `GET /v0/health`. A new daemon that answers `starting`, because the old
   one hasn't let go of the folder yet, gets up to 60 s for that first, and its 30 s after it.
5. If any step after the shutdown fails, puts the previous binary back and starts it again.
   That build adopts its own state on boot (§10.2), so the update is offered again.

Processes the old daemon supervised are not its children, so they survive and are followed
again by the new daemon (the same recovery as any restart). The aside is removed only once
the new daemon is healthy, since it is the rollback; a crash in between leaves it for the next
swap to clear. Steps are logged to `logs/self-update.log`.

The CLI follows the job of an install or an update of any arrow across an end of Core. When the download list closes, or Core
stops answering while the CLI reads how the job ended (no connection, or 503), it
waits up to four minutes for Core to answer again, follows the job there to its end, and says which version the row is at.
When the job is done and the row names another version than the job's target, it says so and exits with a failure.
When Core doesn't answer, it says that the connection was lost, that the outcome is unknown and that it may have gone on,
and exits with a failure.

The release workflows name their tags with `.github/scripts/release-tag.sh`, pinned by
`tests/releasetags`. A `beta/<series>` branch must name a calendar series (`26.5`) or a date
(`2026-09-27`); any other name is refused, so no release lands in a pointer channel of its
own. A calendar series publishes `beta-26.5`, `beta-26.5-1`, …, `stable-26.5`,
`stable-26.5.1`, … and `hotfix-26.5.2`; a dated series `beta-2026-09-27`,
`beta-2026-09-27-1`, …, `stable-2026-09-27`, `stable-2026-09-27.1`, … and
`hotfix-2026-09-27.1`. The two schemes rank on one calendar (§2.1): a dated series sits
between the calendar series of its month and the next — after `26.9`, before `26.10`. The
latest stable a hotfix builds on is picked in that same order.

The script refuses (and the workflow fails) to publish a tag that would not outrank its
channel's latest release, because quiver offers a channel's highest-ranked member and
would never offer it, while GitHub would still mark it the latest release that
`install.sh` / `install.ps1` download. A beta must outrank the latest beta, and the stable
its series would become must outrank the latest stable; a stable must outrank the latest
stable; a hotfix the latest hotfix. So `beta/2026-11-02` after `stable-26.11.3` (it would
rank `26.11.2`), a late `beta/26.5.3` after `stable-26.11`, or `beta/26.6` after
`stable-2026-09-27` are refused rather than published and never offered. Every stable is
created with `--latest`, which keeps GitHub's latest release the highest-ranked stable.

---

## 11. API shape

`ns@selector` is the key on every route. Neither `POST /v0/arrow/{ns}` nor
`PATCH /v0/arrow/{ns}` takes a body: the selector is in the path, and an update always
moves to what the selector points at.

`GET /v0/arrow/{ns}` (`ArrowDetailDTO`) carries the row state:

| Field | Meaning |
|---|---|
| `namespace` | The identity, `ns@selector` |
| `selector_kind` | `pin`, `channel`, `constraint` or `commit` — the stored kind's family (§2.3); the zero kind is spelled `pin` |
| `resolved_ref` | `Resolved.Ref` |
| `installed_commit` | `Resolved.Commit` |
| `available` | `{ref, commit}` of what is ahead; omitted when current |
| `outdated` | `true` exactly when `available` is set |
| `license`, `user_installed`, `installed_at`, `last_used_at`, `state`, `active_run`, `last_return` | Unchanged catalog and runtime fields |

`GET /v0/arrow` groups rows by bare namespace. Each `versions[]` entry is
`{ref, resolved_ref, state, installed_at, last_used_at, startable}`, where `ref` is the identity's
selector (always set), `resolved_ref` the installed ref, and `installed_at` / `last_used_at`
are omitted until they happen.

`POST /v0/arrow/{ns}/adopt` takes `{"resolved_ref"}` and registers the identity as already
installed at that ref (§10.1).

`PATCH /v0/arrow/{ns}` answers with the update result in `data`: `available` for an
installed row that has something ahead, or the dependency diff for a row it advanced
(§8.1).

`GET /v0/arrow/{ns}/manifest` returns the manifest as its author wrote it under `manifest`
(`metadata`, `variables`, `netbridge`, `targets`, `readme`). Row state is never there; it
belongs to the detail.

`GET /v0/arrow/{ns}/channels` lists the channels a repository publishes, for picking a
selector at install time.

Removed from the wire with this model: `channel`, the stored ref-name and
tracking-policy fields of the old detail DTO, the update body's channel/ref/upgrade
options, and `POST /v0/arrow/{ns}`'s channel option.

---

## 12. Path-safe identities

A selector can carry characters a filesystem cannot hold (`v1.*`), and two identities must
never share a path or nest one inside the other, so every path component derived from an
identity is encoded before it reaches the disk (`internal/engine/vault/internal/pathsafe/`,
[vault.md §4.1](../../vault.md)):

| Where | Encoding |
|---|---|
| Manifest cache filename (`vaultPath/`) | `url.PathEscape` of the bare namespace, `@`, then the selector as one identity segment — `github.com%2Fchar2cs%2Fcrowbar@v1.%2A.md` |
| Workdir directory (`namespacesPath/`) | The bare namespace as directories; the last is `repo@<selector as one identity segment>` — `crowbar@release%2F1.0` |

The identity segment percent-encodes `/` (so `@release/1.0` is never inside `@release`'s
workdir, and uninstalling one never deletes the other's files), upper-case letters and
non-ASCII bytes (so `@Nightly` and `@nightly` stay apart on case-insensitive filesystems),
the Windows-reserved characters `<>:"|?*\`, `%`, `~`, control characters and a trailing `.`
or space. A name over 96 bytes is cut and suffixed with a digest of the full identity, which
keeps a workdir under a typical Windows home well under `MAX_PATH`.
A plain lower-case tag or branch keeps its spelling, so its layout is unchanged; a workdir
or cache entry an earlier layout created (a selector with `/` nested as directories, or one
with upper-case letters) is still found where it is, so no installed arrow loses its files.

## 13. Worked examples

### 13.1 `crowbar@nightly` — a rolling tag moves

The repository publishes a tag `nightly` that CI force-moves to every new build.

1. `quiver install github.com/char2cs/crowbar@nightly`: `nightly` is not classified into
   an ordered channel, so it is a pointer channel and the row is
   `crowbar@nightly`, kind `channel`, `Resolved{nightly, a1b2…}`.
2. CI moves `nightly` to `c3d4…`. The next check's target is `{nightly, c3d4…}`; the ref
   name is the same but the commit differs, so `Available = {nightly, c3d4…}` and the
   runtime shows `outdated`.
3. `quiver update github.com/char2cs/crowbar@nightly` runs the bracket: the manifest at
   `c3d4…` is staged, its `update:` steps run with `${REF} = nightly`, the commit step
   confirms `nightly` still points at `c3d4…`, and the row advances to
   `Resolved{nightly, c3d4…}`, `Available = nil`.
4. Had CI moved `nightly` again while the update ran, step 3's commit would have found a
   different commit and stamped nothing: the row stays outdated and the next update picks
   up the newer build.

### 13.2 `crowbar@stable` — a release keeps its identity

1. The repository has `v1.2.0`. `quiver add github.com/char2cs/crowbar` has no selector;
   the default channel is `stable`, so the row is `crowbar@stable`, kind `channel`,
   `Resolved{v1.2.0, …}`. `${REF}` is `v1.2.0` at install.
2. `v1.3.0` is tagged. The check finds the channel's latest member is `v1.3.0`:
   `Available = {v1.3.0, …}`.
3. `PATCH /v0/arrow/github.com/char2cs/crowbar@stable` reports `available: {ref: "v1.3.0",
   …}` and changes nothing else, because the row is installed.
4. `POST /v0/runtime/github.com/char2cs/crowbar@stable/update` runs `v1.3.0`'s `update:`
   steps with `${REF} = v1.3.0` and advances the row to `Resolved{v1.3.0, …}`. The identity
   is `crowbar@stable` before, during and after: the same workdir, the same runtime
   aggregate, the same API key.

### 13.3 A legacy row

A row written before selectors existed is keyed by the ref it resolved to, say
`crowbar@v1.2.0`, and carries no `SelectorKind` and no `Resolved`.

1. The zero kind is `pin`, so it follows exactly `v1.2.0`; it is never reinterpreted as a
   channel.
2. Its `Resolved.Commit` is empty, so its first check reports it outdated once, with
   `Available = {v1.2.0, <commit>}`.
3. One update (or, for an uninstalled row, one `PATCH`) records the commit. From then on it
   is an ordinary pin: outdated only if the `v1.2.0` tag is moved.

To follow a channel instead, uninstall `crowbar@v1.2.0` and install `crowbar@stable`.

---

## 14. Cross-references

| Topic | Document |
|---|---|
| `Namespace`, `Arrow`, `DependencyEdge`, `ArrowState` types | [../../domain.md](../../domain.md) |
| Manifest schema, `tools:`/`services:` syntax, `${REF}` | [./arrow.md](./arrow.md) |
| `Snapshot`, `ResolveArrowAtCommit`, selector and drift functions | [../../manifold.md](../../manifold.md) |
| DFS dependency walk, cycle detection | [../../deptree.md](../../deptree.md) |
| Vault keying, path encoding, sweep | [../../vault.md](../../vault.md) |
| Routes and DTOs | [../../http-api.md](../../http-api.md) |
