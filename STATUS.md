WORKING values in a command
2026-12-24T17:42:37Z

Open question 1: the release of an extension is picked before its parent is known.
Where:
- internal/app/repositories/arrow/internal/store/selector.go:52 (`ResolveInstall`): an add reads the manifest of the newest release of the selector. Only then does cataloguing.go (`checkAdded`) ask the versions of the parent in the library, and it refuses the add when that one release doesn't fit.
- internal/app/repositories/lifecycle/internal/deps/install_planner.go:63 (`advancedNeedsInstall`): an install moves the row to the newest release (`advanceToAvailable`) before `JoinParent` looks for the installed parent. When `Advance` answers `extension_not_accepted`, the install is refused, also when the release on the row fits.
Nothing on the way lists the releases of a selector: `manifold.Drift` and `ResolveInstall` know one target.
What I'd choose: the versioning engine gets one more pure answer, the releases a selector admits in one snapshot, newest first. The arrow repository gets one method that reads their manifests in that order and stops at the first that an installed parent accepts, at most 10 of them. The add uses it when the namespace names no version, and the install for an extension whose row follows a channel or a constraint. A pin, a commit and a tag that moves have one release and stay as they are. The row keeps its selector, so `available` goes on naming the newest release, and an update to it is refused as today. When none fits, the refusal has the problems of the newest.
Not touched until it is answered: is the add meant too, or only the install of a row that is there? Is a limit of 10 right?

Open question 2: `match.extension`.
No field named `match` exists in the API on this branch, on claude/atlantis-ext-rules or on the other branches. The search answers with `extends` and `extension_type` for each result. I'd leave it at that. If a field is meant that says in which arrow of a search an extension was found, please say its shape.
