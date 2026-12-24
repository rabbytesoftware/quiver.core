FINISHED d520a99ac8f9b7d94c2e4373cf4369b67415627b
2026-12-24T18:57:03Z

Open questions: none.

Report, last commit d520a99ac8f9b7d94c2e4373cf4369b67415627b.

Points:
- G1 taken back. The vault, the shelf and their documents have no change of this branch left; names and folders are those of develop.
- G2, G5, G8 done. A value that isn't plain, or a name without one, refuses install, update, start and custom methods when a run step of that method names it. On stop and uninstall that step isn't run, counts as completed, and the log has its title and the names. The folder of an arrow is such a value too; only its place below the vault's folder is looked at, so a home with a space is no reason to refuse. `%XX` and the digest of a cut name, which Core writes itself, count as plain, so a parent on `v1.*` or `feat/x` can have extensions. `${ARROW_APP}` has no value in an extension.
- G3 done. 586b4c22 is merged, and the result has the changes of both sides.
- G4 done. `match.extension` is left out. One test walks from the search to the uninstall of the parent.
- G6 done. An add and an install take the newest of up to 10 releases of a channel or a constraint that extends the same arrow and is accepted. A release without a manifest or with one that can't be read is passed over. `available` names the newest, and a refusal has the problems of the newest.
- G7 and the layout notes up to 18:31Z done.

Faults found on the way, fixed with tests:
- An extension that another arrow names as a tool or service was refused although its parent was installed. It joins its parent now.
- A step with a parent's folder in it could run without a value when the extension had no recorded parent. It isn't run now.
- A discovery pass could start one candidate too many. Both halves had found it; one fix is left.

Checks on that commit:
- gofmt, build, vet for linux, windows and darwin: clean. golangci-lint from 3313fd10: 0 findings. Swagger generated again without a difference and asyncapi valid (the two steps of `make build-docs`, run by hand).
- go test ./...: 289 packages pass, one fails: engine/netbridge with TestIsListenedOn and TestIsAnswered, because this machine has no IPv6.
- go test -race on the changed packages: 64 pass. tests/integration with -race: all 21 pass.
- Two readers that wrote nothing went through the diff, the second one before 18:31Z. What they found is fixed. The commits after that were only read by me.

Not certain:
- Nothing was run on Windows or macOS, only vet.
- When a job is cancelled, the link of an extension, the mark that its parent is wanted and the row of a dependency stay. docs/spec/usecases.md says so.
