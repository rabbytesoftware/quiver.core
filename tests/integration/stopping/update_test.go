//go:build integration

package stopping_test

import (
	"net/http"
	"os"
	"path/filepath"

	dto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const leavingServer = "quiver-test/leaving-upgrade"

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

func (s *StoppingSuite) TestUpdate_TheProgramIsGoneThenTheNewVersion() {
	next := s.release(leavingServer, kit.ReadFixture(s.T(), filepath.Join("leaving-server", "arrow.yaml")))
	sc := s.installed(kit.NSForGlob(leavingServer, "v*"))
	pid := sc.starts()
	asked := kit.Listen(s.T(), sc.gates, "asked")
	next()

	answered := sc.updates()
	asked.Said(s.T(), sc.client, sc.ns, patience)
	s.Equal([2]string{"v1", "stopping"}, sc.refAndState())
	s.True(sc.env.ProcessAlive(pid))
	s.Empty(answered)

	s.Require().NoError(os.WriteFile(filepath.Join(sc.gates, "leave"), nil, 0o600))
	s.Equal(http.StatusAccepted, <-answered)
	s.False(sc.env.ProcessAlive(pid))
	kit.WaitForDetail(s.T(), sc.client, sc.ns, "the new version", patience, func(
		detail dto.ArrowDetailDTO,
		_ int,
	) bool {
		return detail.ResolvedRef == "v2" && detail.State == "ready"
	})
}
