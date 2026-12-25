//go:build integration

package extensions_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

type replacement struct {
	home    string
	gate    string
	library string
	app     string
}

func (s *ExtensionsSuite) gate() string {
	gate := filepath.Join(s.T().TempDir(), "gate")
	s.Require().NoError(syscall.Mkfifo(gate, 0o600))
	return gate
}

func (s *ExtensionsSuite) answer(
	gate string,
	word string,
) {
	s.Require().NoError(os.WriteFile(gate, []byte(word), 0o600))
}

func (s *ExtensionsSuite) appWithLibrary() (r replacement) {
	r.home, r.gate = s.T().TempDir(), s.gate()
	s.publish("ext-library", toolManifest{says: "library"}.text())
	r.library = kit.NSFor("quiver-test/ext-library", "v1.*")
	r.app = s.publish("ext-app", toolManifest{needs: []string{r.library}}.text())
	s.bootAt(r.home)
	s.add(r.app)
	s.finish(r.app, "install")
	s.Require().Equal("library", s.toolSays(r.home))
	return r
}

func (s *ExtensionsSuite) replaced(
	next toolManifest,
) (r replacement) {
	r = s.appWithLibrary()
	next.updateGate = r.gate
	s.release("ext-app", "v1.1.0", next.text())
	return r
}

func (s *ExtensionsSuite) tool(
	home string,
) string {
	bin, err := paths.BinAt(home)
	s.Require().NoError(err)
	return filepath.Join(bin, "tool")
}

func (s *ExtensionsSuite) toolSays(
	home string,
) string {
	said, err := exec.Command(s.tool(home)).Output()
	if err != nil {
		return nothing
	}
	return strings.TrimSpace(string(said))
}

func (s *ExtensionsSuite) endOf(
	job string,
) string {
	return kit.WaitForJob(s.T(), s.quiver, job, kit.Finished).Stage
}

func (s *ExtensionsSuite) updateSaying(
	r replacement,
	word string,
) (stage string) {
	job := kit.Begin(s.T(), s.quiver, r.app, "update")
	s.answer(r.gate, word)
	return s.endOf(job)
}

func (s *ExtensionsSuite) checkKept(
	r replacement,
) {
	s.T().Helper()
	s.Equal("v1.0.0", s.detail(r.app).ResolvedRef)
	s.Equal(string(domain.ArrowStateReady), s.detail(r.library).State)
	s.NotContains(s.env.StateHistory(r.library), string(domain.ArrowStateUninstalling))
	s.Equal("library", s.toolSays(r.home))
}

func (s *ExtensionsSuite) checkReplaced(
	r replacement,
	says string,
) {
	s.T().Helper()
	s.env.WaitForState(s.T(), r.library, domain.ArrowStateAbsent, stateDeadline)
	s.Equal("v1.1.0", s.detail(r.app).ResolvedRef)
	s.Equal(says, s.toolSays(r.home))
}

func (s *ExtensionsSuite) TestExtensions_WhatAnUpdateDropsStaysUntilTheUpdateSucceeds() {
	for name, says := range map[string]string{"nothing takes its command": nothing, "the new version takes its command": "app"} {
		s.Run(name, func() {
			r := s.replaced(toolManifest{says: says})

			s.Equal("failed", s.updateSaying(r, fail))
			s.checkKept(r)

			s.Equal("done", s.updateSaying(r, goOn))
			s.checkReplaced(r, says)
		})
	}
}

func (s *ExtensionsSuite) TestExtensions_AChangedSelectorReplacesTheLibrary() {
	newer := kit.NSFor("quiver-test/ext-library", "v2.*")
	r := s.replaced(toolManifest{needs: []string{newer}})
	s.release("ext-library", "v2.0.0", toolManifest{says: "newer"}.text())

	s.Equal("failed", s.updateSaying(r, fail))
	s.checkKept(r)
	s.env.WaitForState(s.T(), newer, domain.ArrowStateAbsent, stateDeadline)

	s.Equal("done", s.updateSaying(r, goOn))
	s.checkReplaced(r, "newer")
	s.Equal(string(domain.ArrowStateReady), s.detail(newer).State)
}

func (s *ExtensionsSuite) TestExtensions_WhatAnotherLibraryTookOverComesBackAfterAFailure() {
	r := s.appWithLibrary()
	added := s.publish("ext-added", toolManifest{says: "added"}.text())
	s.release("ext-app", "v1.1.0", toolManifest{
		needs: []string{added}, updateGate: r.gate,
		updateCheck: `test "$(` + s.tool(r.home) + `)" = added && `,
	}.text())

	for range 2 {
		s.Equal("failed", s.updateSaying(r, fail))
		s.checkKept(r)
		s.env.WaitForState(s.T(), added, domain.ArrowStateAbsent, stateDeadline)
	}

	s.Equal("done", s.updateSaying(r, goOn))
	s.checkReplaced(r, "added")
}

func (s *ExtensionsSuite) TestExtensions_ALibraryAnotherArrowStillMeansStays() {
	r := s.replaced(toolManifest{needs: []string{kit.NSFor("quiver-test/ext-library", "v2.*")}})
	s.release("ext-library", "v2.0.0", toolManifest{}.text())
	another := s.publish("ext-another", toolManifest{needs: []string{r.library}}.text())
	s.add(another)
	s.finish(another, "install")

	s.Equal("done", s.updateSaying(r, goOn))
	s.finish(s.other(), "install")

	s.Equal(string(domain.ArrowStateReady), s.detail(r.library).State)
	s.Equal("library", s.toolSays(r.home))
}

func (s *ExtensionsSuite) TestExtensions_ARowThatIsNotInstalledNeedsNothing() {
	r := s.replaced(toolManifest{})
	s.add(s.publish("ext-another", toolManifest{needs: []string{r.library}}.text()))

	s.Equal("done", s.updateSaying(r, goOn))

	s.checkReplaced(r, nothing)
}

func (s *ExtensionsSuite) other() (ns string) {
	ns = s.publish("ext-other", toolManifest{}.text())
	s.add(ns)
	return ns
}

func (s *ExtensionsSuite) crash(
	home string,
) {
	s.env.CloseCrashing()
	s.bootAt(home)
}

func (s *ExtensionsSuite) TestExtensions_CoreStopsWhileAnUpdateThatDropsSomethingRuns() {
	r := s.replaced(toolManifest{says: "app"})
	kit.Begin(s.T(), s.quiver, r.app, "update")
	s.env.WaitForState(s.T(), r.app, domain.ArrowStateUpdating, stateDeadline)
	s.Equal(nothing, s.toolSays(r.home))

	s.crash(r.home)
	s.finish(s.other(), "install")

	s.checkKept(r)
	s.Equal("done", s.updateSaying(r, goOn))
	s.checkReplaced(r, "app")
}

func (s *ExtensionsSuite) TestExtensions_CoreStopsBetweenTheMarkAndTheSteps() {
	r, gate := s.appWithLibrary(), s.gate()
	added := s.publish("ext-added", toolManifest{installGate: gate}.text())
	s.release("ext-app", "v1.1.0", toolManifest{says: "app", needs: []string{added}, updateGate: r.gate}.text())
	kit.Begin(s.T(), s.quiver, r.app, "update")
	s.env.WaitForState(s.T(), added, domain.ArrowStateInstalling, stateDeadline)

	s.crash(r.home)
	s.finish(s.other(), "install")

	s.checkKept(r)
}

func (s *ExtensionsSuite) TestExtensions_CoreStopsBeforeASuccessIsRecorded() {
	r := s.replaced(toolManifest{says: "app"})
	kit.Begin(s.T(), s.quiver, r.app, "update")
	s.env.WaitForState(s.T(), r.app, domain.ArrowStateUpdating, stateDeadline)

	s.Repos.Mutate(func() {
		s.answer(r.gate, goOn)
		s.env.WaitForState(s.T(), r.app, domain.ArrowStateReady, stateDeadline)
		s.Equal("v1.0.0", s.detail(r.app).ResolvedRef)
		s.env.CloseCrashing()
	})
	s.bootAt(r.home)

	s.checkReplaced(r, "app")
}

func (s *ExtensionsSuite) TestExtensions_CoreStopsBeforeWhatWasDroppedIsLetGo() {
	r, gate := s.replaced(toolManifest{says: "app"}), s.gate()
	busy := s.publish("ext-busy", toolManifest{installGate: gate}.text())
	s.add(busy)
	kit.Begin(s.T(), s.quiver, busy, "install")
	s.env.WaitForState(s.T(), busy, domain.ArrowStateInstalling, stateDeadline)
	s.Equal("done", s.updateSaying(r, goOn))
	s.Equal(string(domain.ArrowStateReady), s.detail(r.library).State)

	s.crash(r.home)

	s.checkReplaced(r, "app")
}
