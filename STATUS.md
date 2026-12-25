FINISHED a9099cb40ddba1dd75f4626ad62f3c83c413f661
2026-12-25T00:24:35Z

No open question.

Done since 242fe0bd (short paths under internal/engine/wizard/internal/runtime/internal/ and internal/engine/transcript/internal/)
33 to 35, 48. A trim has one order, and the names of the files say how far it came: the end is copied to .tmp, renamed to .old-<n>, what came meanwhile is added, the file is emptied, and the copy becomes .old. That .old is there says that the text is cut. No label, no comparing of text, nothing large in memory. repeated.go is gone.
36. A run whose file can't be removed is still trimmed. Who prints is asked and the run removed in one step.
37. No lock that a reader needs is held over a sync or over the first copy. Exception: renaming an owner, and naming a new run, still sync under the archive's lock.
38. A failure is logged again only after a trim or a naming worked.
39, 51. Linux: a number is freed only when it was saved before process 1 began. Core's own number is never an arrow's.
40, 42. A run that is over creates no program. A start that was given up is never signalled later; ending goes by the process that is held.
41, 57. Windows: BeganAt asks with the limited right and tells the end by the exit code.
43. Ended by us means SIGKILL. macOS reads it from the table of processes, Linux too.
44 to 47, 53 to 56: done.
49. The tests' own binary stands in for cat, sleep and ps. hear ends when who should speak has ended. I had the real image: golang:1.26.2-alpine, as root, with the packages the workflow installs.
50. A place counts when it, or any of its parents resolved and joined with the rest, is inside.
52. Running and stopping rows: what a launcher left when it ended while Core was away is taken up, on macOS and Linux. Tested with a real launcher and a killed Core. Windows: a stated limit.
58. Below the whole limit a copy that fails drops nothing.
59. A program that empties its own output: marked as cut, followers go on from there. A test with a real script.
60. A follower that was passed is cut without "ended". quiver output --follow already ends with an error then. A client has to connect again, as websocket.md says; one that prints very much can see that more than once.
Notes of 19:56Z to 21:18Z about depth: done.

61 to 63. Taking up what a launcher left: the number of the group is asked for, on Linux only since process 1 began, and members count from the first process of the run.
64. Windows, 259: the handle is looked at too. Ran under wine.
65, 71. One rule: text never changes its place. When a program empties its file only the place of the file moves on, so the older half still belongs to the steps that printed it, also in a run that is over. A step from the time in between shows only what is new.
66. Text is dropped only at the whole limit and after two failures in a row.
67. architecture.md says all that isn't noticed.
68. What stands before each ".." is resolved, and the rest is walked as before.
69. The file is left alone when the program emptied it after the failed copy.
70. A follower keeps the bytes of an unfinished letter itself.
72. A copy that stays, or an older half that can't get its name, stops no trim any more. At a start the newest counts.

Found on the way and mended, each with a test
- TestNew_ConsoleLogs_ServeTheDaemonsOwnRecords (internal/) failed at random, on 9e9e0424 too (8 of 600 under load): a log line written after the shutdown made the log file again. The test waits for the request now: 0 of 1800.
- A step's timeout also counted the time in which Core saves the number of its program. Under load installs failed for it: TestStress_50ConcurrentInstalls failed 2 of 2 with 24 busy loops beside it, and passed 3 of 3 after. The timeout begins now when the program may run (Config.Within). os/exec no longer watches the context; the process does it itself.
- TestPrintsALotWithoutALine_KeepsTheEnd expected one connection to see the end of a flood. With 60 it follows once more when the flood is over.

73 to 86
73. It was neither a run that counted as over too early nor a wrong "ended": a trim dropped the end. The second copy took half of output.max_bytes, or what was there when it began if that was more. When half or more came during the first copy, the rest was emptied with the file. Measured with six busy loops beside it: 3 of 24 floods lost their last line at 7c82d6d6 and 3 of 24 at 566e28a3, and what I looked at then was exactly two halves long. So 33 to 60 did not mend it. Now what came is copied pass by pass, right before the emptying, until nothing new is there, at most 16 passes of half the limit each. A test writes at that point by a signal. The integration test asks after every "ended" that what was heard and the saved output both end with the last line, and connects again only after a cut without "ended": 200 of 200 under the same load, on baaa8037.
   What is printed between the last look at the size and the emptying is still lost. When a program prints so fast that more than half the limit is left after the 16th pass, that rest is lost too, but that is known: who follows is cut without "ended". The older half can be up to 18 halves long in that case until the next trim.
74. The copies are named .old-<count>-<place>, the highest count is the newest, no time of a file is asked. Nothing gets the name .old while an earlier copy can't be removed. Tests: removing fails, Core starts again twice, the newest text is read; and a clock set back.
75. A failure counts only while the file stays over its half.
76. When process 1 can't be read nobody is taken up, and the log says so. On a machine with hidepid that also holds for a program that really is the arrow's.
77, 78. Done. The trimming itself is in recording/anew.go now, with its tests in anew_test.go.
79. 566e28a3 still could: when the first process couldn't be ended, waiting was through while the kill still ran and could write a warning. Now it is through only when the kill is.
80. A phase gets the time that is left divided by the phases that are left, when it begins. Cancelled on the way, the others still get their share, as before.
81, 82. Done. The test that opens a browser had the same fault as 82, and both hear from the program now.
83. After the 16th pass, what the last look saw is copied once more when it is at most half the limit. Tests: text that comes in every pass, and rests of nothing, one byte, a half, and more.
84. The test waits until the first process is collected, so it proves that too.
85. The tests empty the file through a handle of their own, opened by its path; no other test changes a file through the recording's handle. All five go on running on Windows. For a program on Windows it means: the output it is given can only be added to, so it can't empty it, and the case from 59 comes up there only when somebody opens the file by its path. architecture.md and websocket.md say so. Core empties through its own handle, which may. Wine allows both ways, so only the run on GitHub proves this.
86. macOS: the path of a program is the kernel's own now (proc_info, flavour 11; no error means that it worked), and the one from kern.procargs2 only when the kernel has none. New tests in darwin_test.go: started through a link, nobody, and a program whose file is gone. They compile here and run on GitHub only.
   Who uses Entry.Path, and whether a home or a folder reached through a link was a fault on macOS:
   - the list itself (appendRunning): yes. A program started by a relative path was left out, because kern.procargs2 gives the words it was started with.
   - browser.go, isOwn: the comparison was wrong, but nothing came of it, because macOS knows no browser of the person yet.
   - sighting.go, Belongs: not on the side of the program, whose places are resolved there. On the side of the arrow's folder yes, and on Linux too: a row that became detached with no process on record saves its folder as it was named (record_detached.go). Belongs resolves it now, and so does program.New, which hands it to the browser check.
   - sighting.go, isFile (Detect in wizard.go and the check for what a step placed): not for a folder, since the files themselves are compared. Yes for a program that was started through a link of another name, because the names are compared first. The kernel's path mends it.
   - program/look.go:168: harmless. Two paths told by the system are compared; one more process could have been told as news.
   - EndProcess: no. It goes by number and birth.
   The other tests for macOS and Unix that compare a path the system tells already resolve the folder first; I found no other with this trap.

Found on the way with 73 to 82
- When Core stopped while the ports of the start were still being asked for, their renewal could begin all the same (runtime/internal/exposure). 994 of 24000 runs of its test failed under load, on 8550272e; 0 of 24000 since. Two tests that stopped right after the start wait for the beginning of the renewal now.

Checks on a9099cb4, Linux, Go 1.26.2
- gofmt -l, go build ./..., go vet ./... (linux, windows, darwin): clean.
- go test ./...: 285 packages pass, one fails: engine/netbridge, TestIsListenedOn and TestIsAnswered, because this machine has no IPv6.
- go test -race on 90 packages (wizard, transcript, repositories/runtime, repositories/lifecycle, repositories, app, core/shutdown, domain, cli/daemon, cmd/quiver, mocks): pass.
- Integration tests (-race): 22 packages pass, three packages at a time instead of one.
- golangci-lint run --new-from-rev=bf2388d8 ./...: 0 findings. make build-docs: no difference.
- The command of test-coverage in golang:1.26.2-alpine as root, on 6ea4305c, with -p 4 instead of -p 1: 285 packages pass, the same one fails for IPv6, 97.0% of statements.
- Windows tests under wine: recording, archive and reading on 07897c84, process on 8550272e; job and program on e29c7a75, proclist on 26e3cbd2. What fails there also fails on 9e9e0424, but for TestPlacesOf and TestArgumentsOf, because wine doesn't have the question for a command line.
- make security: not run, today's gosec needs Go 1.26.7. The gosec in golangci-lint finds nothing.
- Readers who wrote nothing: one for 09067a4b..7c82d6d6, another for 7c82d6d6..a9099cb4. What was right is mended.

Not certain
1. I ran nothing on macOS or a real Windows; 83 to 86 are not tried there. The macOS calls for the folder, the arguments, the end of a process and the start of the machine only compile here, and so does the Windows question for a command line.
2. What a program empties before anybody looked at its output isn't noticed.
3. Linux, 39: the start of process 1 follows the clock. When the clock is set forward by more than the time between that start and the saving, a number of this boot looks older. Only rows without a birth.
4. Test files over 500 lines, as before: api/v0/acceptance_test.go, lifecycle/internal/deps/deps_test.go, wizard/internal/step/run/handler_test.go (20 lines more now), wizard/internal/step/download/handler_test.go.
