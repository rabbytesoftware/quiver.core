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

type wayBack struct {
	end    func(env *kit.Env)
	health func(
		ctx context.Context,
		running *kit.Env,
	) error
	isUnregistered bool
	build          string
	stage          string
	manifest       string
}

func updatingTo(
	version string,
) []byte {
	manifest := string(kit.BuildMinimalYAML("core-" + version))
	update := "      update:\n        - type: run\n          command: echo updated\n          title: Update\n      uninstall:\n"
	return []byte(strings.Replace(manifest, "      uninstall:\n", update, 1))
}

func (s *SelfUpdateSuite) TestSelfUpdate_TheJobTheRowAndTheFileSayWhichBuildRuns() {
	left, crashed := (*kit.Env).CloseWithoutKilling, (*kit.Env).CloseCrashing
	for name, tc := range map[string]wayBack{
		"the new build is healthy":                  {left, s.healthy, false, newBuild, "done", "Quiver Core"},
		"the new build is healthy after a crash":    {crashed, s.healthy, false, newBuild, "done", "Quiver Core"},
		"the new build can't register itself":       {left, s.healthy, true, newBuild, "done", "core-2"},
		"the new build ends before it answers":      {left, s.silent, false, oldBuild, "failed", "Quiver Core"},
		"the way back after a crash of the old one": {crashed, s.silent, false, oldBuild, "failed", "Quiver Core"},
		"the build that is back can't register":     {left, s.silent, true, oldBuild, "failed", "Quiver Core"},
	} {
		s.Run(name, func() { s.checkWayBack(tc) })
	}
}

func (s *SelfUpdateSuite) checkWayBack(
	tc wayBack,
) {
	core := s.updatedCore()
	defer s.Repos.Delete(selfNamespace)
	core.isUnregistered = tc.isUnregistered

	swapped := core.swap(tc.end, tc.health)

	s.Equal(tc.build == newBuild, swapped == nil, "%v", swapped)
	s.Equal([]string{tc.stage, core.commits[tc.build], tc.manifest, tc.build}, core.says())
}

func (s *SelfUpdateSuite) healthy(
	ctx context.Context,
	running *kit.Env,
) error {
	return running.CLIClient(s.T()).Health(ctx)
}

func (s *SelfUpdateSuite) silent(
	context.Context,
	*kit.Env,
) error {
	return assert.AnError
}
