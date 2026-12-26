//go:build integration

package extensions_test

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	touchNote = "touch ${PARENT_PATH}/noted"
	writeMark = "echo ${quiver.test/quiver-test/ext-library.MARK} > ${PARENT_PATH}/noted"

	takingMarks = `extensions:
  add-on:
    label: Add-on
    plural: Add-ons
    install:
      run: ["` + touchNote + `", "` + writeMark + `"]
    uninstall:
      run: ["rm ${PARENT_PATH}/noted"]
    allow: [dependencies]
`
)

func noting(
	command string,
	tools ...string,
) []byte {
	return []byte(`schema: arrow@v0
metadata: {name: Noting, description: Notes the mark of its library, license: MIT}
extends: {arrow: quiver.test/quiver-test/ext-server, type: add-on}
targets:
  "*":
    tools: [` + strings.Join(tools, ", ") + `]
    lifecycle:
      install:
        - {type: run, title: note, command: "` + command + `"}
      update:
        - {type: run, title: note, command: "` + command + `"}
      uninstall:
        - {type: run, title: remove, command: "rm ${PARENT_PATH}/noted"}
`)
}

func (s *ExtensionsSuite) TestExtensions_AValueOfALibraryNobodyAddedYetIsFilledIn() {
	server := s.publish("ext-server", parent("v1.0.0", takingMarks))
	library := s.publish("ext-library", libraryOffering("v1.0.0", "plain"))
	installed := s.publish("ext-installed", noting(writeMark, library))
	s.boot()

	for _, ns := range []string{server, installed} {
		s.add(ns)
		s.finish(ns, "install")
	}

	s.Equal("plain\n", s.noteOf(installed))
}

func (s *ExtensionsSuite) TestExtensions_AValueOfALibraryAnUpdateBringsIsFilledIn() {
	server := s.publish("ext-server", parent("v1.0.0", takingMarks))
	library := s.publish("ext-library", libraryOffering("v1.0.0", "plain"))
	updated := s.publish("ext-updated", noting(touchNote))
	s.boot()
	for _, ns := range []string{server, updated} {
		s.add(ns)
		s.finish(ns, "install")
	}
	s.release("ext-updated", "v1.1.0", noting(writeMark, library))

	s.finish(updated, "update")

	s.Equal("plain\n", s.noteOf(updated))
}

func (s *ExtensionsSuite) noteOf(
	ns string,
) string {
	noted, err := os.ReadFile(filepath.Join(s.detail(ns).LastReturn.Variables[domain.VarParentPath], "noted"))
	s.Require().NoError(err)
	return string(noted)
}
