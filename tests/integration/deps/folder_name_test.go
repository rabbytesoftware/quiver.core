//go:build integration

package deps_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const (
	namedLibrary = "quiver.test/quiver-test/named-library"
	namedTag     = "v1;touch${IFS}made-by-a-name;echo$(touch${IFS}made-by-a-name)&"
)

func namedLibraryManifest() []byte {
	return []byte(`schema: arrow@v0
metadata: {name: Library, description: Has a tag with signs in it, license: MIT}
targets:
  "*":
    lifecycle:
      install:
        - {type: run, title: install, command: "echo installed"}
      uninstall:
        - {type: run, title: uninstall, command: "echo gone"}
`)
}

func namingItsLibrary(
	written string,
) []byte {
	return fmt.Appendf(nil, `schema: arrow@v0
metadata: {name: App, description: Writes down the folder of its library, license: MIT}
targets:
  "*":
    tools: ['%[1]s@%[2]s']
    lifecycle:
      install:
        - {type: run, title: install, command: "echo ${%[1]s.INSTALL_PATH} > %[3]s/_install"}
      execute:
        - {type: run, title: start, command: "echo ${%[1]s.INSTALL_PATH} > %[3]s/_execute"}
      uninstall:
        - {type: run, title: uninstall, command: "echo ${%[1]s.INSTALL_PATH} > %[3]s/_uninstall; ls -A > %[3]s/left"}
`, namedLibrary, namedTag, written)
}

func (s *DepsSuite) endOf(
	events <-chan dto.ArrowRuntimeDTO,
	method string,
) (outcome string) {
	for event := range events {
		if event.LastReturn != nil && event.LastReturn.Method == method {
			return event.LastReturn.Outcome
		}
	}
	return "no end seen"
}

func (s *DepsSuite) TestDeps_FolderOfADependency_IsOneWordInACommand() {
	written := s.T().TempDir()
	s.Repos.Set("quiver-test/named-library", kit.BuildTaggedRepo(s.T(), namedTag, namedLibraryManifest()))
	s.Repos.Set("quiver-test/named-app", kit.BuildTaggedRepo(s.T(), "v1", namingItsLibrary(written)))
	app := kit.NSFor("quiver-test/named-app", "v1")
	env := s.NewEnv()
	quiver := env.CLIClient(s.T())
	s.Require().NoError(quiver.AddArrow(s.T().Context(), app))
	events, err := quiver.SubscribeRuntime(s.T().Context(), app)
	s.Require().NoError(err)
	folder, err := env.Vault.WorkDirPath(domain.Namespace(namedLibrary + "@" + namedTag))
	s.Require().NoError(err)

	for _, method := range []string{domain.MethodInstall, domain.MethodExecute, domain.MethodUninstall} {
		_, started, err := quiver.ExecuteMethod(s.T().Context(), app, strings.TrimPrefix(method, "_"), nil)
		s.Require().NoError(err)
		s.Require().True(started)
		s.Require().Equal("success", s.endOf(events, method))

		content, err := os.ReadFile(filepath.Join(written, method))
		s.Require().NoError(err)
		s.Equal(folder+"\n", string(content))
	}

	left, err := os.ReadFile(filepath.Join(written, "left"))
	s.Require().NoError(err)
	s.Empty(string(left))
}
