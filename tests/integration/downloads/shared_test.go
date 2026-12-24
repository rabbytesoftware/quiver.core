//go:build integration

package downloads_test

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

func (s *DownloadsSuite) TestShared_WhatAnotherJobIsInstalling_IsWaitedForAndFetchedOnce() {
	files := kit.NewFileServer(s.T())
	app := contentOf("app")
	heldURL, release := files.ServeHalf("held", contentOf("held"))
	env := s.NewEnv()
	quiver := env.CLIClient(s.T())
	library := s.addArrow(env, "library", installing(
		fetchStep(files.Serve("library.bin", contentOf("library")), "library.bin"),
		runStep(`curl -sf -o held "`+heldURL+`"`),
	))
	appNS := s.addArrow(env, "app", dependingOn(library, fetchStep(files.Serve("app.bin", app), "app.bin")))
	first := kit.Begin(s.T(), quiver, library, "install")
	env.WaitForState(s.T(), library, domain.ArrowStateInstalling, stateDeadline)

	second := kit.Begin(s.T(), quiver, appNS, "install")
	waiting := kit.WaitForJob(s.T(), quiver, second, kit.InStage("installing"))

	s.Equal(int64(len(app)), waiting.Received, "only its own file is counted")
	release()
	s.Equal("done", kit.WaitForJob(s.T(), quiver, first, kit.Finished).Stage)
	job := kit.WaitForJob(s.T(), quiver, second, kit.Finished)
	s.Equal("done", job.Stage, "%+v", job.Failure)
	s.Equal([]string{""}, files.RangesAsked("library.bin"))
}

func (s *DownloadsSuite) TestShared_WhatAnotherJobStillHasToInstall_IsFetchedOnce() {
	files := kit.NewFileServer(s.T())
	app := contentOf("app")
	heldURL, release := files.ServeHalf("held", contentOf("held"))
	env := s.NewEnv()
	quiver := env.CLIClient(s.T())
	runtime := s.addArrow(env, "runtime", installing(runStep(`curl -sf -o held "`+heldURL+`"`)))
	library := s.addArrow(env, "library", dependingOn(runtime,
		fetchStep(files.Serve("library.bin", contentOf("library")), "library.bin")))
	suite := s.addArrow(env, "suite", dependingOn(library, runStep("echo installed")))
	appNS := s.addArrow(env, "app", dependingOn(library, fetchStep(files.Serve("app.bin", app), "app.bin")))
	first := kit.Begin(s.T(), quiver, suite, "install")
	env.WaitForState(s.T(), runtime, domain.ArrowStateInstalling, stateDeadline)

	second := kit.Begin(s.T(), quiver, appNS, "install")
	waiting := kit.WaitForJob(s.T(), quiver, second, kit.InStage("installing"))

	s.Equal(int64(len(app)), waiting.Received, "only its own file is counted")
	release()
	s.Equal("done", kit.WaitForJob(s.T(), quiver, first, kit.Finished).Stage)
	job := kit.WaitForJob(s.T(), quiver, second, kit.Finished)
	s.Equal("done", job.Stage, "%+v", job.Failure)
	s.Equal([]string{""}, files.RangesAsked("library.bin"))
}
