//go:build integration

package stopping_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"syscall"

	dto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const leavingServer = "quiver-test/leaving-upgrade"

type heldRouter struct {
	*mocks.Netbridge
	closing chan struct{}
	answer  chan struct{}
	isOpen  atomic.Bool
}

func newHeldRouter() *heldRouter {
	return &heldRouter{Netbridge: &mocks.Netbridge{}, closing: make(chan struct{}, 1), answer: make(chan struct{})}
}

func (h *heldRouter) Expose(
	ctx context.Context,
	owner string,
	names []string,
) error {
	if h.isOpen.Swap(len(names) > 0) && len(names) == 0 {
		h.closing <- struct{}{}
		select {
		case <-ctx.Done():
		case <-h.answer:
		}
	}
	return h.Netbridge.Expose(ctx, owner, names)
}

func (s *StoppingSuite) pipes(
	names ...string,
) string {
	folder := s.T().TempDir()
	for _, name := range names {
		s.Require().NoError(syscall.Mkfifo(filepath.Join(folder, name), 0o600))
	}
	return folder
}

func (s *StoppingSuite) release(
	key string,
	manifest []byte,
) (next func()) {
	repo := kit.BuildTaggedRepo(s.T(), "v1", manifest)
	s.Repos.Set(key, repo)
	s.T().Cleanup(func() { s.Repos.Delete(key) })
	return func() {
		s.Repos.Mutate(func() {
			kit.AddTaggedCommitToRepo(s.T(), repo, "v2", append(manifest, '\n'))
		})
	}
}

func (sc *scene) updates() <-chan int {
	answered := make(chan int, 1)
	go func() { answered <- sc.client.Execute(sc.ns, domain.MethodUpdate, nil) }()
	return answered
}

func (sc *scene) refAndState() [2]string {
	detail, status := sc.client.GetDetail(sc.ns)
	sc.s.Require().Equal(http.StatusOK, status)
	return [2]string{detail.ResolvedRef, detail.State}
}

func (sc *scene) openPorts(
	router *heldRouter,
) int {
	ports, err := router.Ports(sc.s.T().Context(), sc.ns)
	sc.s.Require().NoError(err)
	open := 0
	for _, port := range ports {
		if port.Open {
			open++
		}
	}
	return open
}

func (s *StoppingSuite) TestUpdate_TheProgramIsGoneThenThePortsThenTheNewVersion() {
	next := s.release(leavingServer, kit.ReadFixture(s.T(), filepath.Join("leaving-server", "arrow.yaml")))
	router := newHeldRouter()
	sc := s.installed(kit.NSForGlob(leavingServer, "v*"), kit.WithNetbridge(router))
	gates := s.pipes("asked", "leave")
	pid := sc.startsWith(map[string]string{"GATES": gates})
	next()

	answered := sc.updates()
	_, err := os.ReadFile(filepath.Join(gates, "asked"))
	s.Require().NoError(err)
	s.Equal([2]string{"v1", "stopping"}, sc.refAndState())
	s.Equal(1, sc.openPorts(router))
	s.True(sc.env.ProcessAlive(pid))

	s.Require().NoError(os.WriteFile(filepath.Join(gates, "leave"), nil, 0o600))
	<-router.closing
	s.False(sc.env.ProcessAlive(pid))
	s.Equal([2]string{"v1", "outdated"}, sc.refAndState())
	s.Empty(answered)

	close(router.answer)
	s.Equal(http.StatusAccepted, <-answered)
	kit.WaitForDetail(s.T(), sc.client, sc.ns, "the new version", patience, func(
		detail dto.ArrowDetailDTO,
		_ int,
	) bool {
		return detail.ResolvedRef == "v2" && detail.State == "ready"
	})
}
