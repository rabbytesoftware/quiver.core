FINISHED 47b1869565607fd1402550437eb6eb4ed97971f1
2026-12-24T23:05:30Z

## Report, at 47b18695 (from fee94bc3)

Four commits: the transcript (S26), `waiting_for` (S25), interfaces and tests split, and the end of a wait (S25, after the reader).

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

### Checks at 47b18695
| Check | Result |
|---|---|
| `gofmt -l`, `go build ./...`, `go vet ./...`, also windows, darwin and the integration tag | clean |
| `golangci-lint run --new-from-rev=b0d0bf46 ./...` | one finding, `starting.go:113`, the known one |
| `go test ./...` | the two known netbridge tests (no IPv6 here), and once `TestStop_TheAppAndTheBrowserItOpenedBothRun_OnlyTheAppEnds` in engine/wizard, see below |
| tests/integration, all other packages | pass |
| tests/integration switching, downloads, selfupdate with `-race` | pass |
| `go test -race -p 1 -parallel 1` over everything, as root, BusyBox first in PATH, on Ubuntu and not in the Alpine image | no data race; the two netbridge tests and the four known wizard tests fail |
| `make build-docs` | no difference |

One reader who wrote nothing went over the diff and S14 to S26 at 338dad7f. It found no lost data and no race. Its three points are fixed in 47b18695: 17 files in a folder, an interface of four methods, `waiting_for` that stayed for up to a minute after an error. Nobody else has read that last commit.

### Not certain
- The wizard test above failed once in `go test ./...` and passed in five runs after it. The stop can come before the stand-in browser has started. The file belongs to the output part and is gone on its branch, so nothing was changed here.
- Windows: a file that a program holds open may keep its old name until the next start. Not tried on Windows.

### Chosen
- The CLI doesn't show `waiting_for`; the point named the interfaces for clients only.
- The rules of the queue's commands are a package of their own (`commands/internal/rule`), and `Measured` is a method of the job.
