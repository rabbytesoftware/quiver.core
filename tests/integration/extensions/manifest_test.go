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

const takingMarkedAddOns = `extensions:
  add-on:
    label: Add-on
    plural: Add-ons
    install:
      run: ["touch ${PARENT_PATH}/* ${PARENT_PATH}/*"]
    uninstall:
      run: ["rm ${PARENT_PATH}/*", "rm ${PARENT_PATH}/${quiver.test/quiver-test/ext-library.MARK}"]
    allow: [dependencies]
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

func libraryOffering(
	version string,
	mark string,
) []byte {
	return []byte(`schema: arrow@v0
metadata:
  name: Library
  description: Offers the name of a mark, ` + version + `
  license: MIT
targets:
  "*":
    exports:
      MARK: "` + mark + `"
    lifecycle:
      install:
        - {type: run, title: install, command: "echo installed"}
      uninstall:
        - {type: run, title: uninstall, command: "echo gone"}
`)
}

func markedAddOn(
	library string,
) []byte {
	return []byte(`schema: arrow@v0
metadata:
  name: Marked add-on
  description: Puts a mark of its library into the server
  license: MIT
extends:
  arrow: quiver.test/quiver-test/ext-server
  type: add-on
targets:
  "*":
    tools: ["` + library + `"]
    lifecycle:
      install:
        - {type: run, title: add, command: "touch ${PARENT_PATH}/maps ${PARENT_PATH}/mark"}
      uninstall:
        - {type: run, title: remove the mark, command: "rm ${PARENT_PATH}/${quiver.test/quiver-test/ext-library.MARK}"}
        - {type: run, title: remove, command: "rm ${PARENT_PATH}/maps"}
`)
}
