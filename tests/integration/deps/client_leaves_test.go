//go:build integration

package deps_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	dto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const installLimit = 120 * time.Second

func (s *DepsSuite) heldDependencyOf(
	key string,
) (held kit.HeldStep, dependency, arrow string) {
	const tool = "quiver-test/tool-a@v1"
	held, slowKey := kit.NewHeldStep(s.T()), key+"-dep"
	slow := held.In(kit.ReadFixture(s.T(), "tool-a-slow/arrow.yaml"))
	manifest := strings.ReplaceAll(string(kit.ReadFixture(s.T(), "composed-c/arrow.yaml")), tool, slowKey+"@v1")
	s.Repos.Set(slowKey, kit.BuildUpgradeRepo(s.T(), slow))
	s.Repos.Set(key, kit.BuildUpgradeRepo(s.T(), []byte(manifest)))
	s.T().Cleanup(func() {
		s.Repos.Delete(key)
		s.Repos.Delete(slowKey)
	})
	return held, kit.NSFor(slowKey, "v1"), kit.NSFor(key, "v1")
}

type installAnswer struct {
	status int
	err    error
}

func (s *DepsSuite) installFrom(
	client context.Context,
	env *kit.Env,
	ns string,
) <-chan installAnswer {
	request, err := http.NewRequestWithContext(client, http.MethodPost, env.URL+"/v0/runtime/"+url.PathEscape(ns)+"/install", nil)
	s.Require().NoError(err)
	answers := make(chan installAnswer, 1)
	go func() {
		response, err := env.HTTPClient(installLimit).Do(request)
		if err != nil {
			answers <- installAnswer{err: err}
			return
		}
		answers <- installAnswer{status: response.StatusCode, err: response.Body.Close()}
	}()
	return answers
}

func (s *DepsSuite) TestInstall_ItsClientLeaves_TheArrowIsInstalledAnyway() {
	env := s.NewEnv()
	held, _, ns := s.heldDependencyOf("quiver-test/client-leaves")
	s.Equal(http.StatusCreated, env.TypedClient(s.T()).Add(ns))
	client, leave := context.WithCancel(context.Background())
	defer leave()
	answers := s.installFrom(client, env, ns)
	held.WaitBegun(s.T())

	leave()
	s.Require().ErrorIs((<-answers).err, context.Canceled)
	held.LetGo(s.T())

	env.WaitForState(s.T(), ns, domain.ArrowStateReady, installLimit)
}

func (s *DepsSuite) TestInstall_ItsDependencyHangs_EndsWithTheProgramAndNotBefore() {
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	held, dependency, ns := s.heldDependencyOf("quiver-test/dependency-hangs")
	s.Equal(http.StatusCreated, tc.Add(ns))
	answers := s.installFrom(context.Background(), env, ns)
	held.WaitBegun(s.T())

	s.Equal(http.StatusUnprocessableEntity, tc.Stop(dependency))
	s.Equal(http.StatusUnprocessableEntity, tc.Uninstall(dependency, nil))
	s.Equal(http.StatusUnprocessableEntity, tc.Remove(dependency))
	s.Empty(answers)

	hanging := kit.WaitForDetail(s.T(), tc, dependency, "it has its program", installLimit, func(
		d dto.ArrowDetailDTO,
		_ int,
	) bool {
		return d.ActiveRun != nil && d.ActiveRun.PID > 0
	})
	env.KillDetachedProcess(s.T(), hanging.ActiveRun.PID)

	answer := <-answers
	s.Require().NoError(answer.err)
	s.Equal(http.StatusInternalServerError, answer.status)
	env.WaitForState(s.T(), dependency, domain.ArrowStateAbsent, installLimit)
	s.NotContains(env.StateHistory(ns), string(domain.ArrowStateInstalling))
}
