FINISHED ae1f0f683eb5d24e1d8401f8ec9ffb3e3fc01616
2026-12-24T19:02:49Z

# Report

Done: domain types and `ExtensionFit`, manifest keys and rules, rows and the check before a write, vault index, live discovery and offline search by `extends`/`type`, the API fields, docs and swagger. The nesting notes are done, checked over the whole diff with a syntax-tree script.

The notes V1 to V8 and points 1 to 14 are done.

## Checks on the last commit
- `go build`, `go vet` (linux, windows, darwin), `gofmt -l`: clean
- `golangci-lint` 2.12.1 from the base: 0 findings; the whole repository: 0
- `go test ./...`: only `TestIsListenedOn` and `TestIsAnswered` in engine/netbridge fail, as on the base (no IPv6 on this machine)
- `go test -race` on the changed packages: passes
- tests/integration with -race: all 20 packages pass
- `make build-docs`: no difference
- One independent reading and a second one. Fixed after the first: a port name could carry shell text past a `*`, a port named PARENT_PATH could stand for the parent's folder, and a refused candidate was still indexed.

## Open or worth knowing
- `${REF}` in a `*` is judged as written. A tag name may hold shell characters; the value is checked only on claude/atlantis-ext-lifecycle, so neither branch should ship alone.
- acceptance.go: without the parent in the library, an update of an extension's row is only held to what no extension may have (validation refuses that now). Its texts aren't compared, and a new manifest may stop extending anything.
- lifecycle/internal/deps/install_planner.go (advanceToAvailable): a newer release that doesn't fit makes the install fail instead of installing the recorded one. Not changed, the other half owns it.
- `GET /v0/arrow/:ns/manifest` doesn't show `extends` or `extensions`. Not asked for, not changed.
- An accepted extension without the general topic is in the vault after a pass, so the offline general search shows it too.
- A checksum's URL isn't compared with a text.
- A trial merge with claude/atlantis-ext-lifecycle conflicts in AGENTS.md, docs/spec/http-api.md and dto/arrow_list_item.go.

## Chosen
- label, plural and install are required; `allow` is a list.
- A `*` also takes the extension's own ports with a plain name; a value of another arrow never.
- A step that fits no text is `step_not_allowed`. A problem about a method has `method` only; `step` counts from 0.
- `type` without `extends` is 400.
- Offline, an extension in the library is shown with the versions a known version of the parent accepts. A seen version is judged by its own manifest, and is `installed` when the library holds the extension in another version.
- An extension is never probed for being preinstalled.
- A forbidden part in a manifest is named by the same rules as in the check; a part of the whole arrow has the field `extends`.

Since 54b909ca: flattening the discovery loop had let a browse pass start one candidate too many now and then (a race run showed it, 3 of 400 rounds). The count comes first again, and 400 rounds pass.
- With `os`, the offline search judges an extension by its steps on that system. The live pass takes no `os` when it starts and judges for this computer.
