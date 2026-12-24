FINISHED 9e9e0424
2026-12-24T16:57:52Z

Open question, not blocking: internal/engine/wizard/internal/runtime/internal/process/base_process.go, awaitRest. TestWait_CoreEndsBeforeTheFirstHasEnded_EndsAll failed once in the last full run. Under load ef042e40 fails it as often (3 in 4800 runs, 4 now, one of those in its neighbour TestWait_TheStepsTimeRunsOutBeforeTheFirstHasEnded_EndsAll). It is a small fault of the product: when Core ends or a time runs out and the whole program has been killed, awaitRest still takes the way for a program that may go on, so one that is just dying is named as left. I'd ask isKilled there first and follow the program to its end. I left it, because the base has it too.

Checks on 9e9e0424, Go 1.26.2, golangci-lint 2.12.1, Linux
- gofmt, build, vet (linux, windows, darwin): clean. Lint of the changes since bf2388d8: 0 findings.
- go test ./...: two packages fail. engine/netbridge, TestIsListenedOn and TestIsAnswered: this machine has no IPv6, same on ef042e40. runtime/internal/process: the one above.
- Race detector on the changed packages and the integration tests: pass.
- gosec: 0 issues, as on ef042e40 (run with Go 1.27.5, because its newest release needs 1.26.7). API docs: no difference.
- Nothing was run on Windows or macOS, only vetted. After a stop on Windows, the second number is by reading the child that carries the same program on; the test now allows that and no new step.

Not changed
- cmd/quiver/daemon.go: QUIVER_STARTED_BY was already taken only when the daemon runs.
- recording/trim.go, noteDropped sets Dropped before the note is written, as NoteWriters did.
- setsid --wait firefox and the like: a flag without a value hides the browser behind it. docs/spec/runtime.md says so.
- 12 older test files this part changed are still over 500 lines, and some have no source of their name (commands_test.go, adversarial_test.go, selfupdate/real_test.go).
