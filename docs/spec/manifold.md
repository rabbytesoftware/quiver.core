# Quiver — Manifold

## 1. Purpose

`manifold` is the engine that resolves a `Namespace` (`domain/user/repo[/auid][@ref]`) to a fully validated, OS-compiled domain aggregate. The app layer hands it a namespace and gets back either a `*domain.Arrow` (with `Targets` precompiled for every supported `domain.OS`) or a `*domain.Collection` (with arrow entries materialized as namespaces). The app layer never sees git, HTTP, YAML, JSON Schema, or markdown.

Manifold is an in-memory pipeline. It does **no** disk I/O and emits **no** events. Its only state is a TTL-bounded, in-memory cache of ref snapshots (§2.1); manifest caching is the job of `vault`, orchestration the job of `runtime`. Manifold is resolution + validation.

The package lives at `internal/engine/manifold` and is composed of five concrete sub-modules: `resolver`, `translator`, `compiler`, `ruleset`, and the in-package `manifold` service that wires them together.

---

## 2. Public API

The `Manifold` interface is the only surface the app layer imports.

| Method | Inputs | Outputs |
|---|---|---|
| `ResolveArrow` | `ctx`, `namespace` | `*domain.Arrow`, raw `[]byte`, resolved filename, `error`. The arrow has no `Namespace`, except when Fletcher drafted it from another ref than the one asked for (a branch whose release assets are under a tag): then it is the bare namespace at that ref. |
| `ResolveCollection` | `ctx`, `namespace` | `*domain.Collection`, `error` |
| `ParseArrow` | raw `[]byte` | `*domain.Arrow`, `error` |
| `ParseCollection` | raw `[]byte`, `domain.Namespace` (collection ns) | `*domain.Collection`, `error` |
| `ResolveFoundArrow` | `ctx`, `namespace` | as `ResolveArrow`, for a repository Core found by itself: raw files only, never a clone (§4) |
| `ResolveArrowAt` | `ctx`, `namespace`, `path` | as `ResolveArrow`, at an explicit path inside the repository. For a caller that already knows where the file is. |
| `ResolveArrowAtCommit` | `ctx`, `namespace`, `ref`, `commit` | as `ResolveArrow`, fetched at `commit` (falling back to `ref`) and stamped with `namespace` |
| `ListChannels` | `ctx`, `namespace` | `[]ChannelInfo`, `error` |
| `Snapshot` | `ctx`, `namespace` | `domain.RefSnapshot` (cached), `error` |
| `FreshSnapshot` | `ctx`, `namespace` | `domain.RefSnapshot` (read live, refreshes the cache), `error` |
| `Found` | — | an `ArrowReader`: `ResolveArrow`, `ResolveArrowAtCommit` and `ParseArrow`, from raw files only |
| `Patient` | — | a `Patient`: `Snapshot` and `ResolveFoundArrow`, which leave a host alone that asked to wait, and `StillAsked` |
| `Stars` | `ctx`, `namespace`, `known`, `checkedAt` | the stars of the namespace's repository and when they were asked for, `error` when they are to be asked for again |

`ResolveArrow` returns the raw bytes alongside the parsed aggregate so the app layer (Vault, primarily) can persist exactly what was fetched without re-serializing. The filename is whichever of `ARROW.md` / `arrow.yaml` / `<auid>.md` / `<auid>.yaml` was actually picked up.

`Parse*` skip the resolver entirely — they translate, validate, and compile bytes already in hand. Used in tests, by the wizard for ad-hoc validation, and anywhere the bytes come from a non-resolver source.

The parsing itself: translate, the rules before compiling, compile, the rules after. Every error `ParseArrow` returns wraps `ErrInvalidManifest`, so a caller can tell bad content from a failed fetch without reading the text. `ResolveArrow` and `ResolveCollection` hand it what they fetched.

`ResolveArrowAtCommit` is how every install, adoption and advance reads a manifest: at the commit the selector points at (`namespace.WithRef(commit)`), which raw-file hosts serve as a ref. `ref` is the ref that commit was resolved from (`Resolved.Ref`, the update's target ref, or the admitted ref of an adoption). When the fetch at the commit fails for any reason other than an invalid manifest, a repository or a manifest that is too large, or a host that asks to wait — a self-hosted git server usually serves tags and branches only — it falls back to `namespace.WithRef(ref)`: the resolved ref, never the namespace's own selector, which for a channel or constraint (`stable`, `v1.*`) names no git ref at all. No fallback runs when `ref` is empty or is the commit itself. The ref may have moved since it was resolved. Only the update bracket verifies the commit afterwards (its snapshot re-check before it stamps anything); an add or an adoption on such a host records the snapshot's commit, so a tag that moved in between is simply offered as an update by the next check.

`Stars` (`manifold/stars`) is handed the number the caller has and when that was asked for, and gives both back unchanged until `arrows.star_ttl` (default `24h`) is over. Then it asks the host of the namespace. Without a number in the answer, without an answer, or without a host that serves the namespace, the known number stays and counts as asked for now. A limit that names its time, and a caller that was cancelled, are the error: nothing was learned, and the next call asks again.

The host's own `RepoMetadata` has a nil `Stars` when it doesn't say, which is not the same as 0. Only GitHub answers: its repository API, one metered request per repository, whose answer the provider keeps for one hour and whose failure for ten minutes. A repository that moved is followed by its redirect. Every other host is `ErrNoRepoMetadata`. A limit GitHub names with a time holds for every repository: until it is over, the answer is that limit with what is left of it, and no request is made. Who stops waiting leaves at once, and the request goes on for the others. The only caller is the arrow repository's version check ([subscriptions.md](./subscriptions.md)); Fletcher never asks it (§4.1).

`Patient` hands out the view of the manifold for who goes through many repositories nobody named, which is discovery (`manifold/patience`). After a host asked to wait, for its refs, its raw files or anything a draft needs, the view's `Snapshot` and `ResolveFoundArrow` answer for every repository of that host with a `*resolver.HostBusyError` that has what is left of the time, at least a minute, and ask nothing. `StillAsked` gives that error without asking. There is one view for each manifold. Only it reads and writes that memory: a busy answer discovery got holds nobody who asks the manifold itself.

`Found` hands out the same readings from raw files only, for the arrow store's reading of what nobody named (§4).

### 2.1 Ref snapshots, selectors and drift

`Snapshot` reads every tag (annotated tags peeled to their commit), every branch and the `HEAD` branch of a repository in one ref advertisement (`git ls-remote`, in-memory `gogit.Remote.ListContext`) and returns them as one `domain.RefSnapshot`. It is cached per bare namespace for the manifold's cache TTL, which production wiring ties to `arrows.version_check_ttl`, with the same fallback of `1h` as the version check, so that a cached answer never outlives the time after which a check is due; `FreshSnapshot` bypasses and refreshes that cache for decisions that must not act on a view up to a TTL old (version checks, the update commit). `ListChannels` is `ChannelsOf` over a `Snapshot`.

Everything else is a pure function of a snapshot, re-exported from the package root:

| Function | Purpose |
|---|---|
| `ChannelsOf(snap)` | Buckets tags into channels: ordered channels by classified name, every unclassified tag as its own pointer channel, and the `HEAD` branch only when there are no tags. Sorted `stable` first, then ordered channels, then pointers, each by name. |
| `DefaultChannel(snap)` | The channel a refless namespace follows: the first entry of `ChannelsOf`. |
| `ClassifySelector(selector, snap)` | The refined `SelectorKind` of an identity's selector: an ordered, pointer or default-branch channel, a tag or branch pin, a constraint or a commit (versioning §2.3). |
| `RefCommit(kind, selector, ref, snap)` | The commit `ref` names right now, looked up where a row of that kind keeps its refs (tags or branches). The update commit's re-check uses it. |
| `Target(kind, selector, snap)` | What a selector points at now, as `domain.Available{Ref, Commit}`. |
| `Drift(kind, selector, resolved, snap)` | Whether a row that has `resolved` installed is behind, and its target. |

A snapshot is the only remote view any of them sees, so a decision can never combine two inconsistent reads. There is no latest-release permalink lookup: a refless namespace is decided from the tag snapshot alone, on any git host. See [manifests/v0/versioning.md §2, §5 and §6](./manifests/v0/versioning.md).

Fletcher's ref selection (§4.1) reads the same snapshot: its latest stable release is the `stable` channel's latest tag, its unstable fallback the first other listed channel that is not the default-branch fallback, and its default branch the snapshot's `HEAD`.

**Layout.** Snapshots, selectors, drift and admission are the versioning subengine (`internal/engine/manifold/versioning`), shaped like Fletcher: its root is only the public API — `versioning.go` (`New`, which builds the TTL-bounded `Snapshots` cache over a `RefLister`, and the pure functions above plus `Admit`, `LatestStable` and `DefaultBranch`) and `errors.go` (`ErrUnknownSelector`, `ErrNotAdmitted`). The implementation is in `versioning/internal/`: `snapshot` (the cache), `selector` (channels, classification, ref lookup), `drift` (`Target`, `Drift`) and `admit` (`Admit`). Manifold builds it itself from its constraint resolver, clock and cache TTL; its `Snapshot`/`FreshSnapshot`/`ListChannels` methods and the root functions (`manifold.Drift`, `manifold.ClassifySelector`, …) only delegate to it. Versioning imports neither the manifold root nor Fletcher.

The constructor `New(fetchTimeout time.Duration)` builds a default Manifold with HTTP+git fetchers and the v0 translator registries. `NewWithResolvers` exists for tests that need to inject stub resolvers.

---

## 3. End-to-end flow

```mermaid
flowchart LR
    NS[Namespace] --> R[Resolver]
    R --> B["[]byte raw bytes"]
    B --> T[Translator]
    T --> M["Module<br/>(Manifest, Precompiled, Selector)"]
    M --> RP[Ruleset.ValidatePrecompile]
    RP --> C[Compiler]
    C --> A["*domain.Arrow<br/>with Targets map"]
    A --> RC[Ruleset.ValidateCompiled]
    RC --> OUT[Final Aggregate]
```

For arrows the ordering is deliberate — precompile rules need access to the abstract `PrecompiledTarget` map (with bases, glob keys, `Overrideable` values) before flattening. Compiled rules need the OS-specific `Target` map after the selector has resolved bases, globs, and overrideables. Each phase runs all of its rules concurrently and aggregates failures into a single `RuleErrors` value.

For collections the flow is shorter: resolve → translate → `ValidateCollectionEntries` → `deriveArrows` (path entries become namespaces under the collection's bare namespace) → `ValidateCollection`.

---

## 4. Resolver

The resolver layer takes a `Namespace` and returns raw manifest bytes plus the filename it was found at. It composes two `Fetcher` strategies in priority order:

| Fetcher | When it applies | How it fetches |
|---|---|---|
| `httpFetcher` | `namespace.Domain()` is in `metadata.GetPlatforms()` (currently `github.com`, `gitlab.com`, `bitbucket.org`) | Single `GET` against the platform's `RawURL` template, substituting `{user}/{repo}/{branch}/{file}`. Branch defaults to the platform's `DefaultBranch` (currently `main`) unless `namespace.Ref()` overrides it. |
| `gitFetcher` | Always, for what a person named (universal fallback); never for what Core reads by itself | Asks the server for the one commit `Ref()` names, as a tag, a branch, or a commit when the server serves commits, and for the one file, over git's own protocol, into a folder that is removed afterwards. See below. |

The resolver hands each fetcher that returns `CanResolve(ns) == true` the full candidate list, in fetcher order: every candidate over HTTP, then every candidate via git. First success wins. When none succeeds, the failures are returned together, and only absence everywhere is `ErrManifestNotFound`.

**Who asks decides whether git may be asked.** The caller says it, by the method it takes.
`ResolveArrow` and the other methods are for what a person named: a view, an add, an install, an
update, a collection. `ResolveFoundArrow` is for what nobody named: every candidate of a search and
of the home refresh (`discovery.verifyOne`), and the members of a collection that live in other
repositories (`manifold.Found` wraps a manifold so that all its arrows are read this way).
It reads raw files only and never takes git's way: such a pass goes over dozens of popular
repositories at once, and a host that refuses its raw files for a while would turn it into as many
clones. A version check reads only the refs, and the manifest again only of an arrow that was drafted
by earlier rules (§4.1, **Name**).

A namespace that carries a ref is settled by HTTP alone when HTTP can answer: if the host's raw
URL at that exact ref returns 404 for every candidate, the HTTP fetcher reports
`resolvers.ErrAbsentAtRef` and the resolver returns `ErrManifestNotFound` without cloning. A
clone could only confirm the absence, and on large repositories (`astral-sh/uv`,
`torvalds/linux`) it times out first, which would keep Fletcher from ever running. Any non-404
answer (5xx, 429, transport failure) on any candidate is a failure, not absence. It ends the asking
over HTTP, so the other names don't each wait as long again, and git is asked
next: a person whose network blocks a host's raw files can still add, install and update what they
name. A refless namespace guesses the host's default branches, so a 404 there is not definitive and
git still runs. A ref naming a branch trusts the raw 404 too: a manifest
pushed to that branch moments ago can still 404 while the host's raw CDN serves a cached miss,
so Fletcher may synthesize for it until the cache expires. The declared manifest wins on the
next re-resolve (vault TTL, refresh or update), so this only delays the switch.

**What a fetch through git costs** (`resolvers/git.go`). The snapshot of one commit is fetched, as deep
as that commit, for a tag, else a branch, or for a commit where the server gives one out by its hash. It goes to a folder of its own
under `~/.quiver/clones` and never into memory; no files are checked out, the manifest is read from the
objects. The folder is removed however the fetch ends, and what a killed Core left there goes when the
next one starts. A fetch may write a pack of 256 MB. More ends it with `ErrRepositoryTooLarge`, and the person
reads that the repository is too large. go-git unpacks each object in memory while it indexes the
pack. So the pack is looked through first, and an object of more than 128 MB ends the fetch the same
way; a delta counts as what it makes. For that the pack is on the disk twice for a moment. Every read
of these files asks whether the fetch is still wanted, because go-git looks at the context only while
it downloads.

A manifest that is a symbolic link is followed inside the repository. One that leads out of it, in a
circle or to nothing is no file, and neither is one behind a linked folder.

**A manifest has 4 MB at most**, over HTTP and through git. A larger one is `ErrManifestTooLarge`, and
nobody is asked for it a second time.

Filename candidates per call:

| Resolution | Candidates (in order) |
|---|---|
| `ResolveArrow` for `domain/user/repo` (3 segments) | `ARROW.md`, `arrow.yaml` |
| `ResolveArrow` for `domain/user/repo/auid` (4 segments) | `<auid>.md`, `<auid>.yaml` |
| `ResolveCollection` | `COLLECTION.md`, `collection.yaml` |

The HTTP-first design gets a TLS-only round trip on the happy path for the three known platforms; git is reserved for self-hosted forges and other domains the HTTP fetcher cannot match. There is no auth — only public repos.

```mermaid
sequenceDiagram
    autonumber
    participant App as App layer
    participant M as Manifold
    participant R as resolver
    participant H as httpFetcher
    participant G as gitFetcher
    participant Web as Remote forge

    App->>M: ResolveArrow(ctx, ns)
    M->>R: ResolveArrow(ctx, ns)
    R->>R: derive filename candidates
    loop each filename × each fetcher
        alt H.CanResolve(ns)
            R->>H: Fetch(ctx, ns, file, timeout)
            H->>Web: GET raw URL
            alt 200
                Web-->>H: bytes
                H-->>R: ([]byte, nil)
            else 404
                H-->>R: ErrNotFound
            else other
                H-->>R: ErrFetchFailed
            end
        end
        alt H failed, or found nothing without a ref
            R->>G: Fetch(ctx, ns, file, timeout)
            G->>Web: the commit, its trees, the one file
            alt found
                G-->>R: ([]byte, nil)
            else missing path
                G-->>R: ErrNotFound
            else transport
                G-->>R: ErrFetchFailed
            end
        end
    end
    R-->>M: (bytes, filename, err)
```

Every fetch derives a `context.WithTimeout(ctx, fetchTimeout)`. The timeout is constructor-injected and defaults to 30s; a tighter caller deadline always wins. The git fetcher looks for `Ref()` among the tags, then among the branches; without one it takes the head. A full commit is asked for as it is when the server offers `allow-reachable-sha1-in-want`, and is `ErrFetchFailed` otherwise.

Resolver-side errors:

| Sentinel | Meaning |
|---|---|
| `resolver.ErrNotFound` | Manifest file does not exist at any candidate path on the remote (HTTP 404 or missing path in the fetched tree), or the repository itself doesn't: its refs are refused with "repository not found" or with "authentication required", which is how GitHub answers for one that isn't there or is private. |
| `resolver.ErrManifestNotFound` | Wraps `ErrNotFound`; returned only when **every** fetcher definitively reported the file absent, or when HTTP alone reported it absent at a pinned ref (`resolvers.ErrAbsentAtRef`, see above). A transport, timeout or rate-limit failure on any fetcher that ran keeps its own error instead. This is the only error that lets Fletcher run (§4.1). |
| `resolver.ErrFetchFailed` | Network/transport failure: non-2xx HTTP status, a failed fetch through git, body read error, etc. |
| `*resolver.HostBusyError` | Wraps `ErrFetchFailed`: the host answered 429, or 403 with a time to wait, which it carries. The other candidate names are not asked for. Over git only a 429 is seen, because go-git drops the headers of a 403. Until that time is over the host is not asked again for what it refused, and whoever wants it gets this error with what is left of the time. Raw files and refs are counted apart, also on a host that serves both under one name, and a fetch through git for something a person named goes on. Only discovery uses the view `Patient` hands out (§2), which leaves the whole host alone and for at least a minute; an add, an update and a version check don't, because what nobody named may wait for a host and what a person asked for may not. |
| `resolver.ErrManifestTooLarge` | Wraps `ErrFetchFailed`: the manifest has more than 4 MB. |
| `resolver.ErrRepositoryTooLarge` | Wraps `ErrFetchFailed`: a fetch through git passed its limit on disk. |
| `resolver.ErrUnsupportedPlatform` | Reserved for namespaces whose domain neither HTTP nor git can serve (currently unused — git is universal). |

### 4.1 Fletcher — synthesized manifests

Fletcher (`internal/engine/manifold/fletcher`) synthesizes an `arrow@v0` manifest for a
repository that ships no `ARROW.md` / `arrow.yaml`, from its release assets, README and public
repo page. It outputs manifest **bytes**, never a `domain.Arrow`: the bytes enter the normal
translate → ruleset → compile pipeline with filename `ARROW.md`, exactly like a declared
manifest, and double as a ready-to-PR `ARROW.md`.

**Layout.** The package root is only the public API: `fletcher.go` (`Fletcher`, whose one method
`Recover(ctx, ns, cause)` is the single call `ResolveArrow` makes; `Releases`, the release
questions Fletcher asks manifold; `New`) and `errors.go` (`NotFletchableError`, its reasons,
`ErrNotFletchable`). The implementation is in `fletcher/internal/`: `fallback` (when to run, ref
selection, error mapping), `gather` (the per-tag build: sources, repo page, README, fetch bounds,
draft), `naming`, `confidence`, `picker`, `readme`, `forge`, `media` and `models`. Manifold builds its
Fletcher itself when constructed with `manifold.WithFletcher(true)`, from its own host lookup and
fetch timeout (0 means 30 s, as for the resolver). `Releases` is a struct of three functions
Fletcher calls; manifold fills it with its own methods, each answering from its ref snapshot
through the versioning subengine (§2.1): `LatestStable` is `ResolveLatestStable` (the `stable`
channel's latest tag), `Channels` is `ListChannels` (`ChannelsOf`), and `DefaultBranch` is
`ResolveDefaultBranch` (the snapshot's `HEAD`); nothing outside manifold builds one. `Fletcher` and
`Releases` are declared in `fletcher/internal/models` and aliased from the root. Fletcher imports
neither the manifold root nor versioning.

**When it runs.** `ResolveArrow` falls back to Fletcher only when all of these hold:

- the flag `manifold.fletcher.enabled` is `true` (the default; read once at construction
  by the engine container and passed to `manifold.WithFletcher` — a change needs a daemon
  restart);
- the resolver returned `resolver.ErrManifestNotFound` — never on a network, timeout or
  rate-limit error, so a real manifest is never silently replaced;
- the namespace is not quiver-hosted (4 segments).

A declared manifest always wins: every re-resolve (update, refresh) tries the declared file
first, so a maintainer's `ARROW.md` takes over the moment it exists. With the flag off, nothing is
synthesized: `ErrManifestNotFound` surfaces as not found, and an already installed inferred arrow
keeps working from its cached manifest.

**Ref selection.** The namespace's ref is tried first. When it has no release and the ref is
empty or a default branch, Fletcher retries on `ResolveLatestStable`, then on the latest tag of
the newest non-stable channel (`ListChannels` re-ordered by
`resolvers.NewestFirst`: highest version core first, pointer channels last; the default-branch
fallback entry is skipped), never an older channel just because its name sorts first; a
prerelease-only repository resolves this way. An exact tag with no release never falls back. No release is ever published under a commit, so
when `ResolveArrowAtCommit` (§2) reads a manifest at a selector's target commit Fletcher finds
none there, and the read falls back to the resolved ref — the tag whose release it drafts from.
If no draft was produced and any of those lookups failed with anything other than
`ErrNoLatestStable` / `ErrNoTagInChannel` (for example `ls-remote` failing), that lookup error
is returned rather than `no_release_assets`, even when the other lookup did yield a tag that was
tried: a failed lookup means a release may exist that was never seen.

**A branch has no release of its own.** Drafting from releases when asked for a branch is what
lets discovery build an arrow at the default branch a search named and file it under the tag it
drafted from. A catalog row, though, is what it follows: a draft built from another release is
not what the branch holds. `ResolveArrowAtCommit`, and the arrow store's resolver for a preview
at an explicit ref, therefore treat a draft whose ref differs from the one asked
(`fletcher.DraftedElsewhere`, also as `manifold.DraftedElsewhere`) as no manifest: `resolver.ErrManifestNotFound` wrapping
`NotFletchableError{Reason: not_a_release}` (`manifold.NotARelease`), which the API answers with
404. So `repo@main` on a repository without an `ARROW.md` is not found, while `repo@v1.2.0`,
`repo@stable` and a pointer channel such as `repo@tip` install the release they name.

**Host sources.** Fletcher reaches the host only through `hosts.Host`, the same contract the
declared-manifest lookup uses: `ReleaseAssets`, `RawFileURL`, `BlobFileURL`, `RepoPageURL`,
and `OwnerAvatarURL`. Everything else it fetches itself through `core/fns` (see **Fetch bounds**). It
makes **no** metered API call (GitHub's is 60/h unauthenticated, and a build that waited on it stalled
once that was spent): everything it reads is an unmetered page or raw file:

| Source | Where it comes from |
|---|---|
| Release assets | GitHub provider: `github.com/<repo>/releases/expanded_assets/<tag>` HTML fragment — asset names, download URLs, `sha256:` digests. A fragment whose shape stops matching fails loudly, never with a partial list. A 404 is an empty list. |
| README, icon probes | `RawFileURL` (`raw.githubusercontent.com`). |
| Repo page | `RepoPageURL` (`github.com/<repo>`), parsed by Fletcher for the banner and as the description fallback. |
| Owner avatar (icon fallback) | `OwnerAvatarURL`: the stable, unmetered `github.com/<owner>.png` (`owner_avatar_url` in `metadata.yaml`), fetched once through the same 64 KiB prefix probe and image sniff as any icon, and stored as that stable URL, never the `avatars.githubusercontent.com` address it redirects to. A host with no template returns `""`. |
| Description | The repo page's `<meta name="description">`, or its `og:description` when it has none (see **Repo page**). A host with no repo page has none. |
| README links | `RawFileURL` for images, `BlobFileURL` for other relative links, both pinned to the ref. |

On GitLab the provider uses the public REST API anonymously (500/min) for release assets only:
`release_api_url` — one asset per `assets.links[]` entry (source archives ignored), URL =
`direct_asset_url`. Digest, first hit wins: the generic package file's `file_sha256`
(`packages_api_url`, one lookup per package; 401/403 is a miss), then a checksum file among the
links (`checksums.txt`, `sha256sums[.txt]`, `*checksums*.txt`, `X.sha256`; names mentioning another
algorithm are skipped; ≤ 1 MiB; fetched only over https, every redirect hop included, and only
while an installable asset still lacks a digest; any failure is a miss). Names match on the link
name and on the basename of the link and download URLs; an entry listed twice with different
digests is dropped. An asset whose link or download URL is not https never carries a digest, so
the picker drops it. A 404 on the release is an empty list. The README, icon probes and repo page
(`gitlab.com/<repo>`) come through `RawFileURL` and `RepoPageURL` exactly as on GitHub. A host
with no `OwnerAvatarURL` template has no avatar fallback.

**Repo page.** Fletcher reads the page's description and Open Graph tags with one host-agnostic rule set: text or
images that name the repository's own `owner/repo` slug are the site's template, not the
author's. `<meta name="description">` is the description, after a trailing ` - <slug>` and every
sentence naming the slug are dropped. `og:description` counts only on a page without it: GitHub encodes that one
twice and cuts a long text. It counts too where the other one is only the repository's name before it
(`<repo> - <text>`, as Gitea writes it). The text is decoded once, by the HTML parser. `og:image` is a banner candidate only when its URL does not
name the slug and its sniffed dimensions (one capped fetch) are banner-shaped; it is never an
icon. A host with no repo page (`RepoPageURL` empty) contributes neither.

URL templates live in `internal/core/metadata/metadata.yaml`.

**Name.** `naming.Name` is the only place that decides what a drafted arrow is called. The first that applies:

1. The title of the README, when the repository confirms it: without signs, spaces and case it is the
   owner, the repository (each also without the generic words at its end) or the product a picked
   release file is named after. A title that isn't confirmed is tried again without the generic
   words at its end, so `Nextcloud Desktop Client` is `Nextcloud`.
2. The owner with capitals, when the repository's name is made of generic words only (`desktop`,
   `app`, a platform): `zen-browser/desktop` without a README is `Zen Browser`.
3. The repository's name as it is. When it has no capital, it is spelled as the first picked release
   file that begins with exactly that name, compared without case and separators, and has a capital
   in it: `learnharness` with `LearnHarness-0.9.3-arm64.dmg` is `LearnHarness`. The files are asked in
   the order of the platforms (`domain.AllOS`), and one the picker left out (checksums, signatures,
   sources) is not asked.

The title (`readme.Title`) is the first heading of the first three levels, in Markdown or HTML, without
pictures, links, emoji and marks, and none when it is longer than 40 characters. A heading that is a
sentence is confirmed by nothing, so it is no name. The command and the desktop entry an arrow exposes
keep the repository's name.

`generator.name` is `fletcher/2` since this rule. What `fletcher/1` drafted is `IsEarlierDraft`: the
arrow store doesn't reuse such a copy of the vault for a row, and the version check drafts a row's
manifest again at the release it has (`Advancer.RenewDraft`, the way of `RefreshToTarget`), and a
refresh of the home page drafts again what no row holds, within its budget (`usecases.md`). A row with
a release ahead is left alone, since the update brings the name.

**Which ref a build lives under.** `Recover` reports the ref it actually drafted from, and
`ResolveArrow` stamps it on the arrow's `Namespace` (bare namespace at that ref) whenever it
differs from the ref asked. This matters for a branch: discovery asks for the default branch the
search response named, but a repository whose only manifest is inferred has no release assets at
a branch, so the draft comes from a release tag (the same tag details, add and install pick when
a refless add picks through the stable channel, or the newest non-stable one when there is no
stable). Discovery files the arrow under that tag, so the ref shown in search is the ref
installed. Opening the details of a discovered arrow reads that vault row — a preview reads the
vault at the ref its selector points at — and builds nothing again, and neither does an add, an
adoption or an install: the arrow store reuses a vault copy recorded for the exact release it
records (same ref, same commit; discovery records the tag's commit from the ref snapshot it reads
first) and calls `ResolveArrowAtCommit` (§2) only when no such copy exists. A tag that moved names
another commit, so its old build is never reused. `ResolveArrowAtCommit` stamps the identity over
whatever ref the draft came from. A declared
manifest keeps the branch discovery fetched it from.

**Caching of resolution.** Every ref question — channels, a constraint's match, Fletcher's latest
stable — is answered from the one `Snapshot` cache (§2.1), so the detail sub-endpoints of one
refless namespace list the remote's refs once per TTL, not once each. A failed lookup is never
cached.

**One build.** There is a single Fletcher mode, `Recover` (used by `ResolveArrow`), and it builds
the whole manifest: picks, page metadata, a transformed README (relative URLs absolutized and
pinned to the ref; badge rows, the leading title block and install/download sections stripped;
an English README preferred when the default is CJK-dominant; a literal ` ```arrow ` fence
escaped) and a media cascade: icon from the icon probes, then the owner's avatar from
`OwnerAvatarURL` (unmetered, validated as an image; no README image is ever parsed for media);
banner from the repo page's `og:image` only. Search results, details and adds
all come from this build and the same vault cache.

**Latency and cost.** Once the tag is known, the release assets are asked for alone. Most repositories
a search or a shelf of the home finds have none that can be installed, and then nothing else is
asked. Otherwise the repo page, the README, the owner's avatar and the icon probes are fetched
concurrently, all bound to the caller's context, and a failed repo page comes before a failed
README. Icon probes are an ordered table of
raw-file paths (`src-tauri/icons/…`, then `icon|logo|app-icon` as `png|svg` under the root,
`assets`, `.github`, `docs`, `images`, `icons`, `resources`, `build` and `public`), pinned to the
tag first and then to the repository's default branch (to every branch name the host uses as one
when the refs can't be read), all candidates ranked ref-major and path-minor and
fetched 6 at a time; the highest-ranked accepted candidate wins regardless of which answered
first, and a hit stops every lower-ranked candidate from being fetched. A raster icon must be square within 2% and
at least 128 px; an SVG is judged by its root `<svg>` start tag alone (`width`/`height`, else
`viewBox` when those are missing, non-numeric or percentages) and must be square within 2%; an
unparsable file is never an icon.

The 6 are also what keeps a person from waiting. A pass drafts `search.fetch_concurrency` (8)
repositories at once, so a refresh of the home has 48 icon probes open at most. A host serves about 100
requests of one connection at a time; with more open than that, the README of an arrow somebody is
adding waits behind them and runs out of time.

**Fetch bounds.** Fletcher fetches through `core/fns` and refuses anything but an `http(s)` URL
before calling it. Every fetch is bounded by manifold's `fetch_timeout` through its context;
fns's own fixed client timeout is disabled. Media probes (icon probes, the
`og:image` sniff) stream and read at most 64 KiB. The repo page streams and reads at most 1 MiB
(the tags sit in `<head>`). The README is read whole under `fns.Do`'s own body cap (20
MiB): a 404 moves on to the next README name, while any other status, a transport failure or a
body over the cap is `resolver.ErrFetchFailed`.

**Picker rules (summary).** For each of the six `domain.OS` targets, independently
(`fletcher/internal/picker`):

- Skip checksums/signatures/SBOMs, source archives, debug symbols, docs, language packages,
  mobile packages, shared libraries and fonts — skip words match on token boundaries.
- Classify OS by tokens (`linux|musl|gnu|appimage…`, `darwin|macos|mac|osx|apple…`,
  `windows|win|win64|msvc|mingw…`) or by extension (`.dmg`, `.AppImage`, `.exe`), and arch by
  `arm64|aarch64…`, `x86_64|amd64|x64|64bit…`, `universal`; 32-bit and exotic arches are
  excluded.
- Prefer exact arch, then an arch-less asset assumed to be amd64, then emulation (darwin and
  windows arm64 may run amd64). **Linux arm64 is never assumed.**
- Prefer archive / bare binary / AppImage / dmg; installer-only targets (`.pkg`, `.msi`,
  `.deb`, `.rpm`, …) are dropped.
- Tiebreak on the fewest extra tokens after removing OS, arch, version, libc, extension and
  channel tokens; an asset whose product token equals the repo name beats a suffixed one
  (`zed` over `zed-remote-server`). When candidates of one product still differ only in
  packaging (`zen-x86_64.AppImage` vs `zen.linux-x86_64.tar.xz`), a linux target takes the
  AppImage if the release ships GUI packaging, else the archive; an arch-less `.dmg` with no
  same-stem archive competes with the darwin universal/native picks and wins as the canonical
  GUI package (`Ghostty.dmg` over `ghostty-macos-universal.zip`), while a `.dmg` sharing a stem
  with an archive loses to it. Candidates still differing after the tiebreak refuse the
  target — Fletcher never guesses. A release shipping several unrelated products (none named
  after the repo) yields no pick at all.
- Format follows the file name's extension, never the dots in the product name: an asset ending
  in an archive suffix (`.zip`, `.tar.gz`, `.tgz`, `.tar.xz`, …) is an archive
  (`GitHub.Desktop-arm64.zip`, `Some.App-darwin-arm64.tar.gz`), and only a name without a
  recognised suffix and without a dot in its last six characters is a bare binary.
- `domain.ReleaseAsset.Name` is always the real file name (the download URL's unescaped
  basename). A host that also shows a human label for the file (GitHub's `expanded_assets` page:
  `GitHub Desktop 3.6.6 macOS arm64` for `GitHub.Desktop-arm64.zip`) fills `Label` when it
  differs; the REST-style hosts leave it empty. The picker reads the format, the skip rules, the
  product and the stem from `Name`, and the OS family and architecture from `Name` plus `Label`,
  so an asset whose file name names no OS can still be recognised by its label, and a label can
  never change a file's format. A trailing `setup`/`installer` glued onto the product token
  (`GitHubDesktopSetup`) is not part of the product.
- A pick without a `sha256` digest, whose download URL is not `https`/`http`, or whose file
  name (taken from the download URL) is not a plain `[A-Za-z0-9._+-]` name, is dropped.

`picker.Pick` also carries `Product` (the normalized product token) and `GUI bool`: whether the release ships a GUI package (`.dmg` /
`.AppImage`, the same `shipsGUI` check used to drop GUI installer `.exe`s above).

The forged target installs every format, bare binaries included, with `fetch` (checksum-pinned)
plus `portable`. `fetch` always saves the asset as `${INSTALL_PATH}/.<name>.download` (the
expose name, hidden at the workdir root so its parent always exists and the wizard's expose scan skips it;
`portable` detects the format from content, not the extension), and `portable` installs it into
`${INSTALL_PATH}/<name>`, a directory it owns and replaces on every run (see
[manifests/v0/arrow.md §8.5](./manifests/v0/arrow.md#portable--portable-app)), with
`name: <name>` (`<name>.exe` on Windows targets), so a bare binary, or the one file inside a
single-file compressed asset (`tool-linux-amd64.gz`, `tool.exe.gz`), lands there under that
name. The expose name is capped at 60 characters so `<name>.exe` still fits the 64-character
name rule, loses trailing dots, and gets an `app-` prefix when it would be a Windows device
name.
A "binary" pick whose content is not a native ELF, Mach-O or PE executable (a shell script,
say) fails the install with `unknown format`. Every release and format of an arrow uses
the same two paths, so a reinstall over a workdir that still holds the previous release leaves
nothing of it behind, even when a release switches between an archive, a bare binary and an
AppImage. The target emits no `update` (the steps pin one ref's asset, so an update reinstalls
at the new ref instead, see [usecases.md](./usecases.md)), emits no `uninstall` (everything
lands in `${INSTALL_PATH}`, which the relaxed pairing rule allows), and declares `expose`
entries with `path: auto`, except a bare binary, which gets an explicit `cli` path
(`${INSTALL_PATH}/<name>/<name>`, `.exe` on Windows); a DMG or AppImage gets a `desktop` entry; an archive gets a
`cli` entry, plus a `desktop` entry too on `darwin` or when `pick.GUI` is set.

**Confidence.** Recorded in the manifest as `metadata.generator` (see
[manifests/v0/arrow.md §3.2](./manifests/v0/arrow.md#32-metadatagenerator--synthesized-manifests)):

| Level | When |
|---|---|
| `high` | No warnings: every pick is exact-arch and named after the repo. |
| `medium` | Any `assumed_arch`, `emulated`, `windows_exe_unverified`, `name_mismatch` or `unpinned_rolling_tag` warning. |
| `low` | No platform survives the name-consistency check. |

A pick is name-consistent when its product is the repo name, or equals the release's dominant
product (the repo-named product if any pick has it, else the most common product among the
picks; a tie has no dominant product) **and** the pick's companion tokens all appear in the repo
name. A companion token (`cli`, `api`, `server`, `remote`, `agent`, `daemon`, `client`, `plugin`,
`extension`, `helper`, `headless`, `worker`, `proxy`, `bridge`, `updater`, `go`, `py`, `python`)
marks an asset as a satellite of the main product, so a release whose only product is
`gadget-cli` counts as consistent for repo `gadget-cli` but not for repo `gadget`. Earlier, the picker
already restricts a platform to assets whose companions the repo name carries whenever the release
ships any such asset. Consistency is judged per platform: an inconsistent
platform is **dropped** from the manifest and raises `name_mismatch`; a consistent pick that
merely is not named after the repo (`zen` in repo `desktop`) also raises `name_mismatch` (medium).
`low` is reached only when no platform survives.

**Platforms apart.** `warnings` is the one list of everything raised. The same block also says whose each warning is, so that a client can show the ones for its own machine:

| Warning | Belongs to | Where |
|---|---|---|
| `assumed_arch`, `emulated`, `windows_exe_unverified` | A platform | `platforms.<os/arch>.warnings` |
| `name_mismatch`, `unpinned_rolling_tag` | The whole arrow | `general_warnings` |

A platform is `medium` when it has a warning of its own or the whole arrow has one, and `high` otherwise. Only the platforms that stay in the manifest are listed. A manifest made before this has neither part, and shows only the one list until it is made again.

**Rolling tags.** A ref with no version core (`tip`, `nightly`; see `resolvers.ParseTag`) names
assets replaced on every build, so a pinned `sha256` would fail later installs. Fletcher then
omits the `fetch` checksum from every target, tolerates assets that carry no digest, and raises
`unpinned_rolling_tag` (confidence at most `medium`). Versioned releases still require a digest.

A `low` build is refused: `Recover` returns `NotFletchableError{Reason: low_confidence}` instead
of a manifest, so every synthesized manifest is `high` or `medium`. The generator block is data
for clients to show; nothing outside Fletcher branches on it.

**`NotFletchableError` reasons.** `fletcher.NotFletchableError{Reason}` wraps
`fletcher.ErrNotFletchable`, and `ResolveArrow` wraps it in `resolver.ErrManifestNotFound`: to
every caller outside manifold, a repository Fletcher cannot build is a repository without a
manifest (the app layer's `ErrNotFound`, 404), exactly as with Fletcher disabled. The reason
stays in the wrapped chain for logs:

| Reason | Meaning |
|---|---|
| `host_unsupported` | No host serves the namespace, or the namespace is quiver-hosted. |
| `no_release_assets` | No release, or a release with no assets, at any ref tried. |
| `no_usable_asset` | Releases exist but no OS target produced a usable, checksummed pick. |
| `no_digest` | Releases exist and would have produced a pick, but no candidate asset carries a `sha256` digest (older GitHub releases publish none). |
| `low_confidence` | No platform's pick is consistent with the release's dominant product. |

**Transient failures.** Any other `Recover` failure (a 5xx or 429 on the release
assets, repo page or README, or a failed tag lookup) is wrapped in `resolver.ErrFetchFailed`,
which the app layer maps to `apperrors.ErrFetchFailed` (502). It is never cached.

**Caching.** Fletcher output is cached by the vault like any manifest (24h TTL). Manifold never
touches the vault: caching is the app layer's job. The arrow store's resolver
(`arrow/internal/store/resolver.go`) reads the vault first, else calls `ResolveArrow` and
`PutArrow`s the result. Discovery (both passes) calls `ResolveFoundArrow` at the default branch the
search response named and `PutArrow`s the manifest with the index metadata before streaming it,
so every streamed result is returned by the `GET /v0/search` that follows. A candidate that fails to resolve is skipped, not streamed. A
repository Fletcher cannot build is recorded as confirmed-absent, like any repository without a
manifest, by the arrow store's resolver and by discovery alike (`verifyOne` calls `PutArrowNotFound`
on a definitive not-found). `discovery.Browse`, the query-less pass behind `GET /v0/home`, reads
those markers: it drops a confirmed-absent candidate and answers a vault-fresh one from the cached
manifest, so a repeat pass spends no metered request on either. Discovery's unmarked pass (repositories with no discovery topic) always runs; it is tuned by
`search.unmarked` (`min_stars`, `probe_limit`) and, unlike Fletcher, has no on/off switch
(`manifold.fletcher.enabled` gates only Fletcher). **Caveat:** a confirmed-absent entry persists until the vault TTL
expires, so each of these keeps answering 404 for up to one TTL: a namespace resolved while
Fletcher was disabled (enabling the flag does not retroactively fletch it), a release published
after a `no_release_assets` verdict, and a daemon upgrade whose picker or confidence rules would
now build a repository refused before.

---

## 5. Translator

The translator turns raw bytes into typed in-memory structures and runs JSON Schema validation against the version-specific schema embedded in the binary.

Steps for `Translator.Arrow(data)`:

1. `extractArrowCodeblock` — if `data` is markdown (e.g. `ARROW.md`), pull out the contents of the first `` ```arrow `` fenced block. Otherwise pass through.
2. `extractManifestFromYAML` — unmarshal just the `schema:` (or legacy `manifest:`) string into `ManifestInfo{SchemaType, Version, ManifestKey}`.
3. Reject if `SchemaType != "arrow"`.
4. Look up the version handler in the arrow `Registry` (`v0` is the only one registered today).
5. Validate the YAML body against the handler's embedded JSON Schema (YAML → JSON conversion → `gojsonschema.Validate`).
6. Call the handler's `Parse(data)` → `(*domain.Arrow, map[string]PrecompiledTarget, error)`.
7. Return a `Module{Manifest, Precompiled, Selector}` that the Manifold service feeds into ruleset + compiler.

`Translator.Collection(data)` is the same shape with `` ```collection `` extraction, `SchemaType == "collection"`, the collection registry, and a `CollectionModule{Manifest, Entries}` return — entries are deferred to manifold-level processing so they can be resolved against the collection namespace.

`Translator.ReadSchemaInfo(data)` exposes the cheap front-half (schema-line parse only) for callers that want to peek at version without paying for full validation.

The translator's submodule layout:

```mermaid
flowchart TB
    T[translator] --> AR[arrow.Registry]
    T --> CR[collection.Registry]
    T --> P["parse.go<br/>(extract schema line, validate YAML)"]
    T --> MD["markdown.go<br/>(extract fenced code blocks)"]
    AR -->|register v0| AV0["arrow/v0<br/>(schema.json, mapper, selector, types)"]
    CR -->|register v0| CV0["collection/v0<br/>(schema.json, module, types)"]
```

### 5.1 Markdown extraction

`markdown.go` finds the first fenced block whose opening fence is exactly `` ```arrow `` or `` ```collection `` and returns everything between that line and the next `` ``` ``. Any prose around the block is ignored. If no fence is found, the original bytes are passed through — so plain `arrow.yaml` / `collection.yaml` files still translate normally.

### 5.2 Schema-line parser

`parse.go` accepts both `schema: arrow@v0` and the legacy `manifest: arrow@v0`. The string is split on `@` into `(SchemaType, Version)`; both must be non-empty. `ManifestKey` is just `schemaType + "@" + version` and is used in error messages to identify which registry entry was looked up.

### 5.3 JSON Schema validation

YAML is unmarshalled to `map[string]interface{}` and re-encoded to JSON, then both the schema (loaded from the version handler's `Schema()` / `GetSchema()` method as embedded bytes) and document are passed to `gojsonschema.Validate`. All schema violations are concatenated into a single human-readable error message.

### 5.4 Module/version registry

Each `Registry` maps a version string to a handler interface. New schema versions register a new handler at `NewRegistry()` construction; the registry is stateless after that.

| Registry | Interface | Versions registered |
|---|---|---|
| `arrow.Registry` | `Schema() []byte`, `Parse([]byte) (*domain.Arrow, map[string]PrecompiledTarget, error)`, `Selector() models.Selector` | `v0` |
| `collection.Registry` | `Version() string`, `GetSchema() ([]byte, error)`, `Map([]byte) (*domain.Collection, []CollectionArrowEntry, error)` | `v0` |

There is no version upcasting — an unknown version returns an error and the manifest is rejected.

### 5.5 Arrow v0 mapper specifics

`arrow/v0/mapper.go` walks the YAML struct (`arrowV0`) and produces:

- A `*domain.Arrow` carrying only the version-independent shell: metadata, variables, netbridge ports, what it extends and the types of extension it accepts, in the order the file has them. `Targets` is left empty — the compiler fills it.
- A `map[string]PrecompiledTarget` keyed by the YAML target key (`*`, `linux/*`, `linux/amd64`, `_base`, etc.). Each `PrecompiledTarget` keeps `base`, requirements, tools, services, exports as `Overrideable[string]`, lifecycle (with overrideables), and methods.
- Pre-refactor manifests (no top-level `targets:`) are rejected with an explanatory error; there is no migration shim.
- Step kinds: `run`, `fetch`, `signal`. The synthetic `dependencies` step is rejected if seen in a manifest — the runtime injects it.

### 5.6 Selector (target selection algorithm)

The selector lives next to the arrow v0 module because it is part of the v0 compilation contract. The compiler invokes it once per `domain.OS` via the `models.Selector` interface.

For a given OS:

1. **Filter to non-abstract keys** — keys beginning with `_` are abstract bases that may only appear via `base:` references.
2. **Match candidates** — `*` matches everything; otherwise `path.Match(key, os)`.
3. **Rank by specificity** — `*` = 1, glob containing `*` = 2, exact = 3. Higher wins.
4. **Tie at the top rank** is `AmbiguousTargetError` — fail compile.
5. **No match** is `ErrNoTargetForOS` — silently omitted from `Targets` (some OSes simply aren't supported).
6. **Flatten the base chain** — walk `base:` references depth-first, merging parent into child (requirements field-wise, namespaces child-wins, exports/methods merged maps, step lists child-wins-if-non-nil). Cycles produce a hard error.
7. **Resolve overrideables** — for each `Overrideable[T]`, run the same specificity algorithm against the OS, falling back to `Default` when nothing matches. Tools/services become `DependencyEdge` carrying their `Constraint` from `namespace@ref`. A step's fields go through the same algorithm and keep only the chosen value, as a `Default` with no OS keys, so nothing later can resolve them for another OS.

Steps are not resolved by the domain's `Step.Resolve`: that is an exact lookup of the key. Matching globs can end in a tie, which must be refused as `AmbiguousTargetError` instead of taking whichever key a map hands over first, and `domain` cannot know that error. Only a step with no `Overrideable` field goes through `Step.Resolve`, which returns it as it is.

### 5.7 Collection v0 mapper specifics

`collection/v0/module.go` decodes `quiverV0` and copies metadata into a `domain.Collection`. The arrows array is returned separately as `[]CollectionArrowEntry{Path, Namespace}` because either form is legal in YAML — a bare string is a remote namespace, a `{path: …}` is a local path within the collection repo. Manifold (not the translator) decides what each entry resolves to.

---

## 6. Compiler

`compiler.Compile(manifest, precompiled, selector)` runs once per resolution. For every value of `domain.AllOS()` it calls `selector.SelectTarget(precompiled, os)`:

| Outcome | Action |
|---|---|
| Success | `manifest.Targets[os] = target` |
| `ErrNoTargetForOS` | Skip (this OS isn't supported) |
| `AmbiguousTargetError` | Return wrapped error (compile fails) |
| Other | Return wrapped error (compile fails) |

After this loop `manifest.Targets` is the map the runtime queries by host OS. It may be empty — the post-compile ruleset rejects that case with `no_supported_platform`.

---

## 7. Ruleset

The ruleset is a set of independent business rules composed concurrently. Each rule implements one of two interfaces:

| Interface | Sees | Runs |
|---|---|---|
| `PrecompileRule` | `*domain.Arrow` (shell) + `map[string]PrecompiledTarget` | Before compile |
| `CompiledRule` | `*domain.Arrow` (with `Targets` populated) | After compile |

`arrow.RunPrecompile` and `arrow.RunCompiled` fan out a goroutine per rule, ask the two functions about extensions, collect `RuleError`s under a mutex, and return the aggregated `RuleErrors`. A rule produces zero or more `RuleError{Field, Rule, Message}` records — `Field` is a YAML-path-like locator for IDE pointing, `Rule` is a stable machine ID for tooling, `Message` is the human string. All rule failures unwrap to `aerrors.ErrInvalidManifest`.

### 7.1 Arrow precompile rules

| Rule | Checks |
|---|---|
| `MetadataRule` | `metadata.name` required; `name` ≤ `MaxNameLength`; `description` ≤ `MaxDescriptionLength`. |
| `VariablesRule` | Per-variable `Validate()`; `select` variables must have `values`; variable names unique. |
| `NetbridgeRule` | Per-port `Validate()`; port names unique. |
| `BaseIntegrityRule` | Each target's `base` chain resolves, has no cycle, and all referenced keys exist. |
| `OverrideableKeysRule` | Every key in `Overrideable.OSArch` is either `*` or contains `/` (`linux/amd64`, `linux/*`, etc.). Applies to exports, every step's overrideable fields, and method steps. |
| `OverrideableCoverageRule` | For non-abstract targets, every overrideable string field with no `Default` must cover all `domain.AllOS()` values via `OSArch` keys (using the same `path.Match` rules as the selector). |
| `extensionshape.ExtensionShape` | `extends` names one namespace without a version and a type; every type in `extensions` has a name, a label and a plural, and no text of it is empty, has two `*` in a row or names a value of another arrow. |

### 7.2 Arrow compiled rules

| Rule | Checks |
|---|---|
| `ToolsServicesRule` | A namespace cannot appear in both `tools` and `services` of the same compiled target. |
| `ExportStaticRule` | Export values cannot contain `${…}` — exports are static strings. |
| `VariableRefsRule` | Every `${TOKEN}` in `run.command`, `fetch.url`, `fetch.to` must reference a known variable, netbridge port, or one of the built-ins (`WORKDIR`, `INSTALL_PATH`, `ARROW_NAMESPACE`, `PLATFORM`, `REF`). `PARENT_PATH` is one of them only in the `run.command` of an arrow that extends another, `preinstalled` left out; anywhere else, `fetch.checksum` included, it is refused, also when a variable or a port has that name. Tokens with `.` or `:` are treated as module-scoped and skipped. |
| `ServicePackageRule` | A manifest cannot mix service targets (with `execute`) and pure package targets (without `execute`). |
| `LifecyclePairsRule` | `install`/`uninstall` must both be present or both absent. `stop` requires `execute`. |
| `ServiceConsumerLifecycleRule` | A target that declares `services:` must define both `execute` and `stop`. |
| `TimeoutFormatRule` | Step timeouts (default value only) match `^\d+[sm]$`. |
| `MethodStatesRule` | Method `available_in` values are `ready` or `running`. |
| `NoDependenciesStepRule` | `type: dependencies` must not appear in any manifest step — the runtime injects the synthetic dependency-resolve step. |
| `extensionlimits.ExtensionLimits` | A manifest with `extends` has nothing that no extension may have, on any system it serves. |

After all compiled rules run, the manifold ruleset adds one more check: `len(manifest.Targets) == 0` becomes a `no_supported_platform` rule failure, so a manifest that compiles cleanly but yields zero usable targets fails fast.

Whether an extension fits the arrow it extends needs both manifests, so it isn't one of these rules. `manifold.ExtensionFit(versions, parent, extension, platform)` answers it with the same `RuleErrors`; it is a pure function in `ruleset/extensionfit`, with the reading of a text in its `internal/wildcard`. `versions` may hold other arrows too, only those of `parent` are asked. The rules are in [arrow.md §3.4](manifests/v0/arrow.md). The arrow repository asks it in one place (`advancer.requireAccepted`) and turns the problems into `extension_not_accepted`.

### 7.3 Collection rules

| Rule | Checks |
|---|---|
| `CheckArrowEntries` | Each `CollectionArrowEntry` has exactly one of `Path` or `Namespace` (XOR). |
| `ValidateCollection` | `meta.name`, `meta.description`, and a non-empty `Arrows` list are required; and `CheckDuplicateNamespaces` ensures resolved namespaces are unique. |

`Arrows` is populated by `deriveArrows` from the validated entries: a `Namespace` entry passes through as `IsLocal: false`; a `Path` entry has its last segment appended to the collection's bare namespace and is marked `IsLocal: true`. The member lives in the collection's own repository at the collection's own commit, so its ref is always the collection's: a ref written on the path is dropped, not believed. The whole path is kept as `SourcePath`, because the file can be anywhere in the repository. Empty path segments are an error.

---

## 8. Error categories

| Category | Sentinel(s) | Source |
|---|---|---|
| Resolution | `resolver.ErrNotFound`, `resolver.ErrFetchFailed`, `resolver.ErrUnsupportedPlatform` | Resolver / fetchers |
| Parsing | Wrapped `fmt.Errorf` from YAML unmarshal, schema-line extraction, codeblock extraction, JSON Schema validation, mapper errors | Translator |
| Validation | `aerrors.ErrInvalidManifest` (via `RuleError.Unwrap`); also `aerrors.ErrNoSupportedPlatform` | Ruleset |
| Assembly/compile | Wrapped errors from selector (`AmbiguousTargetError`, `ErrNoTargetForOS`) and base-chain walk | Compiler / selector |
| Selector | `manifold.ErrUnknownSelector` — a selector that names no channel, ref, glob or commit, a constraint no tag matches, or a target absent from the snapshot; transport failures while listing refs are wrapped | `versioning/internal/{selector,drift,admit}`, ref lister |
| Repository facts | The host's limit with a time, or the cancellation, wrapped | `Stars` |
| Synthesis | `fletcher.NotFletchableError` wrapped in `resolver.ErrManifestNotFound` (§4.1); transient failures as `resolver.ErrFetchFailed` | Fletcher |

Callers use `errors.Is` for the sentinels and `errors.As` for `RuleErrors` / `AmbiguousTargetError` to extract structured detail.

---

## 9. Constraints and non-goals

- No persistence. A fetch through git uses a folder of its own, which is gone when it ends; HTTP responses are buffered into memory; YAML is parsed in-place. Persistence is `vault`'s job.
- No event emission, no command bus, no orchestration. Pure functions over namespaces.
- No authentication. Public repositories only.
- No mutation of the input bytes. The bytes returned from `ResolveArrow` are exactly what was fetched; the parsed aggregate is a separate value.
- No version upcasting. Each `schema@version` is a distinct, isolated translator entry.
- The selector and v0 schema are intentionally co-located — the selector is part of the v0 compilation contract, not a generic engine concern. Future versions will register their own selector.

---

## 10. Cross-references

- Arrow manifest schema and conventions: [manifests/v0/arrow.md](./manifests/v0/arrow.md)
- Arrow ref/version semantics: [manifests/v0/versioning.md](./manifests/v0/versioning.md)
- Collection manifest: [manifests/v0/collection.md](./manifests/v0/collection.md)
- Caching and persistence: [vault.md](./vault.md)
- Domain types (`Namespace`, `Arrow`, `Collection`, `Target`, `OS`): [domain.md](./domain.md)
- Netbridge (port definitions): [netbridge.md](./netbridge.md)
- Dependency resolution that consumes manifold: [deptree.md](./deptree.md)
