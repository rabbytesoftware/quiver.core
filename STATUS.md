FINISHED 5956bc947a42f777d5b9b8d072953adefe753dee
2026-12-24T22:24:39Z

Open questions: none that stop anything. What I'd like looked at is under "Choices" and "Not certain".

Report, last commit 5956bc947a42f777d5b9b8d072953adefe753dee.

Points (the ones before G26 stand as reported for 229e6b35, apart from what these change):
- G26 done. The cause is the test's. Closing "as in a crash" only closed the HTTP side; that Core went on living in the test process, and its stop step (`sleep 1`) ended by itself. It recorded `ready` before the second Core opened the store. The second Core then had nothing to recover and sent no event, and the test waited for that event until its limit. Nobody in Core waits for anybody. The four tests that crash in the middle of a step had the same gap. Their step now stays until the test is over, and the crashed Core is ended after the test. 48 runs of the four, 12 at a time, passed; before, 12 of 14 parallel starts hung. 1aadf292 is something else: there Core was ended too early, here too late.
- G27, G28, G42 done. New interfaces have at most three methods, embedded ones counted; admission, removal, keeping, parentturn, the graph's links and the gate are structs, and who uses them declares what it needs. JobRunner is back at four. The composites lifecycle.Arrow, Graph and Runtime are as before.
- G29, G36 done. An update, or an install of an extension, whose family is busy stays `queued` and keeps its place; the jobs behind it go on, and it can be cancelled, moved and paused. The runner is woken when the turn is given back (`jobrunner/internal/gate`). Parent and release are chosen again before the install. Tested with a held update, an install, an update and an unrelated job, cancelled, paused, and over a restart, in the unit tests and against a whole Core (the pause only in the unit tests).
- G30, G37 done. Removing a parent is refused at once with `state_violation`, and `namespaces` names the extension or the other version that is busy. Jobs that only wait or download are cancelled.
- G31, G41 done. An adoption asks nobody. The second check, familylinks and the nil branches are gone; the arrow repository gets `ParentOf` from the graph's links, which are built first.
- G32 done. A name in a shell default is no reason for `missing_variable`. A port named there still counts as used, and for an extension the name still has to be plain.
- G33, G35, G38, G39, G40 done. `manifold.NewerReleases` leaves out what is known to be older. An install looks at the newest releases each time. A refused plan puts the link back and hasn't moved the row. An update asked for while an install concludes gets a job of its own behind it.
- G34 done: place, mark, queue.
- G43 done. An adoption with a commit that differs from the row, or on a new row, stamps `InstalledAt`, and the size is measured again. The same version again changes nothing.
- G45 done. What the queue couldn't take has a time of its own. A family that becomes free doesn't bring it forward; only its timer and a change of the queue do. Tested with an end that can't be written for good, counting the tries.
- G46 done. A dependency is resolved at the identity its edge declares (`DependencyEdge.Identity()`). Tested with a default version that isn't judged, and with a cycle in the right one.
- G47 done. A removal asks all it needs first and withdraws jobs only then.
- G48 done. An arrow found with a job is marked as wanted also when the client has left.
- G49 done. An adoption that moves a row to another version stamps `InstalledAt`, also without a commit. The docs say it.
- G50 done, the style items too.
- G51 done. The job that downloads, or the paused one, is always first; one that is taken past others moves there. A family that becomes free doesn't put a running download back. "Download now" on a job that has to wait puts it behind the one that downloads or is paused, and ends no pause.
- G52 done. Pause and resume take only the first job again. `requeueReplaced` stays, because a download whose family became busy still needs it. Tested with a pause while another waits, a family that becomes free, and a resume by the same id, also over a restart.
- G53 done. Only what belongs to the version that goes holds up its uninstall. Tested with two versions, with and without extensions.
- G54 done. A removal that waits goes before the jobs of the family.

Faults found on the way, fixed:
- After an adoption, an extension that already didn't fit would have held back every update of the parent. Only one that fits now and would stop fitting does.
- TestShared_WhatWasInstalledMeanwhile_IsNotWaitedFor failed once: it took for granted that one job installs before the next one downloads. Both begin at the same time, and the test takes them in either order now.
- A download that ended while the runner was deciding could be fetched a second time: seen once in 144 runs under load when its family had become busy, and found by a reader for one that failed. The runner notes which download runs before it reads the queue, and passes over that one. Two tests hold the runner at exactly these moments; without the fix each fails 30 times of 30.
- "Download now" on a waiting job was forgotten when its family became free during a pause.

Checks on that commit:
- gofmt, build, vet for linux, windows and darwin: clean. golangci-lint from 3313fd10: 0 findings. Swagger generated again without a difference; asyncapi valid.
- go test ./...: 294 packages pass, one fails: engine/netbridge with TestIsListenedOn and TestIsAnswered, because this machine has no IPv6.
- go test -race on the changed packages: 78 pass. tests/integration with -race: all 21 pass.
- The CI job's tests in `golang:1.26-alpine`, as root, with -race, four packages at a time in place of one: 294 pass, and only the same two IPv6 tests fail. tests/integration wasn't run in that image.
- The tests of the job runner, 12 processes at a time with 12 rounds each: all pass.
- One reader that wrote nothing went through 32d7eef9..933b992a (an earlier one through the same part before its last commit). It found a second moment for the double download, two sentences in the docs that were not exact, and two files that only hold an interface and have no test file. The first three are fixed in the last commit, which only I have read. The two files are as the others of their kind (`links.go`, `new_rows.go`).

Choices:
- A waiting job says `queued`; the API has no stage `waiting`, and I added none.
- A download whose family becomes busy goes on to its end and waits then, with its files kept.
- A job without files installs during a pause, unless it had to wait for its family before; then it waits for the end of the pause.
- "Download now" on a waiting job while nothing downloads and nothing is paused puts it first, until the next one begins to download.
- Jobs of all versions of an arrow still go one after another.
- An uninstall of an extension itself, while its own job installs, is answered with `download_already_installing`.
- An arrow without extensions can be uninstalled while another version of it updates.
- A second request to uninstall the same parent is refused while the first one runs; before, it waited.
- A new row adopted without a commit (seeded, or from a collection) doesn't get `InstalledAt`. Neither does an adoption of the very version the row already names, also when nothing was ever installed from that row.

Not certain:
- Stopping an arrow whose program outlived a crash of Core (`detached`) sets it to `ready`, but the program goes on. I saw it in TestCrash_Detached_StopTerminatesProcess, which only looks at the state. It has nothing to do with extensions, so I left it.
- In single quotes and behind a backslash a dependency's name shows as `${QUIVER_TEXT_n}`; in a second shell inside double quotes it is an error.
- Folders that had more than 15 files before still have: api/v0/dto, app/models, domain, ruleset/arrow, tests/kit.
- Nothing was run on Windows or macOS, only vet.
