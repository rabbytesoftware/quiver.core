//go:build integration

package extensions_test

import (
	"bytes"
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
	app := s.publish("ext-app", using(dropped+`", "`+needed))
	another := s.publish("ext-another", using(needed))
	other := s.publish("ext-other", libraryOffering("v1.0.0", "mark"))
	s.bootAt(home)
	s.add(app)
	s.finish(app, "install")
	s.holdUpdateOf("ext-library", dropped)
	s.holdUpdateOf("ext-tools", needed)
	s.release("ext-app", "v1.1.0", libraryOffering("v1.1.0", "mark"))
	s.finish(app, "update")
	s.add(another)
	s.Equal(string(domain.ArrowStateUpdating), s.detail(dropped).State)

	s.env.CloseCrashing()
	s.bootAt(home)

	s.env.WaitForState(s.T(), dropped, domain.ArrowStateAbsent, stateDeadline)
	s.add(other)
	s.finish(other, "install")
	s.Equal("v1.0.0", s.detail(needed).ResolvedRef)
	s.NotContains(s.env.StateHistory(needed), string(domain.ArrowStateUninstalling))
	s.NotEqual(string(domain.ArrowStateAbsent), s.detail(needed).State)
}
