//go:build integration

package extensions_test

import "strings"

const (
	goOn    = "yes"
	fail    = "no"
	nothing = ""
)

type toolManifest struct {
	says        string
	alsoExposes string
	needs       []string
	installGate string
	updateGate  string
	updateCheck string
}

func (t toolManifest) text() []byte {
	return []byte(`schema: arrow@v0
metadata:
  name: Tool
  description: Says who it is
  license: MIT
targets:
  "*":
    tools: [` + strings.Join(quotedAll(t.needs), ", ") + `]
` + t.exposed() + `    lifecycle:
      install:
        - {type: run, title: install, command: ` + quoted(waitingAt(t.installGate)+t.written()) + `, timeout: 3600s}
      update:
        - {type: run, title: update, command: ` + quoted(waitingAt(t.updateGate)+t.updateCheck+t.written()) + `, timeout: 3600s}
      uninstall:
        - {type: run, title: uninstall, command: "echo gone"}
`)
}

func (t toolManifest) exposed() string {
	if t.says == nothing {
		return ""
	}
	return "    expose:\n      cli: [{name: tool, path: \"${INSTALL_PATH}/tool\"}" + t.exposedBesides() + "]\n"
}

func (t toolManifest) exposedBesides() string {
	if t.alsoExposes == nothing {
		return ""
	}
	return ", {name: " + t.alsoExposes + ", path: \"${INSTALL_PATH}/missing\"}"
}

func (t toolManifest) written() string {
	if t.says == nothing {
		return "echo done"
	}
	return `printf '#!/bin/sh\necho ` + t.says + `\n' > tool && chmod +x tool`
}

func waitingAt(
	gate string,
) string {
	if gate == "" {
		return ""
	}
	return `test "$(cat ` + gate + `)" = ` + goOn + ` && `
}

func quoted(
	text string,
) string {
	return `'` + strings.ReplaceAll(text, `'`, `''`) + `'`
}

func quotedAll(
	texts []string,
) []string {
	all := make([]string, len(texts))
	for i, text := range texts {
		all[i] = quoted(text)
	}
	return all
}
