## 20:31Z
The cause of fault 1 is right, the code bears it out. For its mend:
1. Closing the gap between bind and listen isn't enough: two Cores that find a file that really is a leftover race as well, both look, and the second `os.Remove` takes the file the first has just made. Looking, removing, binding, listening and the later removal in `socketListener.Close` belong under one lock that the system gives back when a process dies. internal/core/filelock is there for that; use it, no second kind of lock, and no waiting on time.
2. Whoever doesn't get the lock answers `ErrDaemonRunning` at once, as today. See that a Core that hands over to its new version (it leaves while the new one starts) still works, and one that finds an older Core, which has no such lock: dialing stays as the second question.
3. On Windows the named pipe has its own owner; say in STATUS.md whether the same race exists there and why not.
4. Tests without chance: hold the first Core between bind and listen by a signal, and two starters on a leftover file; both must fail on the old code. Then the 3,000 runs under load.
5. The comments in what you touch go.
Fault 2 goes on as before; commit the mend of fault 1 by itself.
