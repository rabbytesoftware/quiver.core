WORKING B: looking for the reason of the runaway; the cause of fault 1 is known
2026-12-24T20:30:37Z

## Open questions

None.

## Fault 1: neither Core leaves

Cause: `internal/core/gateway/transports/socket.go`, `handleStale`. A Core binds the socket file first and listens on it a moment later. A second Core that looks in between finds the file, is refused when it dials, takes the file for a leftover, removes it and binds its own. Both Cores then listen on the same path: two owners of one socket. The first one can't be reached any more and doesn't know it.

Shown: 2,000 pairs under load gave 5 times "neither leaves". With `listen` of the first Core delayed by strace it happens every time: `/proc/net/unix` lists two listening sockets with the same path, one Core holds the lock of the folder, the other waits for it in `awaitHome` (up to 54 seconds, so longer than the 10 seconds of the test).

On the merge base with develop (078d82b1) the same happens, and there both Cores go on to run on one folder, since that version has no lock on the folder.
