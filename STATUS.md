WORKING points S11 and S12
2026-12-24T20:09:25Z

## Report, at 8fb48927
All points up to 19:41Z are done and pushed.

What the 19:41Z note asked for:
1. The tests of retarget/moving_test.go are in ending_test.go now, beside ending.go (undoing.go before), which holds how a switch is recorded, ended and taken back.
2. What a switch adds is written on the arrow's runtime before it is installed (`AddedDeps`). When the steps end well the runtime makes it `KeptDeps`, so taking the moves back leaves it. When they fail or never ran it is taken away, also when the new version can't be read after a restart. For that `InheritState` carries `KeptDeps` along; the last move of a finished switch clears them.
3. Without hard links the older half and the label are copied first, then the current file is renamed, then the old ones go. One of the two folders is whole at every moment, and a test looks at both just before and just after the rename.
4. The Config interface has no comments, and Validate has one parameter a line.

What the 18:18Z note asked for:
1. Core's own row: `lifecycle/own_switcher.go` asks `selfarrow.Follower`, which writes `arrows.self_update_channel` and moves the row at once, the way the next start would. Then the ordinary update runs. An integration test switches a stable build to nightly-latest, restarts Core and finds row, setting and start in agreement; the replacing of the program itself isn't part of that test. Only a channel can be followed (`channel_not_found` otherwise), and a build without a version refuses.
2. A move that can never succeed takes the earlier moves back, ends the job as failed (new code `work_dir_taken`, 409) and lets the names go. What can pass later is still tried again.
3. The Rename is safe to repeat, and output is whole wherever Core ends: files are linked into the new place before the old names go.
4. A hanging step ends with `quiver download cancel` / `DELETE /v0/download/{job}`. A rename that was cut off is finished at the next start. A wrong checksum in the middle of the steps gets its one retry. A dependency left because its name was held goes at the end. TestFollow_AnotherOneCarriesTheProgramOn: the test looked before the child process was gone; 82 of 188 rounds failed under load before, 0 of 192 after.
5. starting.go:113 is left to where it came from.

Also found and fixed, each with a test:
- `self_update_channel` set by hand to a channel the build isn't from had no effect: the row was stored as an ordered channel and went on following the old one.
- The job runner could delete the folder a request was just filling, so an update or a switch failed at random.
- A job that had just failed, or was planned again for another version, could be downloaded once more at the old one.
- Settings are written under one lock now, since the switch writes them too.
- TestStop_RunHasMoreSteps_NoneOfThemBegins failed at random: it took another process of the first step for the second step.

Checks at 8fb48927: build, vet (also windows and darwin), gofmt, every integration package and `make build-docs` pass; the app repositories and the transcript pass with the race detector.
- Unit tests: only TestIsListenedOn/6_* and TestIsAnswered in engine/netbridge fail. This machine has no IPv6, and they fail on b0d0bf46 too.
- Lint: one finding, internal/api/v0/starting/starting.go:113.
- At ec4d74f7: the race detector over app, domain, vault, wizard, api and cli; switching and selfupdate three times with it.
- A separate reader went over the changes twice. It found seven gaps, all fixed: a move resumed when the version can't be read any more, a rename finished twice, an update of Core slipping in, a cancel just before a run begins, a cancel that meets a read error, a caller that leaves in the middle, and a cancel while another install is awaited. The second time it found two in those fixes. a9381073 fixes them. That commit and the ones for 19:41Z are tested, but weren't read by anyone else.

Not certain:
- The checksum retry in the middle of a switch is covered by unit tests only, not on a real Core.
- The check for extensions has no interface yet: unused it would be dead code. It belongs in `admit`.

Chosen: AGENTS.md said Core's update has no special case in lifecycle. I added one sentence there for the switch of Core's own row.
