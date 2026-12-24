WORKING checks: both causes are known and mended, the full checks and the long runs are under way
2026-12-24T20:43:58Z

## Open questions

None.

## Fault 1: neither Core leaves

Cause: `internal/core/gateway/transports/socket.go`, `handleStale`. A Core binds the socket file first and listens on it a moment later. A second Core that looks in between finds the file, is refused when it dials, takes the file for a leftover, removes it and binds its own. Both Cores then listen on the same path: two owners of one socket. The first one can't be reached any more and doesn't know it.

Shown: 2,000 pairs under load gave 5 times "neither leaves". With `listen` of the first Core delayed by strace it happens every time: `/proc/net/unix` lists two listening sockets with the same path, one Core holds the lock of the folder, the other waits for it in `awaitHome` (up to 54 seconds, so longer than the 10 seconds of the test).

On the merge base with develop (078d82b1) the same happens, and there both Cores go on to run on one folder, since that version has no lock on the folder.

Mend: whoever listens on a socket holds an exclusive lock beside it from before it looks at the socket file until its listener is closed. Who doesn't get it leaves with "daemon already running".

## Fault 2: a Core that keeps the processors busy and grows

Cause: `internal/engine/manifold/resolver/resolver.go`, `fetchManifest`. When the host of raw files refuses (429, 5xx, no connection), the git fetcher was asked next and cloned the whole repository into memory for one file. The home refresh that a new Core starts by itself reads the manifests of up to 30 popular repositories a shelf, 8 at a time. It has nothing to do with the folder, the log's reader or the parent.

Shown: the release binary with raw.githubusercontent.com answering 429 took all four processors and 6.7 GB in 27 seconds, then ended at the limit of memory. The merge base with develop does the same (1.9 GB in 15 seconds, ended at a limit of 4 GB).

Mend: a failure of the host is the answer; git is asked only when a host has no raw files, or found nothing on a guessed branch.
