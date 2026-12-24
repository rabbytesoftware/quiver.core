//go:build integration

package downloads_test

import (
	"context"
	"net/http"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
	"github.com/rabbytesoftware/quiver.core/internal/cli/lifecycle"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const quitStep = `        - type: signal
          title: Quit
          signal: graceful
          timeout: 60s
          exit_on_failure: true
`

type updated struct {
	s      *DownloadsSuite
	ns     string
	home   string
	daemon *kit.Daemon
	app    int
	jobID  string
}

func (s *DownloadsSuite) updatesWhileItRuns(
	before string,
	after string,
) *updated {
	u := &updated{s: s, ns: kit.NSFor("quiver-test/cut", "v1"), home: s.T().TempDir()}
	u.daemon = kit.StartDaemon(s.T(), u.home, s.manifestFolder(map[string]string{"cut": before}))
	s.Require().NoError(u.daemon.AddArrow(s.T().Context(), u.ns))
	kit.WaitForJob(s.T(), u.daemon.Client, kit.Begin(s.T(), u.daemon.Client, u.ns, "install"), kit.Finished)
	u.daemon.Kill()

	u.daemon = kit.StartDaemon(s.T(), u.home, s.manifestFolder(map[string]string{"cut": after}))
	_, _, err := u.daemon.ExecuteMethod(s.T().Context(), u.ns, "execute", nil)
	s.Require().NoError(err)
	u.app = u.pidOf(u.daemon.Client, "execute")
	u.jobID = kit.Begin(s.T(), u.daemon.Client, u.ns, "update")
	return u
}

func (u *updated) pidOf(
	connected *client.Client,
	method string,
) int {
	t := u.s.T()
	ctx, cancel := context.WithTimeout(t.Context(), stateDeadline)
	defer cancel()
	events, err := connected.SubscribeRuntime(ctx, u.ns)
	u.s.Require().NoError(err)
	runtime, err := connected.GetRuntime(ctx, u.ns)
	u.s.Require().NoError(err)
	open := true
	for open && pidIn(runtime, method) == 0 {
		runtime, open = <-events
	}
	pid := pidIn(runtime, method)
	u.s.Require().NotZero(pid, "the program of %s never ran", method)
	t.Cleanup(func() { kit.KillGroup(pid) })
	return pid
}

func pidIn(
	runtime dto.ArrowRuntimeDTO,
	method string,
) int {
	run := lifecycle.RunOf(runtime, method)
	if run == nil {
		return 0
	}
	return run.PID
}

func (u *updated) killed() (*kit.Env, *kit.TypedClient) {
	u.daemon.Kill()
	env := kit.BuildEnv(u.s.T(), u.s.Repos, u.s.CollectionRepos, u.home)
	return env, env.TypedClient(u.s.T())
}

func (u *updated) requireInterrupted(
	env *kit.Env,
	state domain.ArrowState,
) {
	job := kit.WaitForJob(u.s.T(), env.CLIClient(u.s.T()), u.jobID, kit.Finished)
	u.s.Require().NotNil(job.Failure)
	u.s.Equal("interrupted", job.Failure.Code)
	detail, status := env.TypedClient(u.s.T()).GetDetail(u.ns)
	u.s.Equal(http.StatusOK, status)
	u.s.Equal([]string{"before", string(state)}, []string{detail.Name, detail.State})
}

func (s *DownloadsSuite) TestKilled_WhileTheAppIsStoppedForItsUpdate_NothingWasStaged() {
	files := kit.NewFileServer(s.T())
	saving, release := files.ServeHalf("saving", contentOf("saving"))
	stop := "      stop:\n" + runStep(`curl -sf -o saved "`+saving+`"`) + quitStep
	u := s.updatesWhileItRuns(
		versioned("before", files.Serve("before", nil), runStep("echo updated"))+stop,
		versioned("after", files.Serve("after", nil), runStep(`curl -sf -o new "`+files.Serve("new", nil)+`"`)),
	)
	u.pidOf(u.daemon.Client, "stop")

	env, connected := u.killed()

	u.requireInterrupted(env, domain.ArrowStateRunning)
	s.Equal(u.app, u.pidOf(env.CLIClient(s.T()), "execute"), "the program is followed again")
	s.Empty(files.RangesAsked("new"))
	release()
	s.Require().Equal(http.StatusAccepted, connected.Stop(u.ns))
	env.WaitForState(s.T(), u.ns, domain.ArrowStateOutdated, stateDeadline)
	s.False(env.ProcessAlive(u.app))
}

func (s *DownloadsSuite) TestKilled_DuringTheStepsOfAnUpdate_TheOldVersionWorks() {
	files := kit.NewFileServer(s.T())
	held, release := files.ServeHalf("held", contentOf("held"))
	defer release()
	u := s.updatesWhileItRuns(
		versioned("before", files.Serve("before", nil), runStep("echo updated")),
		versioned("after", files.Serve("after", nil), runStep(`curl -sf -o held "`+held+`"`)),
	)
	step := u.pidOf(u.daemon.Client, "update")

	env, connected := u.killed()

	u.requireInterrupted(env, domain.ArrowStateOutdated)
	s.False(env.ProcessAlive(step), "the job is concluded only after its step")
	s.False(env.ProcessAlive(u.app))
	s.Require().Equal(http.StatusAccepted, connected.Execute(u.ns, "execute", nil))
	env.WaitForState(s.T(), u.ns, domain.ArrowStateRunning, stateDeadline)
	s.Require().Equal(http.StatusAccepted, connected.Stop(u.ns))
	env.WaitForState(s.T(), u.ns, domain.ArrowStateOutdated, stateDeadline)
	s.Require().Equal(http.StatusAccepted, connected.Uninstall(u.ns, nil))
	env.WaitForState(s.T(), u.ns, domain.ArrowStateAbsent, stateDeadline)
	s.Len(files.RangesAsked("before"), 1, "the steps of the installed version take it away")
	s.Empty(files.RangesAsked("after"))
}
