FINISHED fd2a55d9d7600b89a89229a1abe18860de43516d
2026-12-24T17:18:03Z

# Report

Done: domain types and `ExtensionFit`, manifest keys and rules, rows and the check before a write, vault index, live discovery and offline search by `extends`/`type`, the API fields, docs and swagger. The nesting notes are done, checked over the whole diff with a syntax-tree script.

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
- acceptance.go: without the parent in the library, an update of an extension's row isn't checked at all, also not for parts no extension may have.
- lifecycle/internal/deps/install_planner.go (advanceToAvailable): a newer release that doesn't fit makes the install fail instead of installing the recorded one. Not changed, the other half owns it.
- `GET /v0/arrow/:ns/manifest` doesn't show `extends` or `extensions`. Not asked for, not changed.
- An accepted extension without the general topic is in the vault after a pass, so the offline general search shows it too.
- A checksum's URL isn't compared with a text.
- A trial merge with claude/atlantis-ext-lifecycle conflicts in AGENTS.md, docs/spec/http-api.md and dto/arrow_list_item.go.

## Chosen
- label, plural and install are required; `allow` is a list.
- A `*` also takes the extension's own ports with a plain name; a value of another arrow never.
- A problem about a method has `method` only; `step` counts from 0.
- `type` without `extends` is 400.
- Offline, extensions in the library are shown without a new check; seen ones only when a known version of the parent accepts them.
- An extension is never probed for being preinstalled.
