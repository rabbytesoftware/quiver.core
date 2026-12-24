WORKING 21:43Z, A: the mends on top of 1414726d. All ten points and the three answers are done on claude/atlantis-runaway at b504a7fb; the report below is of 39331ded and is rewritten at the end
2026-12-24T21:55:29Z

## Open questions

1. `internal/engine/manifold/resolver/resolver.go`, `fetchManifest`: where raw.githubusercontent.com is blocked for good but github.com is not, adding, installing and updating used to work through the clone, for repositories small enough. They now fail with `fetch_failed`. The spec said both that git is kept for hosts without raw files and that it runs after a 429 or 5xx; I chose the first and changed the second. If the fallback has to stay, I'd have the git fetcher ask for one file only (a partial clone with `filter=blob:none`, then that one blob). That is about 150 lines more, and servers without that filter would still need a full clone.
2. `internal/engine/manifold/resolver/resolvers/git.go`, `fetchFile`: a clone still holds the whole repository in memory, for a host without raw files or a namespace without a ref. Only something a person names gets there, one repository at a time. I'd leave it, or solve it together with 1.
3. `internal/core/logger/logger.go`, `buildHandler`: when the reader of stdout goes, `Quiver.log` stops too, because `io.MultiWriter` writes to stdout first and stops at the first error. Shown: 6 more lines in the file with a reader, none without one. Core goes on quietly, but without a log. Not mended, since it neither spins nor grows. I'd put the file first in that line.

## Fault 1: neither Core leaves

- Case: neither leaves. Two Cores own one socket, the worst of the cases. It isn't a slow machine and not a fault of the test.
- Cause: `internal/core/gateway/transports/socket.go`, `handleStale` (as of b988305b). A Core binds its socket file and listens on it a moment later. A second Core that dials in between is refused, takes the file for a leftover, removes it and binds its own.
- Shown: 2,000 pairs under load gave 5 times "neither leaves". With `listen` delayed by strace it happens on demand: `/proc/net/unix` lists two listening sockets with one path. One Core holds the lock of the folder and serves; the other waits for the folder in `awaitHome`, up to 54 seconds, longer than the 10 seconds of the test. The same gap also gave the loser other messages ("address already in use", "chmod: no such file").
- Two owners of one folder: not at b988305b, the lock of the folder holds. On the merge base with develop (078d82b1) there is no such lock, and both Cores go on to run on one folder.
- Since: the first socket transport, d6cf1248 (2026-05-12).
- Can a person meet it: yes, by starting Core twice at the same instant, as a desktop app opened twice does. The one that lost its file can't be reached.
- Mend: whoever listens holds an exclusive lock on `<socket>.lock`, from before it looks at the socket file until its listener is closed. Who doesn't get it leaves with "daemon already running". No waiting, no retry.
- Tests: `TestSocketTransport_Listen_LeavesTheSocketOfWhoeverHoldsTheClaim` and two more fail on the old code. `TestDaemonRace_FirstBoot…` has no polling and no sleep, and compares the loser's whole output. Its children end by its clean-up, and by themselves when the parent is gone. On the old code, with `listen` delayed, it fails; on the new code, delayed the same way, it passes. It turns the home refresh off, so it no longer calls GitHub.

## Fault 2: a Core that keeps the processors busy and grows

- Cause: `internal/engine/manifold/resolver/resolver.go`, `fetchManifest`. When the host of raw files refused (429, 5xx, no connection), the git fetcher was asked next and cloned the whole repository into memory for one file. A new Core starts a home refresh by itself, which reads the manifests of up to 30 popular repositories a shelf, 8 at a time, chromium among them.
- It isn't the folder, the parent, the log's reader, the socket or the databases: none of those alone or in pairs makes a Core spin (numbers below).
- Shown: release binary, raw.githubusercontent.com answering 429: about 3.7 processors, 6.7 GB after 27 seconds, then ended at the limit of 8 GB of address space. The goroutines are in `gogit.CloneContext` → `packfile.Parser.indexObjects` and `resolveDeltas`.
- Since: the fallback is as old as the resolver (b652fd57, 2026-04-02); Core does it unasked since the home refresh (ace6b66b, 2026-09-30). The merge base with develop does it too: 1.9 GB after 15 seconds, ended at 4 GB.
- Can a person meet it: yes, with a new folder on a network where that host is blocked or limits them.
- Mend: a failure of a host is the answer. Git is asked only when a host has no raw files, or found nothing on a guessed branch.
- After it, same set-up: 1.7 seconds of processor in all, 95 MB, quiet from the 12th second on.
- Tests: `TestFetchManifest_FirstFetcherWithoutTheManifest` and three rows of `TestFetchManifest_ClassifiesAbsence` fail on the old code. Those three rows expected the clone before.

Not certain: whether the Cores seen before did exactly this. What was seen fits (processors, 10 GB, only Cores that lived long enough, a machine that had started many Cores that each ask GitHub), and nothing else I tried spins. But I had no dump of one of them.

## What was taken away, one minute each

Processor seconds in the minute, and memory at its end. All 23 cases of each binary stayed alive and ended within 0.1 s of SIGTERM.

| Binary | nothing taken away | all other cases |
|---|---|---|
| test binary, b988305b | 4.2 s, 271 MB | 1.9 to 4.4 s, 87 to 282 MB |
| release binary, b988305b | 1.1 s, 71 MB | 0.3 to 2.0 s, 70 to 141 MB |
| test binary, 078d82b1 | 2.0 s, 86 MB | 0.5 to 2.3 s, 71 to 208 MB |
| test binary, mended | 2.1 s, 96 MB | 0.6 to 2.3 s, 61 to 113 MB |
| release binary, mended | 2.4 s, 96 MB | 0.6 to 2.4 s, 69 to 138 MB |

The cases: parent, reader of stdout, of stderr, folder, socket file, database files; every pair; and parent, both readers and folder together. The processor time is the home refresh, with or without anything taken away.

- About 100 more Cores that lost everything at a random moment of their first 12 seconds: none spun. 378 Cores whose folder went while they prepared it: they ended with a reason or stayed quiet.
- Mended release binary on a full disk (from the start, and later) and with its folder deleted: goes on, answers reads, answers a config change with 500 on a full disk, logs why the refresh failed, 0.03 to 1.5 s of processor in 30 s.
- Folder or database gone: Core goes on and answers, with an error where it has to write a database. I left that as it is: it neither spins nor grows, a stop still works, and arrows that run keep their Core.

## The same pattern elsewhere

Looked at, none goes on at once after an error that stays: filelock `Hold`; gateway `Lender.receive` (blocks until somebody accepts); the pumps in `api/ws/client.go`; console `log_session.go`; recommendation `scheduler.go`; arrow `watch.go`; `appwatch.go`; `surface_probe.go`; `stopping.go`; `drain.go`; lifecycle `settler.go` and `updater.go`; transcript `keepLimit` and `reading.go`; vault sweep; netbridge `renewal.go`; wizard `base_process.go`, `linux.go`, `execution_impl.go`; `fns/strategies/remote.go`; provider `transport.go` (no retry); asynx delivery (backs off, then parks) and its shards.

## Checks

- Fault 1 under load, five copies side by side: 3,200 runs, 0 failures, no process left behind. Run on the first two commits; the later ones change tests, a sentence and how one error is wrapped.
- `gofmt -l` empty; `go build`, `go vet` for linux, windows and darwin: clean.
- `go test ./...`: only TestIsListenedOn and TestIsAnswered fail (no IPv6 here).
- `go test -race` on the changed packages, and tests/integration: pass.
- `golangci-lint run --new-from-rev=b988305b ./...` (v2.12.1): 0 issues. `make build-docs`: no difference.
- A separate reviewer found no functional fault; formatting, one wrapped error, lock files left by tests and a sentence in the spec were put right.

## Not done or not certain

- Windows and macOS: vetted only, not run.
- The runaway has one dump of the goroutines (the one Go prints when memory ran out) and no processor profile or second dump.
- The full disk was tried only with the mended binary.
- A Core of an earlier version takes no lock, so started at the same instant it can still take the socket file of a new one.
- `<socket>.lock` stays on disk, like `core.lock`. With a socket in a shared folder another user can't take over the same path afterwards.
- `resolver_test.go` has 573 lines; it had 567.
