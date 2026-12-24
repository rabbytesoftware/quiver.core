//go:build integration

package switching_test

import (
	"net/http"

	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const deepTool = "quiver-test/deep-tool"

type dependencyFailure struct {
	name    string
	follows string
	begin   func(
		quiver *client.Client,
	) (jobID string)
}

func (s *SwitchingSuite) publishBroken(
	tools []string,
	broken string,
) {
	s.publishTools()
	s.publish(newTool, manifestOf("new tool", tools, method("install", installOf(newTool, broken))))
	s.publish(deepTool, manifestOf("deep tool", nil, method("install", installOf(deepTool, broken))))
	needing := manifestOf("world two", []string{toolOf(newTool)}, method("install", "echo two"), method("update", "echo two"))
	s.publish(appKey, manifestOf("world one", nil, method("install", "echo one"), method("update", "echo one")), needing)
}

func installOf(
	tool string,
	broken string,
) string {
	if tool == broken {
		return "exit 3"
	}
	return "echo installed"
}

func (s *SwitchingSuite) dependencyFailures() []dependencyFailure {
	stable, nightly := kit.NSFor(appKey, "stable"), kit.NSFor(appKey, "nightly")
	return []dependencyFailure{
		{name: "an install", follows: nightly, begin: func(quiver *client.Client) string {
			return kit.Begin(s.T(), quiver, nightly, "install")
		}},
		{name: "a switch", follows: stable, begin: func(quiver *client.Client) string {
			s.wait(quiver, kit.Begin(s.T(), quiver, stable, "install"), "done")
			return s.begin(quiver, stable, "nightly")
		}},
		{name: "an update", follows: stable, begin: func(quiver *client.Client) string {
			s.wait(quiver, kit.Begin(s.T(), quiver, stable, "install"), "done")
			storer, _ := s.Repos.Get(appKey)
			kit.AddTaggedCommitToRepo(s.T(), storer, "v1.1.0", []byte(manifestOf(
				"world three", []string{toolOf(newTool)}, method("install", "echo three"), method("update", "echo three"),
			)))
			return kit.Begin(s.T(), quiver, stable, "update")
		}},
	}
}

func (s *SwitchingSuite) TestADependencyThatFails_IsNamedByTheJob() {
	for _, tt := range s.dependencyFailures() {
		s.Run(tt.name, func() { s.requireNamed(tt, newTool, nil) })
	}
}

func (s *SwitchingSuite) TestADependencyOfADependencyThatFails_IsNamedByTheJob() {
	for _, tt := range s.dependencyFailures() {
		s.Run(tt.name, func() { s.requireNamed(tt, deepTool, []string{toolOf(deepTool)}) })
	}
}

func (s *SwitchingSuite) requireNamed(
	tt dependencyFailure,
	broken string,
	tools []string,
) {
	s.publishBroken(tools, broken)
	home := kit.ShortTempDir(s.T())
	env := s.NewEnvWithHome(home)
	quiver := env.CLIClient(s.T())
	s.Require().Equal(http.StatusCreated, env.TypedClient(s.T()).Add(tt.follows))
	jobID := tt.begin(quiver)

	failure := s.wait(quiver, jobID, "failed").Failure

	want := map[string]any{"namespaces": []any{toolOf(broken)}}
	s.Equal("dependency_failed", failure.Code)
	s.Equal(want, failure.Detail)
	env.Close()
	again := s.NewEnvWithHome(home)
	s.Equal(failure, s.wait(again.CLIClient(s.T()), jobID, "failed").Failure)
}
