//go:build integration

package extensions_test

const parentTargets = `targets:
  "*":
    lifecycle:
      install:
        - {type: run, title: install, command: "echo installed"}
      uninstall:
        - {type: run, title: uninstall, command: "echo gone"}
`

const takingAddOns = `extensions:
  add-on:
    label: Add-on
    plural: Add-ons
    install: {run: "touch ${PARENT_PATH}/*"}
    uninstall: {run: "rm ${PARENT_PATH}/*"}
`

const takingOtherAddOns = `extensions:
  add-on:
    label: Add-on
    plural: Add-ons
    install: {run: "./add-on.sh *"}
    uninstall: {run: "rm ${PARENT_PATH}/*"}
`

func parent(
	version string,
	extensions string,
) []byte {
	return []byte(`schema: arrow@v0
metadata:
  name: Server
  description: Takes maps and skins, ` + version + `
  license: MIT
` + extensions + parentTargets)
}

func addOn(
	version string,
	file string,
) []byte {
	return []byte(`schema: arrow@v0
metadata:
  name: Add-on
  description: Puts one file into the server, ` + version + `
  license: MIT
extends:
  arrow: quiver.test/quiver-test/ext-server
  type: add-on
targets:
  "*":
    lifecycle:
      install:
        - {type: run, title: add, command: "touch ${PARENT_PATH}/` + file + `"}
      uninstall:
        - {type: run, title: remove, command: "rm ${PARENT_PATH}/` + file + `"}
`)
}

func using(
	tool string,
) []byte {
	return []byte(`schema: arrow@v0
metadata:
  name: App
  description: Names an extension among its tools
  license: MIT
targets:
  "*":
    tools: ["` + tool + `"]
    lifecycle:
      install:
        - {type: run, title: install, command: "echo installed"}
      uninstall:
        - {type: run, title: uninstall, command: "echo gone"}
`)
}
