FINISHED 229e6b3564340dec3539cf20b6aafe3c1ba30a8e
2026-12-24T20:24:27Z

Open questions: none that stop anything. What I'd like looked at is under "Choices" and "Not certain".

Report, last commit 229e6b3564340dec3539cf20b6aafe3c1ba30a8e.

Points:
- G3, G4, G6, G7, G9, G10, G12: done as reported before, apart from what the points below change. G1 is taken back. ae1f0f68 is merged.
- G13, G14, G15 done. `shelltext` is gone. A name whose value isn't plain, or that Quiver knows and that has no value, stays in the command, and the environment of that step holds the name with its own text. A dependency's name is written as `${QUIVER_TEXT_n}`. Known are the built-in names, the ports of the arrow and the names of its declared dependencies. Any other name belongs to the shell and is no reason to refuse. A name inside a default, `${CACHE:-${INSTALL_PATH}}`, is filled in now, for every arrow.
- G16 done. A job is done only when the parent is marked, also after a restart; an error of the mark is tried again.
- G17 done. Once an extension is gone, every refusal is `extension_removal_failed` with `removed` and `message`; `namespaces` names the arrow itself when that one couldn't go.
- G18 done. When the files are here, parent and release are chosen again if the release moved or the recorded parent isn't there or refuses. If the parent changes after that, once more when the install is refused.
- G19, G22 done. `lifecycle/internal/parentturn` is one turn for all versions of a parent: a removal until the parent begins to leave, an update until it is settled, the choice of a parent, the begin of an extension's install or update, an adoption, and the orphan clean-up. Jobs are cancelled before the extensions are read.
- G20 done. Release and parent are chosen and the run is prepared before anything is written.
- G21: both were real. An extension that names its own parent as a tool doesn't keep it any more. Adopting a version that would strand an extension is refused with `extension_not_accepted`.
- G23 done. An update takes the newest newer release that fits, and only that one is recorded as `available`. Without one an update answers like a current arrow (200).
- G24 done. Each row of the family is asked about before the first is removed.
- G25 done, except this: advance and cataloguing still import `arrow/internal/store` and `commands`, as before this part. cataloguing no longer imports advance; the mapping of errors is in `app/errors`. The package `extension` became admission, removal, keeping and parentturn.
- 20:04Z done: comments, nesting and signatures, also at the other places of the diff where the checker found the same.

Faults found on the way, fixed with tests:
- An update asked for right after an install ended was answered with the job of the install and never ran (5 of 48 runs of TestLifecycle_UpdateMethod under load, 0 of 48 on 3313fd10). Now 64 of 64 pass under the same load.
- An update asked for while an install job adds what an installed arrow misses is refused with `download_already_installing` in place of being answered with that job.

Checks on that commit:
- gofmt, build, vet for linux, windows and darwin: clean (windows and darwin one commit earlier, after which only a test changed). golangci-lint from 3313fd10: 0 findings. Swagger generated again without a difference; asyncapi valid.
- go test ./...: 293 packages pass, one fails: engine/netbridge with TestIsListenedOn and TestIsAnswered, because this machine has no IPv6.
- go test -race on the changed packages: 72 pass. tests/integration with -race: all 21 pass.
- Three readers that wrote nothing went through the changes since c0ed0941, one after another; what they found is fixed. The last two commits, which answer the third one, were only read by me.

Choices:
- A request to install an extension while its parent updates stays open until that update is settled.
- An adoption that would strand an extension is refused, although the version is there already.

Not certain:
- TestCrash_MidStop_Recovery ran into its 120 seconds once, in one of five full runs, with other suites running beside it. 96 runs under load, half of them on 3313fd10, passed. I didn't find why.
- While a parent updates and an extension of it that was downloaded has to be chosen again, other downloads wait with it.
- In single quotes and behind a backslash a dependency's name shows as `${QUIVER_TEXT_n}`; in a second shell inside double quotes it is an error. A shell form such as `${REF%.*}` alone gets nothing from Quiver.
- Folders that had more than 15 files before still have: api/v0/dto, app/models, domain, ruleset/arrow, tests/kit. The rules half added files to app/models and domain.
- Nothing was run on Windows or macOS, only vet and the text that is built for them.
