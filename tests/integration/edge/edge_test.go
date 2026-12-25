//go:build integration

package edge_test

import (
	"net/http"
	"path"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

func TestMain(m *testing.M) { kit.Main(m) }

type EdgeSuite struct{ kit.IntegrationSuite }

func TestEdgeIntegration(t *testing.T) {
	suite.Run(t, new(EdgeSuite))
}

func (s *EdgeSuite) TestEdge_WhileInstalling() {
	testCases := []struct {
		name string
		ask  func(
			c *kit.Client,
			ns string,
		) *http.Response
	}{
		{name: "a start is refused", ask: start},
		{name: "a removal is refused", ask: remove},
	}
	for _, tc := range testCases {
		s.Run(tc.name, func() {
			held, env := kit.NewHeldStep(s.T()), s.NewEnv()
			ns := kit.NSFor("quiver-test/tool-a-slow", "v1")
			client := env.TypedClient(s.T())
			s.Equal(http.StatusCreated, client.Add(ns))
			s.Equal(http.StatusAccepted, client.Install(ns, held.Vars()))
			held.WaitBegun(s.T())

			answer := tc.ask(env.Client(s.T()), ns)

			s.NoError(answer.Body.Close())
			s.GreaterOrEqual(answer.StatusCode, http.StatusBadRequest)
			s.Less(answer.StatusCode, http.StatusInternalServerError)
			held.LetGo(s.T())
			env.WaitForState(s.T(), ns, domain.ArrowStateReady, 120*time.Second)
		})
	}
}

func (s *EdgeSuite) TestEdge_InstallingAgainWhileInstalling_AnswersTheSameJob() {
	held, env := kit.NewHeldStep(s.T()), s.NewEnv()
	ns := kit.NSFor("quiver-test/tool-a-slow", "v1")
	client, asking := env.TypedClient(s.T()), env.CLIClient(s.T())
	s.Equal(http.StatusCreated, client.Add(ns))
	s.Equal(http.StatusAccepted, client.Install(ns, held.Vars()))
	held.WaitBegun(s.T())

	jobs := []string{kit.Begin(s.T(), asking, ns, "install"), kit.Begin(s.T(), asking, ns, "install")}

	s.Equal(jobs[0], jobs[1])
	held.LetGo(s.T())
	s.Equal("done", kit.WaitForJob(s.T(), asking, jobs[0], kit.Finished).Stage)
}

func start(
	c *kit.Client,
	ns string,
) *http.Response {
	return c.Execute(ns, "execute", nil)
}

func remove(
	c *kit.Client,
	ns string,
) *http.Response {
	return c.Remove(ns)
}

func (s *EdgeSuite) TestEdge_MalformedYAML() {
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	ns := kit.NSFor("quiver-test/malformed", "v1")

	content := kit.ReadFixture(s.T(), "malformed/arrow.yaml")
	status := tc.Seed(ns, content)
	s.GreaterOrEqual(status, 400, "malformed YAML seed must fail with 4xx")
	s.Less(status, 500, "malformed YAML seed must not be a server error")

	// GetDetail resolves live for an uncatalogued namespace, same as
	// manifest/readme — the repository is real, but its manifest is invalid,
	// which is a 422 (matching Seed above), not a 404.
	_, getStatus := tc.GetDetail(ns)
	s.Equal(http.StatusUnprocessableEntity, getStatus)
}

func (s *EdgeSuite) TestEdge_RulesetViolation() {
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	ns := kit.NSFor("quiver-test/invalid-ruleset", "v1")

	content := kit.ReadFixture(s.T(), "invalid-ruleset/arrow.yaml")
	result, status := tc.Validate(ns, content)

	s.Equal(http.StatusUnprocessableEntity, status)
	s.False(result.Valid, "response data.valid must be false for ruleset violation")
	s.NotEmpty(result.Errors, "response data.errors must contain at least one error")
}

func (s *EdgeSuite) TestEdge_NoTargetForCurrentOS() {
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	c := env.Client(s.T())
	ns := kit.NSFor("quiver-test/no-current-os", "v1")

	s.Equal(http.StatusCreated, tc.Add(ns))

	resp := c.Install(ns, nil)
	defer resp.Body.Close()
	s.GreaterOrEqual(resp.StatusCode, 400, "install with no target for current OS must fail")
}

func (s *EdgeSuite) TestEdge_ListSaysWhichArrowsCanBeStartedHere() {
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	want := map[string]bool{
		"tool-a":                  true,
		"tool-with-custom-method": false,
		"no-current-os":           false,
	}
	for fixture := range want {
		s.Require().Equal(http.StatusCreated, tc.Add(kit.NSFor("quiver-test/"+fixture, "v1")))
	}

	items := kit.WaitForList(
		s.T(), tc, "every added arrow to reach the catalog list", 120*time.Second,
		func(items []dto.ArrowListItemDTO, status int) bool {
			return status == http.StatusOK && len(items) == len(want)
		},
	)

	got := map[string]bool{}
	for _, item := range items {
		got[path.Base(item.Namespace)] = item.Startable
		s.Require().Len(item.Versions, 1)
		s.Equal(item.Startable, item.Versions[0].Startable)
	}
	s.Equal(want, got)
}

func (s *EdgeSuite) TestEdge_MissingVariablesAllowedCurrently() {
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	ns := kit.NSFor("quiver-test/missing-vars", "v1")

	s.Equal(http.StatusCreated, tc.Add(ns))

	// Production does not validate required variables at request time.
	// Install is accepted (202) and runs with variable unset.
	// TODO: enforce required variable validation to return 4xx here.
	status := tc.Install(ns, nil)
	s.Less(status, 500, "install must not cause a server error")
}

func (s *EdgeSuite) TestEdge_VariableDefaultApplied() {
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	ns := kit.NSFor("quiver-test/tool-with-default-var", "v1")

	s.Equal(http.StatusCreated, tc.Add(ns))
	s.Equal(http.StatusAccepted, tc.Install(ns, nil))
	env.WaitForState(s.T(), ns, domain.ArrowStateReady, 120*time.Second)
}

func (s *EdgeSuite) TestEdge_ValidateValidManifest() {
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	ns := kit.NSFor("quiver-test/tool-a", "v1")

	content := kit.ReadFixture(s.T(), "tool-a/arrow.yaml")
	result, status := tc.Validate(ns, content)

	s.Equal(http.StatusOK, status)
	s.True(result.Valid, "valid manifest must have data.valid = true")
	s.NotEmpty(result.SupportedPlatforms, "valid manifest must list supported_platforms")
	s.Empty(result.Errors, "valid manifest must have no errors")
}

func (s *EdgeSuite) TestEdge_OSSpecificTargetSelected() {
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	ns := kit.NSFor("quiver-test/tool-os-specific", "v1")

	s.Equal(http.StatusCreated, tc.Add(ns))
	s.Equal(http.StatusAccepted, tc.Install(ns, nil))
	env.WaitForState(s.T(), ns, domain.ArrowStateReady, 120*time.Second)

	detail := kit.WaitForLastReturn(s.T(), tc, ns, 1, 120*time.Second)
	s.Require().NotNil(detail.LastReturn, "LastReturn must be set after install")
	s.Require().NotEmpty(detail.LastReturn.Steps, "install must have steps")

	var expectedTitle string
	switch runtime.GOOS {
	case "darwin":
		expectedTitle = "Install (macOS)"
	case "linux":
		expectedTitle = "Install (Linux)"
	default:
		s.T().Skipf("tool-os-specific has no target for GOOS=%s", runtime.GOOS)
	}
	// Steps[0] is the synthetic "Resolve dependencies" step; user steps start at [1].
	s.Require().Greater(len(detail.LastReturn.Steps), 1, "must have user steps beyond dep-resolve")
	s.Equal(expectedTitle, detail.LastReturn.Steps[1].Title,
		"step title must match current OS target")
}

func (s *EdgeSuite) TestEdge_CustomMethodExecutes() {
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	ns := kit.NSFor("quiver-test/tool-with-custom-method", "v1")

	s.Equal(http.StatusCreated, tc.Add(ns))
	s.Equal(http.StatusAccepted, tc.Install(ns, nil))
	env.WaitForState(s.T(), ns, domain.ArrowStateReady, 120*time.Second)

	s.Equal(http.StatusAccepted, tc.Execute(ns, "greet", nil))
	env.WaitForState(s.T(), ns, domain.ArrowStateReady, 120*time.Second)
}

func (s *EdgeSuite) TestEdge_TagsInDetail() {
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	ns := kit.NSFor("quiver-test/tool-with-tags", "v1")

	s.Equal(http.StatusCreated, tc.Add(ns))
	env.WaitForArrow(s.T(), ns, 120*time.Second)

	detail, status := tc.GetDetail(ns)
	s.Equal(http.StatusOK, status)
	s.Contains(detail.Tags, "integration-tag-a")
	s.Contains(detail.Tags, "integration-tag-b")
}

// Seeding an identity again with different bytes replaces its manifest
// everywhere it is read: the cached manifest and the catalog row.
func (s *EdgeSuite) TestEdge_ReseedReplacesTheManifest() {
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	ns := kit.NSFor("quiver-test/reseeded", "v1")

	s.Equal(http.StatusCreated, tc.Seed(ns, kit.BuildMinimalYAML("first-seed")))
	env.WaitForArrow(s.T(), ns, 120*time.Second)
	s.Equal(http.StatusCreated, tc.Seed(ns, kit.BuildMinimalYAML("second-seed")))

	manifest, status := tc.GetManifest(ns)
	s.Equal(http.StatusOK, status)
	s.Equal("second-seed", manifest.Name)

	detail, status := tc.GetDetail(ns)
	s.Equal(http.StatusOK, status)
	s.Equal("second-seed", detail.Name)
}

func (s *EdgeSuite) TestEdge_FetchStep() {
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	ns := kit.NSFor("quiver-test/tool-with-fetch", "v1")

	fetchURL := kit.ServeFetch(s.T(), []byte("binary-content"))
	content := kit.RenderFixture(s.T(), "tool-with-fetch/arrow.yaml", map[string]string{
		"FETCH_URL": fetchURL,
	})
	s.Equal(http.StatusCreated, tc.Seed(ns, content))
	env.WaitForArrow(s.T(), ns, 120*time.Second)

	s.Equal(http.StatusAccepted, tc.Install(ns, nil))
	env.WaitForState(s.T(), ns, domain.ArrowStateReady, 120*time.Second)
}

func (s *EdgeSuite) TestEdge_DependenciesStep() {
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	root := kit.NSFor("quiver-test/tool-with-deps-step", "v1")
	dep := kit.NSFor("quiver-test/tool-a", "v1")

	s.Equal(http.StatusCreated, tc.Add(root))
	s.Equal(http.StatusAccepted, tc.Install(root, nil))

	env.WaitForState(s.T(), dep, domain.ArrowStateReady, 120*time.Second)
	env.WaitForState(s.T(), root, domain.ArrowStateReady, 120*time.Second)
}

func (s *EdgeSuite) TestEdge_ValidateManifestRuleViolation() {
	env := s.NewEnv()
	tc := env.TypedClient(s.T())
	ns := kit.NSFor("quiver-test/tool-a", "v1") // namespace is arbitrary for validate

	// Step with invalid timeout format (ms not supported) — triggers timeout_format rule.
	body := []byte(`schema: "arrow@v0"
metadata:
  name: bad-arrow
  description: Test
targets:
  "*":
    lifecycle:
      install:
        - type: run
          command: echo hi
          title: Bad Timeout
          timeout: 200ms
          exit_on_failure: true
      uninstall:
        - type: run
          command: echo bye
          title: Uninstall
          timeout: 10s
          exit_on_failure: false
`)
	result, status := tc.Validate(ns, body)
	s.Equal(http.StatusUnprocessableEntity, status)
	s.False(result.Valid, "manifest with invalid timeout format must be invalid")
	s.Require().NotEmpty(result.Errors)

	ruleNames := make([]string, len(result.Errors))
	for i, e := range result.Errors {
		ruleNames[i] = e.Rule
	}
	s.Contains(ruleNames, "invalid_timeout",
		"errors must include invalid_timeout rule, got: %v", ruleNames)
}
