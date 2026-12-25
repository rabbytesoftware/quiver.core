//go:build integration

package switching_test

import "strings"

const manifestHead = `schema: "arrow@v0"
metadata:
  name: %NAME%
  description: An arrow that keeps a world
targets:
  "*":
%TOOLS%    lifecycle:
`

func toolsLine(
	tools []string,
) string {
	if len(tools) == 0 {
		return ""
	}
	return "    tools:\n      - " + strings.Join(tools, "\n      - ") + "\n"
}

func method(
	name string,
	command string,
) string {
	return `      ` + name + `:
        - type: run
          title: Run
          command: '` + command + `'
          timeout: 120s
          exit_on_failure: true
`
}

func manifestOf(
	name string,
	tools []string,
	methods ...string,
) string {
	head := strings.NewReplacer("%NAME%", name, "%TOOLS%", toolsLine(tools)).Replace(manifestHead)
	return head + strings.Join(methods, "") + method("uninstall", "echo uninstalled")
}
