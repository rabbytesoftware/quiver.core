WORKING the output part's next commit is awaited, checks run meanwhile
2026-12-24T18:39:53Z

Report. Branch claude/atlantis-downloads at 0c9c32bb.

Done
- The kept manifest of the installed version: versioning.md section 8 describes when it goes. A second case of TestRestart_KilledWhileUpdating deletes the vault's files while the daemon is dead; it passes. The nested settler test is flat.
- Merge of ef042e40: 3043e3bd. Merge of 9e9e0424: 9076ce93. The later f1d160b9 is not merged.
- A job is concluded, and a manifest put back, only once its run is off the arrow's row, woken by the late end (49b129ed). A step of an install or an update that outlived Core is ended with or without an interface; an uninstall is as before (075b07b2). A job that waits for a dependency cut off that way installs it anew.
- A cut-off uninstall of an arrow the person did not install ends absent, also in the catalogue; one they installed stays ready (af54840c, d1cff6f6).
- launch and prefetch declare what they ask of the assembler (49a9b490).
- Core killed in the update of a running arrow, while it is stopped and during the steps: tests/integration/downloads/killed_test.go.
- A download that gets no byte for 3 seconds has speed 0 and no time left, and its readers are told once; the clock is handed in (c272da0f).
- The notes of 16:46 to 17:54: the ending of steps, the lost test, the nesting, the comment, and the crash tests, whose steps are held by a download the test lets go.

Found on the way
- An order is refused while a method runs beside its arrow before a waiting job is cancelled (8294ce27).
- The kept manifest went when an uninstall began; now when it succeeded, or when the arrow is removed (d1cff6f6, 66747d29).
- Two tests in tests/integration/stopping read the end of an update from its job now, because the request is answered at once.
- TestCrash_MidInstall and _MidUpdate kill a real daemon now. Their old crash left the first Core alive in the same process, where it wrote to the same store when the step was ended; mid-install hung in 6 of 8 runs.

Checks on 0c9c32bb (Go 1.26.2, golangci-lint 2.12.1)
- gofmt -l, go build, go vet (also with the integration tag, GOOS=windows, GOOS=darwin): clean.
- go test ./...: all pass but TestIsListenedOn (its two IPv6 cases) and TestIsAnswered in internal/engine/netbridge. This machine has no IPv6; they failed the same way before the merge.
- go test -race on the packages changed since bb9776fc: pass; the 90 changed before passed on bb9776fc. All 23 integration packages with -race: pass; run on f29ae4b9, and taken from the test cache on 0c9c32bb, which only sets a signature on more lines.
- golangci-lint --new-from-rev=9e9e0424: 0 findings.
- make build-docs: no difference.
- One reviewer who wrote nothing read the diff up to d1cff6f6 twice; what came after was not read by that reviewer. Four findings, then one: all fixed but the one below.

Not certain
- A job is judged by its own arrow's row. If Core dies while the job installs a dependency, the job is concluded at once while the dependency's step is still being ended.
- internal/engine/wizard: TestStop_TheAppAndTheBrowserItOpenedBothRun_OnlyTheAppEnds, TestStop_RunHasMoreSteps_NoneOfThemBegins and TestWizard_EndProcess_EndsIt failed now and then under load right after the merge, not in the last runs. The code under them came with the merge.
- Nothing was run on Windows or macOS, only vetted.
