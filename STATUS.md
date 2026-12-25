FINISHED 469684109dd096b633f0f602c69bf7f4e19640db
2026-12-25T00:14:08Z

## Report, at 46968410 (from fee94bc3)

Thirteen commits. New since e72c9814: d082001e (S35 to S38) and 46968410 (the order named at 00:07Z).

### S35 to S38
- S35: a missing row is no longer called superseded; that change of S32 is taken back, with its two tests. Instead the runtime asks, when an event is refused, whether the row is still there (`isRefusedByAGoneRow`, send_retry.go). Gone: the event is dropped without an ERROR and the surface is let go, by its closing event or at the end of the run when no such event came. Another run has the name: nothing is closed. It is asked anew with every event, so a name that was taken since then keeps its surface.
- What else the early return left out for a row that is gone: with S32 also the note in the catalog when a run ended well (last used, installed, uninstalled) and the output that an uninstall takes away, as long as an earlier event had been refused before the end. Both happen again. If the arrow is gone from the catalog too, that is no ERROR. Nothing of a process that is left can be followed and no badge kept without a row, so those stay out.
- S36: done, with `_stop`.
- S37: something was left out, in fact all of it: `_stop` by that name was refused on an arrow that runs, and on one that is ready it ran the stop steps as if they were a method. It didn't end the program, look for the services, or hear who waits. It goes to `Stop` now, in the handler and in `Execute`. Tested in both and over a whole Core.
- S38: both flat; the uninstall test stands in enqueuer_test.go beside the one for the install.

### S31 to S34
- S31: `_uninstall` and `_install` go to the ordinary uninstall and install, in the handler and in `Execute`. An arrow that others need is refused with `dependents_exist`, by either name. Something was skipped for `_install` too: the dependencies, the question whether it is installed already, the download as a job, and the note that a person asked for it. By that name it only ran the install steps once more on an arrow that was installed, and was refused on one that wasn't. Now it answers like `install`, with a job or with 200 when nothing is to do. So nobody can run the steps of an installed arrow again by that name any more.
- What `_uninstall` does otherwise: it was possible from ready and outdated and still is; it is possible now too for an arrow whose dependencies are outdated. While it runs, the state reads `uninstalling` and no longer `running`. A download job of the arrow that hasn't started its steps is cancelled first, as for any uninstall.
- S32: a late event of a run whose row is gone is no ERROR; how, see S35. An event the store refuses still logs its ERROR; both are tested. The switching tests, which logged that ERROR before, log none.
- S33: the conclusion takes `waiting_for` from the stored job each time it is tried. Tested in the conclusion, in the runner and with a move that fails; without the change the first of them fails.
- S34: `changesTheArrow` and the `TrimPrefix` are gone with S31.

### S30: the hang, its cause
It was a fault of the runner and not of the test: an entry that was still owed got lost, so nobody finished the job.
- `GoOn` wrote on a goroutine of its own, beside the loop of the runner. While the loop was still trying the entry "were the steps done well" for a job, `GoOn` replaced it by "write that and conclude". That failed as well and was postponed. Then the loop's older try failed and was postponed over it. After that only the older entry was left: it was written once the read worked, and nothing concluded the switch. A person would have seen a switch that stays `installing` until the next start of Core.
- 077ba18c (S29) mends it: `GoOn` only says that the runner may go on, and the loop itself writes. It is not what claude/atlantis-downloads mended (the pause and the wake); no wake was missed here.
- The stacks: the test waits in `reach`, the runner in its `select` for a signal, no other goroutine of ours.
- `TestGoOn_WhileTheRunnerStillWritesTheSameJob_ForgetsNothing` forces the order. Against fee94bc3 it hung in 8 of 8 processes; now it passes, 20 times with `-race`.

Eight processes side by side, `-test.timeout 60s`. Every hang was in `TestSwitch_HowItsStepsEndedIsReadLate_StillGoesForward`:

| State | What | Processes that ended | hung |
|---|---|---|---|
| fee94bc3 | that test, 30 times each | 4 | 8 |
| fee94bc3 | the same with `-race` | 13 | 7 |
| fee94bc3 | the package, once each | 83 | 6 |
| fee94bc3 | the same with `-race` | 22 | 1 |
| 3763ffbb | that test, 200 times each | 40 | 0 |
| 3763ffbb | with `-race`, 30 times each | 58 | 0 |
| 3763ffbb | the package, 3 times each | 48 | 0 |
| 3763ffbb | the package with `-race`, once each | 32 | 0 |

0d4b9d51 changes only tests.

### S27 to S29
- S27: the new name has the sentence of the wait too, and stays refused for everything. Both names are tested.
- S28: `_install`, `_update` and `_uninstall` asked for as a method enter the name and are refused with 422 (since S31 by the ordinary install and uninstall). Tested with an `EndWait` that fails, and over a whole Core.
- S29: what goes on after a restart runs in the loop of the runner and lives as long as it. The fakes honour their context; the app is awaited once and no error is logged. Stopping Core during the wait logs none either.
- Found on the way (3763ffbb): right after a restart a stop could be refused for a moment, although the job said that the app has to be closed. The old name is lent from the start now, with a test against a whole Core.

### S25
`waiting_for` is on the job over REST and the WebSocket, from the moment a switch waits for an open app until the app is closed. It is left out otherwise, and the stage stays `installing`.
- It is stored with the job (`AwaitClosing`, `EndWait` in the download queue), so a client sees it right after a restart. Any end of the job clears it.
- It goes as soon as the app is closed, also when the next thing fails and is tried again. If it can't be written, the old name stays lent while that is tried again, so the app can still be stopped.
- Only one place of this part waits for an app (`retarget/internal/rest`).
- A new example, `contract/download_job_waiting.json`; dto, openapi, asyncapi, http-api, websocket, commands, usecases and AGENTS.md follow.
- Tests against a whole Core: app open and then closed, seen over the WebSocket; the same over a restart; Core killed before the moves; app closed while Core is down.

### S26
- A file that is the same under both names (`os.SameFile`) counts as moved, and the move goes on from there. Another file under that name is still refused.
- One thing more than asked: when Core starts and finds one run under both names, it drops the name with fewer of its files. Otherwise each copy would be kept to the limit by itself, and text a living program wrote would be lost.
- Tests with Core ended after one, two and three links and a program that goes on writing.
- `r.suffixes()` and `work` wait for the merge of the output part.

### S14 to S24
Each has its code and a test, apart from what is listed here. fee94bc3 holds: while a switch waits for a name, a request for that name is refused at once, and only who needs it for something begun still comes in.
- S14: the extension installed into the arrow has neither code nor test, there are no extensions on this branch.
- S15: no test looks at the two log lines.
- S17: a reset is refused while the steps run or a dependency installs. When the runtime is gone all the same, what was added is worked out from the manifests.
- S22: `ListRows`, `FindRows` and `Edit` were still in long interfaces, now they stand in small ones.
- `ending_test.go` had grown over 500 lines; the tests of `Record` are in `concluding_test.go`.

### Checks at 46968410
| Check | Result |
|---|---|
| `gofmt -l`, `go build ./...`, `go vet ./...`, also windows, darwin and the integration tag | clean |
| `golangci-lint run --new-from-rev=b0d0bf46 ./...` | one finding, `starting.go:113`, the known one |
| `go test ./...` | only the two known netbridge tests (no IPv6 here); in earlier runs a wizard test too, see below |
| tests/integration, all other packages | pass |
| tests/integration switching, downloads, selfupdate with `-race` | pass |
| `go test -race -p 1 -parallel 1` over everything, as root, BusyBox first in PATH, on Ubuntu and not in the Alpine image | no data race; the two netbridge tests and the four known wizard tests fail |
| `make build-docs` | no difference |

One reader who wrote nothing went over the diff and S14 to S26 at 338dad7f. It found no lost data and no race. Its three points were fixed in 47b18695: 17 files in a folder, an interface of four methods, `waiting_for` that stayed for up to a minute after an error. No reader of mine has read the commits after it; those up to d082001e went to your reviews.

### Not certain
- `TestStop_TheAppAndTheBrowserItOpenedBothRun_OnlyTheAppEnds` in engine/wizard failed in two of eight runs of `go test ./...` on this branch, and passed in the last one. The stop can come before the stand-in browser has started. The file belongs to the output part and is gone on its branch, so nothing was changed here.
- Windows: a file that a program holds open may keep its old name until the next start. Not tried on Windows.

### Chosen
- The CLI doesn't show `waiting_for`; the point named the interfaces for clients only.
- The rules of the queue's commands are a package of their own (`commands/internal/rule`), and `Measured` is a method of the job.
