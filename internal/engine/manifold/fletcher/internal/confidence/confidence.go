package confidence

import (
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/fletcher/internal/picker"
)

const (
	WarningAssumedArch          = "assumed_arch"
	WarningEmulated             = "emulated"
	WarningWindowsExeUnverified = "windows_exe_unverified"
	WarningNameMismatch         = "name_mismatch"
	WarningUnpinnedRollingTag   = "unpinned_rolling_tag"
)

type Confidence string

const (
	ConfidenceHigh   Confidence = "high"
	ConfidenceMedium Confidence = "medium"
	ConfidenceLow    Confidence = "low"
)

func Assess(
	picks map[domain.OS]picker.Pick,
	rolling bool,
) Assessment {
	kept, dropped := consistent(picks)
	general := generalWarnings(kept, dropped, rolling)
	platforms := assessPlatforms(kept, general)
	warnings := ordered(slices.Concat(platformWarnings(platforms), general))
	return Assessment{
		Level:           levelOf(len(kept), warnings),
		Warnings:        warnings,
		Platforms:       platforms,
		GeneralWarnings: general,
		Picks:           kept,
	}
}

func levelOf(
	kept int,
	warnings []string,
) Confidence {
	if kept == 0 {
		return ConfidenceLow
	}
	if len(warnings) > 0 {
		return ConfidenceMedium
	}
	return ConfidenceHigh
}

func ordered(
	raised []string,
) []string {
	var warnings []string
	for _, warning := range []string{
		WarningAssumedArch,
		WarningEmulated,
		WarningWindowsExeUnverified,
		WarningNameMismatch,
		WarningUnpinnedRollingTag,
	} {
		if slices.Contains(raised, warning) {
			warnings = append(warnings, warning)
		}
	}
	return warnings
}

func pickWarnings(
	platform domain.OS,
	pick picker.Pick,
) []string {
	var warnings []string
	if warning := matchWarning(pick.Match); warning != "" {
		warnings = append(warnings, warning)
	}
	if isUnverifiedWindowsExe(platform, pick) {
		warnings = append(warnings, WarningWindowsExeUnverified)
	}
	return warnings
}

func matchWarning(
	match picker.Match,
) string {
	switch match {
	case picker.MatchAssumed:
		return WarningAssumedArch
	case picker.MatchEmulated:
		return WarningEmulated
	case picker.MatchExact:
		return ""
	}
	return ""
}

func isUnverifiedWindowsExe(
	platform domain.OS,
	pick picker.Pick,
) bool {
	if !platform.IsWindows() || pick.Format != picker.FormatBinary {
		return false
	}
	return strings.HasSuffix(strings.ToLower(pick.Asset.Name), ".exe")
}
