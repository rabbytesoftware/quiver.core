WORKING taking the folder names back
2026-12-24T18:19:39Z

Open question 1: the release of an extension is picked before its parent is known.
Where:
- internal/app/repositories/arrow/internal/store/selector.go:52 (`ResolveInstall`): an add reads the manifest of the newest release of the selector. Only then does cataloguing.go (`checkAdded`) ask the versions of the parent in the library, and it refuses the add when that one release doesn't fit.
- internal/app/repositories/lifecycle/internal/deps/install_planner.go:63 (`advancedNeedsInstall`): an install moves the row to the newest release (`advanceToAvailable`) before `JoinParent` looks for the installed parent. When `Advance` answers `extension_not_accepted`, the install is refused, also when the release on the row fits.
Nothing on the way lists the releases of a selector: `manifold.Drift` and `ResolveInstall` know one target.
What I'd choose: the versioning engine gets one more pure answer, the releases a selector admits in one snapshot, newest first. The arrow repository gets one method that reads their manifests in that order and stops at the first that an installed parent accepts, at most 10 of them. The add uses it when the namespace names no version, and the install for an extension whose row follows a channel or a constraint. A pin, a commit and a tag that moves have one release and stay as they are. The row keeps its selector, so `available` goes on naming the newest release, and an update to it is refused as today. When none fits, the refusal has the problems of the newest.
Not touched until it is answered: is the add meant too, or only the install of a row that is there? Is a limit of 10 right?

Open question 2: `match.extension`.
No field named `match` exists in the API on this branch, on claude/atlantis-ext-rules or on the other branches. The search answers with `extends` and `extension_type` for each result. I'd leave it at that. If a field is meant that says in which arrow of a search an extension was found, please say its shape.

Report, last commit 57b9ecf8dab144ee93d412ac90acc60df02401b6.

Points:
- G1 done. Names hold lower case letters, digits, `. _ - + @ =` and %XX; the mark of a cut name is `%7e`. A folder under an older spelling is renamed when it is first opened. Chosen: one whose old path holds nothing a shell reads stays where it is. Those are names with upper case letters, such as `github.com/Acme/tool@v1`, and branches in nested folders. Renaming them would break the links into folders of arrows that are installed.
- G2 done. The step's command is emptied, it counts as completed, and the log has its title and the names.
- G3 done. 54b909ca is merged. The result has both sides' changes; only the three files with a conflict have lines that were joined.
- G4 done, except for question 2. An install now reads the parent's versions as the search does, and its refusal names the problems of the version that comes closest, as an add does. The walk through it all is TestExtensions_FromTheSearchToTheUninstallOfTheParent.
- G5, G7, G8 and the layout notes up to 17:52Z done. G6 is question 1 and nothing of it is changed. `${ARROW_APP}` counts as a name without a value in an extension, because an extension can't have an app of its own.

Checks on that commit:
- gofmt, build, vet for linux, windows and darwin: clean. golangci-lint from 3313fd10: 0 findings. Swagger generated again without a difference, asyncapi valid (the two steps of `make build-docs`, run by hand).
- go test ./...: 287 packages pass, one fails: engine/netbridge with TestIsListenedOn and TestIsAnswered, no IPv6 here.
- go test -race on the changed packages: 59 pass. tests/integration with -race: all 21 pass.
- Nothing was run on Windows or macOS, only vet.
- Another reader went through the diff. Fixed after it: Windows refused to put a folder with `%XX` on the Path; a collection's file was hidden once an arrow inside it had a new folder; a name could find the folder of another identity.

Known and left:
- A link to a folder that is renamed (`~/.quiver/bin`, a menu entry) points at nothing until the arrow is updated, or uninstalled and installed again. docs/spec/vault.md says so.
- On Windows a folder that is in use can't be renamed, and then every method of that arrow answers with the error.
- Upper case letters take three characters now. A repository name with about 21 of them can be cut before its `@`, and then its exposed entries aren't recognised as Quiver's.
- A run step without a command starts no shell any more, for ordinary arrows too. It was an empty shell that ended at once.
