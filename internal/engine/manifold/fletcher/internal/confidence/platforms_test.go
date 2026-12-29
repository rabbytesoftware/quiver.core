package confidence_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/assessment"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/fletcher/internal/confidence"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/fletcher/internal/picker"
)

func TestAssess_KeepsAPlatformsWarningsApart(
	t *testing.T,
) {
	testCases := []struct {
		name      string
		picks     map[domain.OS]picker.Pick
		rolling   bool
		platforms map[domain.OS]assessment.Assessment
		general   []string
	}{
		{
			name: "a warning of one platform leaves the others high",
			picks: map[domain.OS]picker.Pick{
				domain.OSDarwinARM64:  exactPick("tool-mac.zip", picker.FormatArchive),
				domain.OSWindowsARM64: withMatch(exactPick("tool.exe", picker.FormatBinary), picker.MatchEmulated, true),
				domain.OSLinuxAMD64:   withMatch(exactPick("tool.tar.gz", picker.FormatArchive), picker.MatchAssumed, true),
			},
			platforms: map[domain.OS]assessment.Assessment{
				domain.OSDarwinARM64: {Confidence: "high"},
				domain.OSWindowsARM64: {
					Confidence: "medium",
					Warnings:   []string{confidence.WarningEmulated, confidence.WarningWindowsExeUnverified},
				},
				domain.OSLinuxAMD64: {Confidence: "medium", Warnings: []string{confidence.WarningAssumedArch}},
			},
		},
		{
			name:    "a rolling tag makes every platform medium",
			picks:   map[domain.OS]picker.Pick{domain.OSDarwinARM64: exactPick("tool-mac.zip", picker.FormatArchive)},
			rolling: true,
			platforms: map[domain.OS]assessment.Assessment{
				domain.OSDarwinARM64: {Confidence: "medium"},
			},
			general: []string{confidence.WarningUnpinnedRollingTag},
		},
		{
			name: "a pick named after another product warns about the whole arrow",
			picks: map[domain.OS]picker.Pick{
				domain.OSLinuxAMD64:  product("zen", picker.FormatAppImage),
				domain.OSDarwinARM64: product("zen", picker.FormatDMG),
			},
			platforms: map[domain.OS]assessment.Assessment{
				domain.OSLinuxAMD64:  {Confidence: "medium"},
				domain.OSDarwinARM64: {Confidence: "medium"},
			},
			general: []string{confidence.WarningNameMismatch},
		},
		{
			name: "a platform left out warns about the whole arrow and is not assessed",
			picks: map[domain.OS]picker.Pick{
				domain.OSLinuxAMD64:   exactPick("tool.AppImage", picker.FormatAppImage),
				domain.OSWindowsAMD64: product("t3", picker.FormatArchive),
			},
			rolling: true,
			platforms: map[domain.OS]assessment.Assessment{
				domain.OSLinuxAMD64: {Confidence: "medium"},
			},
			general: []string{confidence.WarningNameMismatch, confidence.WarningUnpinnedRollingTag},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := confidence.Assess(tc.picks, tc.rolling)

			assert.Equal(t, tc.platforms, got.Platforms)
			assert.Equal(t, tc.general, got.GeneralWarnings)
		})
	}
}
