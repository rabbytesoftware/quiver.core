//go:build integration

package downloads_test

import (
	"net/http"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const stateDeadline = 120 * time.Second

func (s *DownloadsSuite) waitMeasured(
	env *kit.Env,
	ns string,
	bytes int,
	files int,
) {
	kit.WaitForDetail(s.T(), env.TypedClient(s.T()), ns, "what its folder takes", stateDeadline,
		func(detail dto.ArrowDetailDTO, _ int) bool {
			return detail.Usage != nil && detail.Usage.Bytes == int64(bytes) && detail.Usage.Files == files
		})
}

func (s *DownloadsSuite) TestUpdate_TheAppRunsWhileItsUpdateDownloads() {
	files := kit.NewFileServer(s.T())
	content := contentOf("update")
	url, release := files.ServeHalf("update.bin", content)
	env := s.NewEnv()
	quiver := env.CLIClient(s.T())
	ns := s.addArrow(env, "running", updating(fetchStep(url, "update.bin")))
	installed := kit.Begin(s.T(), quiver, ns, "install")
	s.Require().Equal("done", kit.WaitForJob(s.T(), quiver, installed, kit.Finished).Stage)
	s.waitMeasured(env, ns, 0, 0)
	s.Require().Equal(http.StatusAccepted, env.TypedClient(s.T()).Execute(ns, "execute", nil))
	env.WaitForState(s.T(), ns, domain.ArrowStateRunning, stateDeadline)
	storer, _ := s.Repos.Get("quiver-test/running")
	s.Repos.Mutate(func() { kit.MoveTagToNewCommit(s.T(), storer, "v1") })

	jobID := kit.Begin(s.T(), quiver, ns, "update")
	kit.WaitReceived(s.T(), quiver, jobID, int64(len(content)/2))

	runtime, err := quiver.GetRuntime(s.T().Context(), ns)
	s.Require().NoError(err)
	s.Equal(string(domain.ArrowStateRunning), runtime.State)
	release()
	job := kit.WaitForJob(s.T(), quiver, jobID, kit.Finished)
	s.Equal("done", job.Stage, "%+v", job.Failure)
	updated, _ := s.installedFile(env.Home, "update.bin")
	s.Equal(kit.DigestOf(content), kit.DigestOf(updated))
	s.waitMeasured(env, ns, len(content), 1)
}

func (s *DownloadsSuite) TestUpdate_AGitHostThatStopsAnswering_FailsNoDownloadedUpdate() {
	files, host := kit.NewFileServer(s.T()), &quietHost{}
	content := contentOf("quiet")
	url, release := files.ServeHalf("quiet.bin", content)
	env := s.NewEnv(kit.WithManifoldWrapper(host.wrap))
	quiver := env.CLIClient(s.T())
	ns := s.addArrow(env, "quiet", updating(fetchStep(url, "quiet.bin")))
	installed := kit.Begin(s.T(), quiver, ns, "install")
	s.Require().Equal("done", kit.WaitForJob(s.T(), quiver, installed, kit.Finished).Stage)
	storer, _ := s.Repos.Get("quiver-test/quiet")
	s.Repos.Mutate(func() { kit.MoveTagToNewCommit(s.T(), storer, "v1") })
	jobID := kit.Begin(s.T(), quiver, ns, "update")
	kit.WaitReceived(s.T(), quiver, jobID, int64(len(content)/2))

	host.quiet.Store(true)
	release()

	job := kit.WaitForJob(s.T(), quiver, jobID, kit.Finished)
	s.Equal("done", job.Stage, "%+v", job.Failure)
	detail, status := env.TypedClient(s.T()).GetDetail(ns)
	s.Equal(http.StatusOK, status)
	s.Nil(detail.Available)
	s.False(detail.Outdated)
}
