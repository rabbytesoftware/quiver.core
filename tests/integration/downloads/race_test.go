//go:build integration

package downloads_test

import (
	"context"
	"errors"
	"strconv"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const (
	raceRounds = 10
	moveRounds = 10
)

type order func(
	ctx context.Context,
	jobID string,
) error

func (s *DownloadsSuite) atTheEndOfADownload(
	env *kit.Env,
	files *kit.FileServer,
	name string,
	order order,
) (jobID string, refused error) {
	content := contentOf(name)
	url, release := files.ServeHalf(name, content)
	quiver := env.CLIClient(s.T())
	jobID = kit.Begin(s.T(), quiver, s.addArrow(env, name, installing(fetchStep(url, name))), "install")
	kit.WaitReceived(s.T(), quiver, jobID, int64(len(content)/2))
	var both sync.WaitGroup
	both.Go(release)
	both.Go(func() { refused = order(s.T().Context(), jobID) })
	both.Wait()
	return jobID, refused
}

func (s *DownloadsSuite) requireTooLate(
	err error,
) {
	refusal, ok := errors.AsType[*client.APIError](err)
	s.Require().True(ok, "%v", err)
	s.Contains([]string{"download_already_installing", "download_finished"}, refusal.Code)
}

func (s *DownloadsSuite) TestRace_APauseIsKeptOrRefused() {
	env, files := s.NewEnv(), kit.NewFileServer(s.T())
	quiver := env.CLIClient(s.T())
	for round := range raceRounds {
		name := "paused-" + strconv.Itoa(round)

		jobID, err := s.atTheEndOfADownload(env, files, name, quiver.PauseDownload)
		if err != nil {
			s.requireTooLate(err)
			s.Equal("done", kit.WaitForJob(s.T(), quiver, jobID, kit.Finished).Stage)
			continue
		}
		queue, err := quiver.Downloads(s.T().Context())
		s.Require().NoError(err)
		s.True(queue.Paused)
		s.Contains([]string{"queued", "downloading"}, stageOf(queue, jobID))
		s.Require().NoError(quiver.ResumeDownload(s.T().Context(), jobID))
		s.Equal("done", kit.WaitForJob(s.T(), quiver, jobID, kit.Finished).Stage)
	}
}

func (s *DownloadsSuite) TestRace_ACancelIsKeptOrRefused() {
	env, files := s.NewEnv(), kit.NewFileServer(s.T())
	quiver := env.CLIClient(s.T())
	for round := range raceRounds {
		name := "cancelled-" + strconv.Itoa(round)

		jobID, err := s.atTheEndOfADownload(env, files, name, quiver.CancelDownload)

		want := "cancelled"
		if err != nil {
			s.requireTooLate(err)
			want = "done"
		}
		s.Equal(want, kit.WaitForJob(s.T(), quiver, jobID, kit.Finished).Stage)
	}
}

func (s *DownloadsSuite) TestRace_TwoClientsMoveTheQueue() {
	env, files := s.NewEnv(), kit.NewFileServer(s.T())
	quiver := env.CLIClient(s.T())
	url, release := files.ServeHalf("front", contentOf("front"))
	jobs := []string{kit.Begin(s.T(), quiver, s.addArrow(env, "front", installing(fetchStep(url, "front"))), "install")}
	for place := range 4 {
		name := "behind-" + strconv.Itoa(place)
		manifest := installing(fetchStep(files.Serve(name, contentOf(name)), name))
		jobs = append(jobs, kit.Begin(s.T(), quiver, s.addArrow(env, name, manifest), "install"))
	}

	refusals := make(chan error, 2*moveRounds)
	var clients sync.WaitGroup
	for own := range 2 {
		moving := env.CLIClient(s.T())
		clients.Go(func() { s.moveAgainAndAgain(moving, jobs[1+own], own, refusals) })
	}
	clients.Wait()
	close(refusals)

	for err := range refusals {
		s.NoError(err)
	}
	queue, err := quiver.Downloads(s.T().Context())
	s.Require().NoError(err)
	order := []string{}
	for position, job := range queue.Jobs {
		s.Require().NotNil(job.Position)
		s.Equal(position, *job.Position)
		order = append(order, job.ID)
	}
	s.Equal(jobs[0], order[0], "nobody moved the front")
	s.ElementsMatch(jobs, order)
	release()
	for _, jobID := range jobs {
		s.Equal("done", kit.WaitForJob(s.T(), quiver, jobID, kit.Finished).Stage)
	}
}

func (s *DownloadsSuite) moveAgainAndAgain(
	moving *client.Client,
	jobID string,
	from int,
	refusals chan<- error,
) {
	for round := range moveRounds {
		refusals <- moving.MoveDownload(s.T().Context(), jobID, 1+(round+from)%4)
	}
}

func stageOf(
	queue download.QueueDTO,
	jobID string,
) string {
	for _, job := range queue.Jobs {
		if job.ID == jobID {
			return job.Stage
		}
	}
	return ""
}
