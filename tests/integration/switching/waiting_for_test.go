//go:build integration && (darwin || linux)

package switching_test

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

func isWaitingFor(
	ns string,
) func(
	job download.JobDTO,
) bool {
	return func(job download.JobDTO) bool { return job.WaitingFor == ns }
}

func (s *SwitchingSuite) toldWhileItCloses(
	o *openedApp,
) (waitedFor []string) {
	ctx, cancel := context.WithTimeout(s.T().Context(), patience)
	defer cancel()
	events, err := o.quiver.SubscribeDownloads(ctx)
	s.Require().NoError(err)
	told := s.jobOf(o, <-events)
	s.Require().NoError(o.app.Process.Kill())
	s.ErrorContains(o.app.Wait(), "killed")
	waitedFor = append(waitedFor, told.WaitingFor)
	for event := range events {
		told = s.jobOf(o, event)
		waitedFor = append(waitedFor, told.WaitingFor)
		if kit.Finished(told) {
			break
		}
	}
	s.Equal("done", told.Stage)
	return slices.Compact(waitedFor)
}

func (s *SwitchingSuite) jobOf(
	o *openedApp,
	event download.QueueEventDTO,
) download.JobDTO {
	at := slices.IndexFunc(event.Jobs, func(job download.JobDTO) bool { return job.ID == o.jobID })
	s.Require().GreaterOrEqual(at, 0)
	return event.Jobs[at]
}

func (s *SwitchingSuite) TestSwitch_WhileTheAppIsOpen_ItsJobSaysWhatItWaitsFor() {
	o := s.openedInTheSteps()
	queue, err := o.quiver.Downloads(s.T().Context())
	s.Require().NoError(err)
	s.Equal(o.stable, s.jobOf(o, download.QueueEventDTO{QueueDTO: queue}).WaitingFor)

	s.Equal([]string{o.stable, ""}, s.toldWhileItCloses(o))

	s.isSwitched(o)
}

func (s *SwitchingSuite) TestSwitch_WhileTheAppIsOpenAfterARestart_ItsJobSaysWhatItWaitsFor() {
	o := s.openedInTheSteps()
	o.env.CloseWithoutKilling()
	o.env = s.NewEnvWithHome(o.env.Home, kit.WithAppWatch(time.Hour))
	o.quiver = o.env.CLIClient(s.T())

	s.Equal([]string{o.stable, ""}, s.toldWhileItCloses(o))

	s.isSwitched(o)
}

func (s *SwitchingSuite) TestSwitch_TheAppIsClosedWhileCoreIsDown_ItsJobWaitsNoLonger() {
	o := s.openedInTheSteps()
	o.env.CloseWithoutKilling()
	s.Require().NoError(o.app.Process.Kill())
	s.ErrorContains(o.app.Wait(), "killed")

	o.env = s.NewEnvWithHome(o.env.Home, kit.WithAppWatch(time.Hour))
	o.quiver = o.env.CLIClient(s.T())

	s.isSwitched(o)
}

func (s *SwitchingSuite) TestSwitch_WhileTheAppIsOpenAfterARestart_ItCanBeStoppedAtOnce() {
	o := s.openedInTheSteps()
	o.env.CloseWithoutKilling()
	o.env = s.NewEnvWithHome(o.env.Home, kit.WithAppWatch(time.Hour))
	o.quiver = o.env.CLIClient(s.T())

	s.Require().Equal(http.StatusAccepted, o.env.TypedClient(s.T()).Stop(o.stable))

	s.ErrorContains(o.app.Wait(), "terminated")
	s.isSwitched(o)
}
