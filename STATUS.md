WORKING a download that stalls
2026-12-24T17:46:21Z

Report. Branch claude/atlantis-downloads at bb9776fc.

Done
- The kept manifest of the installed version: versioning.md section 8 describes when it goes. A second case of TestRestart_KilledWhileUpdating deletes the vault's files while the daemon is dead; it passes. The nested settler test is flat.
- Merge of ef042e40: 3043e3bd. The later tip 9e9e0424 is not merged.
- A job is concluded, and a manifest put back, only once its run is off the arrow's row, woken by the late end (49b129ed). A step of an install or an update that outlived Core is ended with or without an interface; an uninstall is as before (075b07b2). A job that waits for a dependency cut off that way installs it anew.
- A cut-off uninstall of an arrow the person did not install ends absent, also in the catalogue; one they installed stays ready (af54840c, d1cff6f6).
- launch and prefetch declare what they ask of the assembler (49a9b490).
- Core killed in the update of a running arrow, while it is stopped and during the steps: tests/integration/downloads/killed_test.go.
- The notes of 16:46 to 17:38: the ending of steps, the lost test, the nesting, the comment, and the crash tests, whose steps are held by a download the test lets go.

Found on the way
- An order is refused while a method runs beside its arrow before a waiting job is cancelled (8294ce27).
- The kept manifest went when an uninstall began; now when it succeeded, or when the arrow is removed (d1cff6f6, 66747d29).
- Two tests in tests/integration/stopping read the end of an update from its job now, because the request is answered at once.
- TestCrash_MidInstall and _MidUpdate kill a real daemon now. Their old crash left the first Core alive in the same process, where it wrote to the same store when the step was ended; mid-install hung in 6 of 8 runs.

Checks on bb9776fc (Go 1.26.2, golangci-lint 2.12.1)
- gofmt -l, go build, go vet (also with the integration tag, GOOS=windows, GOOS=darwin): clean.
- go test ./...: all pass but TestIsListenedOn (its two IPv6 cases) and TestIsAnswered in internal/engine/netbridge. This machine has no IPv6; they failed the same way before the merge.
- go test -race on 90 changed packages: pass. All 23 integration packages with -race: pass; those that the last commits do not touch came from the test cache of earlier runs.
- golangci-lint --new-from-rev=ef042e40: 0 findings. Against 8f7e9651 (on 66747d29) one, in code that came with the merge: internal/api/v0/starting/starting.go:113, exhaustive.
- make build-docs: no difference.
- One reviewer who wrote nothing read the diff twice. Four findings, then one: all fixed but the one below.

Not certain
- A job is judged by its own arrow's row. If Core dies while the job installs a dependency, the job is concluded at once while the dependency's step is still being ended.
- internal/engine/wizard: TestStop_TheAppAndTheBrowserItOpenedBothRun_OnlyTheAppEnds, TestStop_RunHasMoreSteps_NoneOfThemBegins and TestWizard_EndProcess_EndsIt failed now and then under load right after the merge, not in the last runs. The code under them came with the merge.
- Nothing was run on Windows or macOS, only vetted.
