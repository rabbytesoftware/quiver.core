WORKING on 50 to 60; 33 to 49 are in 7c82d6d6, all checks passed there, also in golang:1.26.2-alpine
2026-12-24T21:10:15Z

Nothing here waits for an answer. One thing for you to decide is under "Not certain", 1.

Done since f7df2052 (process/, proclist/, command/, job/ under internal/engine/wizard/internal/runtime/internal/)
16. transcript: where the older half ends is written before the file is emptied, and a start leaves out what is repeated. Later also: a finished copy that is nowhere else becomes the older half.
17 to 22, 26 to 32: done, in the commits up to a974d218.
19:56Z, 20:03Z and 20:07Z: done. BeganAt is now a question to each system's list and says "nobody" only for no such process or an ended one. Depth, and nobody_test.go, too.
23. process/spawned_windows.go creates the program suspended inside an unnamed job that ends with Core, by the attribute list. leash_windows.go puts it in the named one and lets it outlive Core once its number is saved. environment_windows.go and streams_windows.go are what it is given. Tests: arguments, folder, environment, handles and console compared with what os/exec gives, and a killed Core.
24. proclist/places_*.go: the absolute paths among a process's arguments, and its folder (Linux and macOS). sighting.Belongs takes both, also of those it started. On Windows a script with a relative path stays one that nobody can tell, stated in docs/spec/runtime.md.
25. process/first.go, noteKilled: where the program may go on without Core the first process is ended alone, and how it ended decides about the rest.

Found on the way and mended, each with a test
- A number that a stop step had saved could be recognised as the arrow's when Stop was pressed later. When a number was saved is a package of its own now (repositories/runtime/internal/savednumber), and such a number vouches for nothing.
- A here document written "<<- END", and a shift in arithmetic, hid the rest of a script.
- A program that was never identified would have been signalled as number 0 by the first version of 25. Caught by the reader; it never left this branch.
- tests/integration/killed: two tests failed once in a run under load, because Core was killed after the number was saved and before the program was let run, which ends it by design. They now wait until the program has printed. Four fixtures' steps print a word for that.

Checks on 242fe0bd, Linux, as a normal user, Go 1.26.2
- gofmt -l, go build ./..., go vet ./... (linux, windows, darwin): clean.
- go test ./...: 285 packages pass, one fails: engine/netbridge, TestIsListenedOn and TestIsAnswered, because this machine has no IPv6.
- go test -race on 87 packages (wizard, transcript, repositories/runtime, repositories/lifecycle, domain, cli/daemon, cmd/quiver, mocks): pass.
- Integration tests (-race): 22 packages pass, run three packages at a time instead of one.
- golangci-lint run --new-from-rev=bf2388d8 ./...: 0 findings. make build-docs: no difference.
- TestWait_CoreEndsBeforeTheFirstHasEnded_EndsAll 210 times after 25: pass.
- make security: not run. Today's gosec needs Go 1.26.7. An older gosec on wizard/runtime, transcript and repositories/runtime found nothing beyond what is excluded already, but the tree it read was between two commits.
- Windows tests under wine: process and proclist on 242fe0bd, job and program on the commit of 23. The five that fail there on 9e9e0424 are the only old ones that fail. TestPlacesOf and TestArgumentsOf fail as well: wine doesn't have the question for a command line.
- A separate reader went over a974d218..09067a4b; what was right is mended. The three commits after it are those fixes and the integration tests; nobody else has read them.

Not certain
1. Linux, 19: "began later than its number was saved" compares two times of the clock. When the clock is set forward by more than two seconds between the two, a program of the arrow that nothing connects to its folder looks newer, and its row is freed while it runs. Only for rows saved without a birth. The other way, never freeing such a number on Linux, brings back what 19 mended after a restart. I'd leave it; say so if you want the other.
2. Nothing ran on macOS or a real Windows. The macOS calls of 24 and 25 (the folder, the arguments, the end of a process) and the Windows question for a command line only compile here. Run the tests on both before a release.
3. 25: a first process that somebody else ends by a signal in that same moment counts as ended by us.
4. Two older test files are over 500 lines, as before: api/v0/acceptance_test.go and lifecycle/internal/deps/deps_test.go. Packages inside one internal/ folder import each other in several places, as before.
