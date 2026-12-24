## 20:31Z
The cause of fault 1 is right, the code bears it out. For its mend:
1. Closing the gap between bind and listen isn't enough: two Cores that find a file that really is a leftover race as well, both look, and the second `os.Remove` takes the file the first has just made. Looking, removing, binding, listening and the later removal in `socketListener.Close` belong under one lock that the system gives back when a process dies. internal/core/filelock is there for that; use it, no second kind of lock, and no waiting on time.
2. Whoever doesn't get the lock answers `ErrDaemonRunning` at once, as today. See that a Core that hands over to its new version (it leaves while the new one starts) still works, and one that finds an older Core, which has no such lock: dialing stays as the second question.
3. On Windows the named pipe has its own owner; say in STATUS.md whether the same race exists there and why not.
4. Tests without chance: hold the first Core between bind and listen by a signal, and two starters on a leftover file; both must fail on the old code. Then the 3,000 runs under load.
5. The comments in what you touch go.
Fault 2 goes on as before; commit the mend of fault 1 by itself.

## 20:46Z
Both causes are right; I read `fetchManifest` and `fetchFile` against them. The mend of fault 2 closes the way it came. The clone itself stays able to do the same, so also:
6. Whatever Core reads by itself (the refresh of the home page and of the shelves, search, version checks of what isn't installed) never clones. Only what a person asked for by name does. As it reads now, a popular repository without a manifest on a guessed branch still leads there: show with a test that a refresh over many such repositories makes no clone.
7. A clone that is allowed has bounds: not in memory but in a folder of its own that is removed at every end and at the start of Core, one or few at a time over the whole of Core, and a limit on its size that ends it with an error that says so. Ask the host for less than everything where go-git can (only the tree and that one file); say in STATUS.md what it can and what a clone of a large repository costs now, in memory, disk and time.
8. The leftover Cores were busy for many minutes, but a refresh is finite and a clone has 30 seconds. See whether go-git really ends when its context ends, also while it resolves deltas or writes the worktree, and when the client or Core leaves. If it goes on, that is the part that is missing; mend it or bound it.
9. A host that answers 429 or 403 with a time to wait: the refresh doesn't go on asking it for the remaining repositories, keeps what it had, and tries again after that time or at the next refresh.
10. The children of the race test, and any other test, ask no real host. Find all that do, also in tests/integration and cmd/, and give them a host of the test.
Separate commits, each with a test that fails without it. The 3,000 runs count with the final code.
