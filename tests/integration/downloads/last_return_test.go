//go:build integration

package downloads_test

import (
	"net/http"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

func (s *DownloadsSuite) lastReturns(
	env *kit.Env,
	ns string,
	ended func(
		last dto.ReturnDTO,
	) bool,
) []dto.ReturnDTO {
	client := env.TypedClient(s.T())
	row := kit.WaitForRuntime(s.T(), client, ns, "the end of the run", stateDeadline, func(
		row dto.ArrowRuntimeDTO,
	) bool {
		return row.LastReturn != nil && ended(*row.LastReturn)
	})
	detail, status := client.GetDetail(ns)
	s.Require().Equal(http.StatusOK, status)
	s.Require().NotNil(detail.LastReturn)
	return []dto.ReturnDTO{*row.LastReturn, *detail.LastReturn}
}

func (s *DownloadsSuite) TestLastReturn_OfAFailedInstall_NamesItsJobInAnswersAndFrames() {
	env := s.NewEnv()
	ns := s.addArrow(env, "failing", installing(runStep("exit 3")))
	frames, err := env.CLIClient(s.T()).SubscribeRuntime(s.T().Context(), ns)
	s.Require().NoError(err)

	jobID := kit.Begin(s.T(), env.CLIClient(s.T()), ns, "install")

	frame := <-frames
	for frame.LastReturn == nil {
		frame = <-frames
	}
	s.Equal(jobID, frame.LastReturn.JobID)
	for _, last := range s.lastReturns(env, ns, func(
		last dto.ReturnDTO,
	) bool {
		return last.Outcome == "failed"
	}) {
		s.Equal(jobID, last.JobID)
	}
}

func (s *DownloadsSuite) TestLastReturn_AnotherRunEndedAfterTheJob_NamesNoJob() {
	env := s.NewEnv()
	ns := s.addArrow(env, "followed", installing(runStep("echo installed"))+"      execute:\n"+runStep("echo ran"))
	jobID := kit.Begin(s.T(), env.CLIClient(s.T()), ns, "install")
	s.Require().Equal("done", kit.WaitForJob(s.T(), env.CLIClient(s.T()), jobID, kit.Finished).Stage)
	for _, last := range s.lastReturns(env, ns, isOf(domain.MethodInstall)) {
		s.Equal(jobID, last.JobID)
	}

	s.Require().Equal(http.StatusAccepted, env.TypedClient(s.T()).Execute(ns, "execute", nil))

	for _, last := range s.lastReturns(env, ns, isOf(domain.MethodExecute)) {
		s.Empty(last.JobID)
	}
}

func isOf(
	method string,
) func(
	last dto.ReturnDTO,
) bool {
	return func(
		last dto.ReturnDTO,
	) bool {
		return last.Method == method
	}
}
