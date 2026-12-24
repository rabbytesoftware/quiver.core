WORKING checks of the switch
2026-12-24T19:02:13Z

## Question: quiver.core's own row
internal/app/repositories/lifecycle/internal/retarget/admission.go (admit) and internal/app/selfarrow/selfarrow.go (EnsureRegistered).
Core's own row can be switched like any other. At the next start EnsureRegistered runs before the jobs. It adopts the row of the configured channel, or else of the build's channel, and removes every other row of Core. If the moves weren't finished by then, the job ends as `interrupted` although Core is the new version. If `self_update_channel` names the old channel, the switched row is removed again. This comes from reading the code; it wasn't run.
I'd refuse to switch Core's own row for now, with `state_violation`, because following another channel needs that setting to change too. It isn't built: it would be a new rule. Refuse it, or make the switch change the setting?

## Report, at 7bdd870c
Part 1's open points, the three merges and the switch are done and pushed. The points of 16:45Z to 18:12Z are done too.

Checks on 7bdd870c: build, vet (also windows and darwin), gofmt, all integration packages pass. `make build-docs` had no difference at cd15a986; nothing it reads changed since.
- Unit tests: only TestIsListenedOn/6_* and TestIsAnswered in engine/netbridge fail. This machine has no IPv6, and they fail on b0d0bf46 too.
- Lint: one finding, internal/api/v0/starting/starting.go:113 (exhaustive), from the output branch.
- Race detector: app, vault, cli, api and domain passed at b000e5ca. After that only lifecycle, its job runner and the CLI runtime commands and the transcript engine ran with it again.
- A separate reader went over the diff twice. The fixes after that (cd15a986, 7bdd870c) were tested but not read again.

Limits you should know:
- A switch whose step hangs can't be reset, because its names are held. The step's timeout or a restart of Core ends it.
- A move that can never succeed (for example ErrWorkDirTaken) is retried without end, and the names stay held.
- Only in the library: if Core ends between writing the new row and removing the old one, both rows stay and asking again answers already_exists. The files are with the new row, so remove the old one.
- A wrong checksum in the middle of the steps fails the switch without the one retry an update gets. While downloading it is retried.
- A dependency that a cascade had to leave because its name was held stays installed.
- The size is measured again after the switch, not copied.
- The check for extensions has no interface yet: unused it would be dead code. It belongs in admit.
- 18:12Z: archive.Rename now clears only the slot of a method that is about to move there; tested by repeating a half-done rename at once and after a restart. A test of the output part expected everything under the new name to go, so I changed it to a stale run of the same method. What is left: if Core ends between the files of one method, the older half of its output can be lost.
- Seen once under load: TestFollow_AnotherOneCarriesTheProgramOn failed, then passed 30 times alone.

Chosen: three folders were over 15 files, so deps/internal/installation, vault/internal/index and the CLI's runtime/internal/progress are packages of their own. usecases/mocks has 21 source files, one for each stub.
