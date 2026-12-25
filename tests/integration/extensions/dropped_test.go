//go:build integration

package extensions_test

import (
	"bytes"
	"net/http"
	"path/filepath"
	"syscall"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

func updatingWhile(
	manifest []byte,
	gate string,
) []byte {
	const uninstall = "      uninstall:"
	update := "      update:\n        - {type: run, title: update, command: \"cat " + gate + "\", timeout: 3600s}\n"
	return bytes.Replace(manifest, []byte(uninstall), []byte(update+uninstall), 1)
}

func (s *ExtensionsSuite) holdUpdateOf(
	key string,
	ns string,
) {
	gate := filepath.Join(s.T().TempDir(), key)
	s.Require().NoError(syscall.Mkfifo(gate, 0o600))
	s.release(key, "v1.1.0", updatingWhile(libraryOffering("v1.1.0", "mark"), gate))
	kit.Begin(s.T(), s.quiver, ns, "update")
	s.env.WaitForState(s.T(), ns, domain.ArrowStateUpdating, stateDeadline)
}

func (s *ExtensionsSuite) TestExtensions_WhatAnUpdateDroppedWhileItWasBusyGoesAtTheNextStart() {
	home := s.T().TempDir()
	dropped := s.publish("ext-library", libraryOffering("v1.0.0", "mark"))
	needed := s.publish("ext-tools", libraryOffering("v1.0.0", "mark"))
	wanted := s.publish("ext-wanted", libraryOffering("v1.0.0", "mark"))
	app := s.publish("ext-app", using(dropped+`", "`+needed+`", "`+wanted))
	another := s.publish("ext-another", using(needed))
	other := s.publish("ext-other", libraryOffering("v1.0.0", "mark"))
	s.bootAt(home)
	s.add(app)
	s.finish(app, "install")
	s.holdUpdateOf("ext-library", dropped)
	s.holdUpdateOf("ext-tools", needed)
	s.holdUpdateOf("ext-wanted", wanted)
	s.release("ext-app", "v1.1.0", libraryOffering("v1.1.0", "mark"))
	s.finish(app, "update")
	s.add(another)
	s.finish(another, "install")
	s.add(wanted)
	s.Equal(string(domain.ArrowStateUpdating), s.detail(dropped).State)

	s.env.CloseCrashing()
	s.bootAt(home)

	s.env.WaitForState(s.T(), dropped, domain.ArrowStateAbsent, stateDeadline)
	s.add(other)
	s.finish(other, "install")
	for _, kept := range []string{needed, wanted} {
		s.Equal("v1.0.0", s.detail(kept).ResolvedRef)
		s.NotContains(s.env.StateHistory(kept), string(domain.ArrowStateUninstalling))
		s.NotEqual(string(domain.ArrowStateAbsent), s.detail(kept).State)
	}
}

func failing(
	manifest []byte,
) []byte {
	return bytes.Replace(manifest, []byte("echo installed"), []byte("exit 1"), 1)
}

func running(
	manifest []byte,
) []byte {
	const uninstall = "      uninstall:"
	execute := "      execute:\n        - {type: run, title: serve, command: \"sleep 3600\"}\n"
	return bytes.Replace(manifest, []byte(uninstall), []byte(execute+uninstall), 1)
}

func (s *ExtensionsSuite) leaveBehind(
	needs string,
) {
	former := s.publish("ext-former", failing(using(needs)))
	s.add(former)
	job := kit.WaitForJob(s.T(), s.quiver, kit.Begin(s.T(), s.quiver, former, "install"), kit.Finished)
	s.Require().Equal("failed", job.Stage)
	s.Require().Equal(http.StatusOK, s.typed.Remove(former))
}

func (s *ExtensionsSuite) TestExtensions_WhatNoUpdateDroppedStaysAsItIsAtAStart() {
	home := s.T().TempDir()
	idle := s.publish("ext-idle", libraryOffering("v1.0.0", "mark"))
	busy := s.publish("ext-busy", running(libraryOffering("v1.0.0", "mark")))
	dropped := s.publish("ext-library", libraryOffering("v1.0.0", "mark"))
	app := s.publish("ext-app", using(dropped))
	other := s.publish("ext-other", libraryOffering("v1.0.0", "mark"))
	s.bootAt(home)
	s.leaveBehind(idle + `", "` + busy)
	s.Equal(http.StatusAccepted, s.typed.Execute(busy, "execute", nil))
	s.env.WaitForState(s.T(), busy, domain.ArrowStateRunning, stateDeadline)
	s.add(app)
	s.finish(app, "install")
	s.holdUpdateOf("ext-library", dropped)
	s.release("ext-app", "v1.1.0", libraryOffering("v1.1.0", "mark"))
	s.finish(app, "update")

	s.env.CloseCrashing()
	s.bootAt(home)

	s.env.WaitForState(s.T(), dropped, domain.ArrowStateAbsent, stateDeadline)
	s.add(other)
	s.finish(other, "install")
	s.Equal(string(domain.ArrowStateReady), s.detail(idle).State)
	s.Equal(string(domain.ArrowStateRunning), s.detail(busy).State)
	s.Empty(s.env.StateHistory(idle))
	s.NotContains(s.env.StateHistory(busy), string(domain.ArrowStateStopping))
}
