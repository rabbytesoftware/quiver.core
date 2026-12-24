FINISHED f7df2052
2026-12-24T19:37:29Z

No open question.

Done since f1d160b9 (paths under internal/, process/ and the like under engine/wizard/internal/runtime/internal/)
1. process/base_process.go: Wait answers ctx.Err() for a program we killed, whichever of the two is seen first.
2. A program that can't be identified is ended. With 15 it never ran, so it has no children to end.
3. starting.go: nothing to do, as you found too.
4. What follows a kill is bounded by a grace that is handed in; who is there then is what is left. That holds also when the first process itself survives the kill.
5. The four tests are in transcript_test.go (under 500 lines).
6. One type a file for the stand-ins.
7. archive: a run that can't be named is held all the same and named on the next Tick or Resume. An unreadable latest.json stays where it is until then, so a crash in between loses nothing. A run whose program still prints is taken back as the same one and not loaded a second time.
8. recording: Tick tries the note again although nothing more is printed.
9. noteKilled asks the system whether the first process has ended, and that is settled under the lock.
10. command/: only the word in the place of the command counts, behind assignments and programs that run another one with their own options, and in a line for another shell. An argument never does.
11. A kill that fails is logged with number, program and reason.
12. On Windows a program starts suspended and is in its job before it can start anybody.
13. A row without a birth: the program is recognised by when it started and by its folder or programs, and taken back as running. Otherwise the row is detached and keeps the number; the program is never signalled, and a stop says stopped only when the number is free. New transition stopping -> detached, in the table, the docs and AGENTS.md. An update stops a detached arrow first and is refused while it goes on.
14. cli/daemon/stop.go: says that the Core that runs is an earlier version, why it isn't stopped, and which number to look at.
15. A program does nothing before its number is saved: Config.Record is asked after it is identified, and the runtime repository answers once the row has it (drain.go, siderun). macOS and Linux: it waits in a shell on a pipe that Core holds and becomes the command by exec. Windows: suspended, in a job that ends it with Core until it is saved. The test kills a real Core at that point and reads that nothing ran; without the gate it fails 20 of 20.
Notes of 18:27Z, 18:56Z and 19:10Z: done. Only "no such process" means that a number is free.

Found on the way and mended, each with a test
- A cancel while a program couldn't be identified made the start hang for good.
- TestWizard_EndProcess_EndsIt and TestWithout_WhatIsApart_DoesNotCountButIsSignalledWithTheWhole failed at random: both took a process that was just dying for one that runs, or for one that is gone.
- A stop that was going on for a detached arrow when Core restarted would have been recorded as stopped.

Checks on f7df2052, Linux, as a normal user, Go 1.26.2, golangci-lint 2.12.1
- gofmt, go build ./..., go vet ./... (linux, windows, darwin): clean.
- go test ./...: 284 packages pass, one fails: engine/netbridge, TestIsListenedOn and TestIsAnswered, because this machine has no IPv6.
- go test -race on 86 packages (wizard, transcript, repositories/runtime, repositories/lifecycle, domain, cli/daemon, cmd/quiver): pass.
- make test-integration: 22 packages pass.
- golangci-lint run --new-from-rev=bf2388d8 ./...: 0 findings. make build-docs: no difference.
- The Windows tests of process, program, job, command, browser and proclist under wine, last on the commits that changed each: five fail there. The four of process and proclist and the one of job fail on 9e9e0424 as well: TestOutput_ParentClosesItsHandle_ProgramKeepsWriting, two TestWindowsProcess_ShellWrap tests, TestFamily_OnlyWhatStartedAfterItsParent_BelongsToIt, TestTake_WhoOpensTheJobAgainFindsTheProgram.
- Three separate readers went over the changes after f1d160b9; what they found is mended.

Not certain
- wine is not Windows, and nothing ran on macOS. A run on a real Windows is worth it for 12 and 15, because every step now starts suspended there.
- Windows, 15: between the creation of a program and its place in the job there is a moment in which a killed Core leaves it suspended. It never runs, but it stays. Go offers no way to create a process inside a job.
- 13 on macOS and Windows: the folder a process works in can't be read there, so a script run by an interpreter from elsewhere isn't recognised and stays detached.
- 9 closes the gap up to the question itself: a first process that ends between the answer and the signal is still treated as killed.
- Two older test files I touched are over 500 lines: api/v0/acceptance_test.go and lifecycle/internal/deps/deps_test.go. They were before.
- Packages inside one internal/ folder still import each other in several places, as before.
