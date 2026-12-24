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

## 21:08Z
Very good work on both causes. Your three questions:
1. What a person names keeps its way through git, also when the host of raw files refuses or is blocked: adding, installing, updating worked there before and goes on working. What Core reads by itself (6) never takes it. So the resolver is told which of the two it is, by its caller, in one place. Ask for the one file only (`filter=blob:none` and then that blob) where the server knows it, else the whole clone within the bounds of 7. The spec says exactly that.
2. Solved together with it: the clone goes to a folder and has its bounds (7).
3. Mend it here too, in a commit of its own: the log goes on in the file when nobody reads stdout any more, and the other way round when the disk is full. Test both.
6 to 10 go on as you have begun. The 3,000 runs once more at the end, since the code changes again.

## 21:08Z
At 39331ded, internal/engine/manifold/resolver/resolver_test.go, TestFetchManifest_ClassifiesAbsence, which b3ab2e23 changed: the signatures (line 501, and the function literal in t.Run) need one parameter a line, and line 541 is 4 levels deep where tests allow 3. Lay the function out by the rules.

## 21:43Z
Where this goes: into pull request #284 (`enhancement/misc-changes`, 1414726d), not into the later ones. So, when the ten points and the three answers are done on claude/atlantis-runaway:
A. A branch claude/atlantis-pr-misc-runaway on top of 1414726d with the same mends, each a commit of its own. internal/core/filelock isn't there yet (it comes with #287): bring the package with its tests as it is at 7c82d6d6, not a line different, so that the later merges find the same files. The lock of the folder itself stays with #287. The docs say only what is true at 1414726d.
B. It passes alone: build, vet for the three systems, the linter from origin/develop, go test ./..., integration with -race, and the job `test-coverage` as ci.yml has it.
C. The long runs (3,000 pairs, the home refresh with 429 and with a limit on memory) are done on this branch, and the pairs once more, 500, on claude/atlantis-runaway.
D. Merge claude/atlantis-pr-misc-runaway back into claude/atlantis-runaway, so that it is seen that both fit; name both hashes in STATUS.md, then FINISHED. Don't push to the branch of the pull request.

## 21:56Z
At b504a7fb, layout breaches in code these commits wrote or changed. Mend them on both branches.
- Deeper than allowed: discovery/browse.go:56 waitsOf; recommendation/internal/refresher.go:64 Refresh; resolver/resolvers/http.go:65 Fetch; resolvers/internal/repofile/repofile.go:114 readInto; engine/container.go:266 removeLeftClones. Tests at 4 levels: discovery/browse_test.go:478, discovery/counters_test.go:48, recommendation/internal/refresher_test.go:363, core/throttle/throttle_test.go:44, resolver/resolvers/host_busy_error_test.go:66, repofile/remote_test.go:50, repofile/internal/scratch/budget_test.go:27, and still resolver/resolver_test.go:541.
- Signatures not one parameter a line, on functions these commits changed: resolver/resolver_test.go lines 21, 28, 35, 43, 51, 59, 290, 414, 426.
- Comments: //nolint:errcheck in the changed fetchHTTP (resolvers/http.go:130); the old comment on the type Outcome, which got a field (discovery/outcome.go:25); the comment in the changed interface Resolver (resolver/resolver.go:31).
