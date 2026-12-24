WORKING last runs on the final commits: coverage job, unit and integration tests, pairs
2026-12-24T22:55:00Z

Hashes: claude/atlantis-pr-misc-runaway 40c918ac (on 1414726d), merged back into claude/atlantis-runaway 4f2162a4.

## Open questions

1. `internal/app/usecases/collection.go`, `withRetry`: each member of a followed collection is asked up to three times, one right after the other, and members keep the way through git although nobody named them one by one. It ends, and git is bounded now, so I left it. I'd let members go through `ResolveFoundArrow` and drop the immediate retry.
2. Files over 500 lines that these changes touch: `resolver_test.go` 604 (it had 567), `http_test.go` 535, `discovery_test.go` 1177. I'd split them in a commit of their own.

## Fault 1: neither Core leaves

- Case: neither leaves; two Cores own one socket, the worst of the cases. Not a slow machine and not a fault of the test.
- Cause: `internal/core/gateway/transports/socket.go`, `handleStale` (as of b988305b). A Core binds its socket file and listens on it a moment later. A second Core that dials in between is refused, takes the file for a leftover, removes it and binds its own.
- Shown: 2,000 pairs under load gave 5 times "neither leaves". With `listen` delayed by strace it happens on demand: `/proc/net/unix` lists two listening sockets with one path. One Core holds the lock of the folder and serves; the other waits for the folder in `awaitHome`, up to 54 seconds, longer than the 10 seconds of the test.
- Two owners of one folder: not at b988305b, the lock of the folder holds. On the merge base with develop (078d82b1) there is no such lock, and both Cores run on one folder.
- Since: the first socket transport, d6cf1248 (2026-05-12).
- Can a person meet it: yes, by starting Core twice at the same instant, as a desktop app opened twice does. The one that lost its file can't be reached.
- Mend: whoever listens holds an exclusive lock on `<socket>.lock`, from before it looks at the socket file until its listener is closed. Who doesn't get it leaves with "daemon already running". A file is a leftover only when dialling it is refused; any other failure leaves it in place. No waiting, no retry.
- Tests: the tests of the claim in `core/gateway/transports`, those that hold a Core between bind and listen, and two starters on one leftover fail on the old code. `TestDaemonRace_FirstBoot…` waits on signals, compares the loser's whole output, and its children end with it or when the parent is gone. With `listen` delayed it fails on the old code and passes on the new.
- The successor of an update can't lose this race: `self-update` waits for the death of the old process, and the lock goes with it.
- Windows: a named pipe can't have this race. The first instance is made in one step that fails when the name exists, so there is no moment between bind and listen; the second Core gets "daemon already running". Read in the code of the pipe library, not run on Windows.

## Fault 2: a Core that keeps the processors busy and grows

- Cause: `internal/engine/manifold/resolver/resolver.go`, `fetchManifest` (as of b988305b). When the host of raw files refused (429, 5xx, no connection), the git fetcher was asked next and cloned the whole repository into memory for one file. A new Core starts a home refresh by itself, which reads the manifests of up to 30 popular repositories a shelf, 8 at a time, chromium among them.
- It isn't the folder, the parent, the reader of the log, the socket or the databases: none of those, alone or in pairs, makes a Core spin (numbers below).
- Shown: release binary, raw.githubusercontent.com answering 429: about 3.7 processors, 6.7 GB after 27 seconds, ended at its limit of 8 GB. The goroutines are in `gogit.CloneContext` → `packfile.Parser.indexObjects` and `resolveDeltas`.
- Since: the fallback b652fd57 (2026-04-02); unasked since the home refresh ace6b66b (2026-09-30). The merge base with develop does it too: 1.9 GB after 15 seconds, ended at 4 GB.
- Can a person meet it: yes, with a new folder on a network where that host is blocked or limits them.
- Mend:
  - What Core reads by itself goes through `ResolveFoundArrow`: raw files only, never git.
  - What a person names keeps git, also when the raw host refuses. It asks for the commit, its folders and the one file, into a folder of its own with limits on size and time, and removes the folder after. A server that can't send one file sends the snapshot, within the same limits. A host that fails there is asked for nothing more. Folders left by a Core that was ended are removed at the next start.
  - 429 and 403 with a wait are obeyed (`core/throttle`), and a refresh that met a busy host waits at least a minute.
- `Quiver.log` stopped with the reader of stdout; now the file is written first, and stdout through a buffer that drops lines when nobody reads.
- Tests, each failing on the old code: discovery clones nothing (60 and 120 clones before), browse, refresher and scheduler on a busy host, the outlet of the logger, a server that refuses a single file, a delta whose file is larger than the limit.

Not certain: whether the Cores seen before did exactly this. It fits (processors, 10 GB, a machine that started many Cores), and nothing else I tried spins, but I had no dump of one of them.

### After the mend

| Release binary, 75 s, limit of 4 GB | processor, in all | memory |
|---|---|---|
| raw host answers 429, wait 30 s | 0.2 s | 107 MB; asked again after a minute |
| raw host blocked | 4.7 s, nothing after the 9th second | 319 MB, flat |

Blocked, four shorter runs of the same code used 2.7 to 3.5 s and 253 to 257 MB; two runs of the commit before the last fixes gave 259 and 262 MB. Two earlier runs had stayed at 90 and 95 MB. Core reads the list of refs of up to 60 repositories then, once; I take the memory to be that, but took no heap profile.

### What a fetch through git costs

| Repository, one file | time | memory | disk |
|---|---|---|---|
| kubernetes, README | 1.9 s | 47 MB | 1 MB |
| linux | 1.6 s | 22 MB | 3 MB |
| chromium | 4.9 s | 53 MB | 18 MB |
| quiver.core, ARROW.md | 0.5 s | 19 MB | under 1 MB |
| gitlab-runner (GitLab) | 1.2 s | 29 MB | not noted |
| inkscape (GitLab) | 0.9 s | 19 MB | not noted |
| kubernetes, from a server that sends all | 9.4 s | 146 MB | 48 MB |

Measured just before the last three fixes, which don't change what is asked of these hosts. GitHub and GitLab send the single file; Bitbucket isn't verified.

## What was taken away, one minute each

Processor seconds in the minute, and memory at its end. All 23 cases of each binary stayed alive and ended within 0.1 s of SIGTERM.

| Binary | nothing taken away | all other cases |
|---|---|---|
| test binary, b988305b | 4.2 s, 271 MB | 1.9 to 4.4 s, 87 to 282 MB |
| release binary, b988305b | 1.1 s, 71 MB | 0.3 to 2.0 s, 70 to 141 MB |
| test binary, 078d82b1 | 2.0 s, 86 MB | 0.5 to 2.3 s, 71 to 208 MB |
| test binary, mended (b504a7fb) | 1.45 s | 1.4 to 4.1 s, 80 to 257 MB |
| release binary, mended (b504a7fb) | 1.54 s | 1.4 to 2.4 s, 73 to 106 MB |

The cases: parent, reader of stdout, of stderr, folder, socket file, database files; every pair; and parent, both readers and folder together. The processor time is the home refresh, with or without anything taken away.

- About 100 more Cores that lost everything at a random moment of their first 12 seconds: none spun. 378 Cores whose folder went while they prepared it: they ended with a reason or stayed quiet.
- Release binary on a full disk (from the start, and later) and with its folder deleted: goes on, answers reads, answers a config change with 500 on a full disk, 0.03 to 1.5 s of processor in 30 s.
- Folder or database gone: Core goes on and answers, with an error where it has to write a database. I left that as it is: it neither spins nor grows, a stop still works, and arrows that run keep their Core.

## The same pattern elsewhere

Looked at, none goes on at once after an error that stays: filelock `Hold`; gateway `Lender.receive`; the pumps in `api/ws/client.go`; console `log_session.go`; recommendation `scheduler.go`; arrow `watch.go`; `appwatch.go`; `surface_probe.go`; `stopping.go`; `drain.go`; lifecycle `settler.go` and `updater.go`; transcript `keepLimit` and `reading.go`; vault sweep; netbridge `renewal.go`; wizard `base_process.go`, `linux.go`, `execution_impl.go`; `fns/strategies/remote.go`; provider `transport.go`; asynx delivery and its shards. `withRetry` of the collections retries at once, but three times only (open question 1).

## Checks

On both hashes so far: `go vet` for linux, windows and darwin, `gofmt`, `golangci-lint` 0 issues, `make build-docs` no difference; gosec 0 on the first. The rest is running, and nothing is claimed for it yet.

## Not done or not certain

- Windows and macOS: vetted only, not run.
- The runaway has one dump of the goroutines (the one Go prints when memory ran out), no processor profile and no second dump.
- The full disk was tried only with the mended binary. What was taken away wasn't measured again after b504a7fb.
- A Core of an earlier version takes no lock, so started at the same instant it can still take the socket file of a new one.
- `<socket>.lock` stays on disk, like `core.lock`. In a shared folder another user can't take over the same path afterwards.
- A Core killed between locking and making a clone's folder leaves an empty lock file. On a file system without locks, left clones aren't removed.
- A manifest behind a linked folder with `..` in its path is resolved by the text of the path; a link into `.git` is a failed fetch.
- Lines for stdout still in the buffer are lost when Core crashes; `Quiver.log` has them.
- Two tests fail now and then with and without these changes: `TestNew_ConsoleLogs_ServeTheDaemonsOwnRecords` (its temporary folder isn't empty yet when it is removed; about 9 of 1,200 under load, 11 on the old code) and `TestCrash_MidInstall_Recovery` (its install of one second can end before the crash).
