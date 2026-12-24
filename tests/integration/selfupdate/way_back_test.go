//go:build integration

package selfupdate_test

import (
	"context"
	"strings"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

const (
	stableRow = selfNamespace + "@stable"
	oldBuild  = "stable-26.5.1"
	newBuild  = "stable-26.5.2"
)

func updatingTo(
	version string,
) []byte {
	manifest := string(kit.BuildMinimalYAML("core-" + version))
	update := "      update:\n        - type: run\n          command: echo updated\n          title: Update\n      uninstall:\n"
	return []byte(strings.Replace(manifest, "      uninstall:\n", update, 1))
}

func (s *SelfUpdateSuite) TestSelfUpdate_TheJobTheRowAndTheFileSayWhichBuildRuns() {
	healthy := func(ctx context.Context, running *kit.Env) error { return running.CLIClient(s.T()).Health(ctx) }
	silent := func(context.Context, *kit.Env) error { return assert.AnError }
	for name, tc := range map[string]struct {
		end    func(env *kit.Env)
		health func(ctx context.Context, running *kit.Env) error
		build  string
		stage  string
	}{
		"the new build is healthy":                  {(*kit.Env).CloseWithoutKilling, healthy, newBuild, "done"},
		"the new build is healthy after a crash":    {(*kit.Env).CloseCrashing, healthy, newBuild, "done"},
		"the new build ends before it answers":      {(*kit.Env).CloseWithoutKilling, silent, oldBuild, "failed"},
		"the way back after a crash of the old one": {(*kit.Env).CloseCrashing, silent, oldBuild, "failed"},
	} {
		s.Run(name, func() {
			core := s.updatedCore()
			defer s.Repos.Delete(selfNamespace)

			swapped := core.swap(tc.end, tc.health)

			s.Equal(tc.build == newBuild, swapped == nil, "%v", swapped)
			s.Equal([]string{tc.stage, core.commits[tc.build], tc.build}, core.says())
		})
	}
}
