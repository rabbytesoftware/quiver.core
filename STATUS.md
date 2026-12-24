FINISHED f1d160b9
2026-12-24T17:39:19Z

Open questions, none blocking. All three are in the base as well, or follow from what was asked.

1. internal/engine/wizard/internal/runtime/internal/process/base_process.go, next: TestWait_CoreEndsBeforeTheFirstHasEnded_EndsAll can still fail under heavy load, once in about 2300 runs of it, for another reason than before: Wait gives nil instead of "context canceled". When the program is already gone and the context has already ended, select takes either case at random, and the case for the end says nil although we killed the program. The step is then reported as a wrong exit code instead of a cancellation. I'd let the case for p.done answer ctx.Err() when isKilled is set, as afterItsTime does, with a test where both are ready. Not changed, because it goes beyond the point.
2. The same file, start: a program that can't be identified is ended with cmd.Process.Kill, which reaches only the first process. A child that its shell has already started goes on. TestNew_CannotBeRecognised_DoesNotStayRunning passes, but on 9e9e0424 it left 5300 "sleep 300" behind in 12800 runs under load. I'd end the whole group (the job on Windows). Not changed.
3. Following a killed program to its end means: if one of it can't be killed at all, Wait returns after its 5 seconds, but the process isn't named as left any more and its output isn't noted as still written to. A person's cancel always behaved so. I'd accept it.

Done
- Killed program (base_process.go, awaitRest): it is followed to its end when we killed it, as with a person's cancel. isKilled is set before the signal; Wait still gives up after its grace (by reading). The new test TestWait_KilledButStillDying_IsNotLeft fails 30 of 30 times without the change. "Should be empty", 7 failures in about 25 seconds of load on the base, didn't come back.
- noteDropped (trim.go): writes first, then sets; tried again with the next half. Last and NoteWriters ask hasDropped, which also knows it from the oldest position kept, so that after a failed write the text is still said to be cut off and the next note of the writers still says so. Two tests, both fail without the change.
- recover (archive.go): latest.json first, then the state in memory. Two tests, both fail without the change.
- follow.go is part of transcript.go and attach.go part of wizard.go, unchanged, with their tests. The tests of Tail and Excerpt moved to excerpt_test.go, or transcript_test.go would have more than 500 lines. No other new file of this part puts packages of an internal/ folder together from beside the parent's own file.
- AGENTS.md: draining out, appwatch in; core/ names all its folders (tick, filelock, and gateway, metadata, selfmanifest, which were missing too); transcript names filename; attach.go is no longer named. No rule changed.

Checks on the last commit, Linux, as a normal user, Go 1.26.2, golangci-lint 2.12.1
- gofmt -l cmd internal tests embed.go: nothing. go build ./...: pass.
- go vet ./..., also with GOOS=windows and GOOS=darwin: pass.
- go test ./...: 284 packages pass, one fails: engine/netbridge, TestIsListenedOn and TestIsAnswered, because this machine has no IPv6.
- go test -race on engine/transcript and engine/wizard and all below: 53 packages pass.
- make test-integration (with the race detector): 22 packages pass, one test skipped (TestDaemon/TestServes).
- golangci-lint run --new-from-rev=bf2388d8 ./...: 0 findings.
- make build-docs: no difference.
- The test with real programs and the new one, 200 times each: pass. The two tests for an end before the first has ended, 4800 times each under load: pass; a second round under load had the one failure of question 1.
- A second reader who wrote nothing of it found nothing to mend and named point 3 above.

Not certain
- Nothing ran on Windows or macOS, only vetted. The new test runs on Linux and macOS only.
- Packages inside one internal/ folder still import each other in several places (archive uses recording, filename and note; stopping uses runner and runtime; process uses program). It was so before these changes, and I left it.
