package arrow

import (
	"cmp"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/aerrors"
)

func TestExposeEntriesRule_Name(t *testing.T) {
	assert.Equal(t, "expose_entries", ExposeEntriesRule{}.Name())
}

func TestExposeEntriesRule_Validate(
	t *testing.T,
) {
	cli := func(
		entries ...domain.ExposeEntry,
	) domain.Expose {
		return domain.Expose{CLI: entries}
	}
	desktop := func(
		entries ...domain.ExposeEntry,
	) domain.Expose {
		return domain.Expose{Desktop: entries}
	}
	auto := func(
		name string,
	) domain.ExposeEntry {
		return domain.ExposeEntry{Name: name, Path: domain.ExposeAuto}
	}
	process := func(
		value string,
	) domain.ExposeEntry {
		return domain.ExposeEntry{Name: "mytool", Path: domain.ExposeAuto, Process: value}
	}
	icon := func(
		value string,
	) domain.ExposeEntry {
		return domain.ExposeEntry{Name: "mytool", Path: domain.ExposeAuto, Icon: value}
	}

	testCases := []struct {
		name     string
		os       domain.OS
		expose   domain.Expose
		wantRule string
	}{
		{name: "empty expose"},
		{name: "cli entry under install path", expose: cli(domain.ExposeEntry{Name: "mytool", Path: "${INSTALL_PATH}/bin/mytool"})},
		{name: "cli entry under workdir", expose: cli(domain.ExposeEntry{Name: "mytool", Path: "${WORKDIR}/mytool"})},
		{name: "auto path", expose: cli(auto("mytool"))},
		{name: "unanchored path", expose: cli(domain.ExposeEntry{Name: "mytool", Path: "/usr/local/bin/mytool"}), wantRule: "invalid_path"},
		{name: "path traversal", expose: cli(domain.ExposeEntry{Name: "mytool", Path: "${INSTALL_PATH}/../escape"}), wantRule: "path_traversal"},
		{name: "empty name", expose: cli(auto("")), wantRule: "invalid_name"},
		{name: "name with invalid characters", expose: cli(auto("my tool!")), wantRule: "invalid_name"},
		{name: "duplicate names within a kind", expose: cli(auto("mytool"), auto("mytool")), wantRule: "duplicate_name"},
		{name: "same name across kinds", expose: domain.Expose{CLI: []domain.ExposeEntry{auto("mytool")}, Desktop: []domain.ExposeEntry{auto("mytool")}}},
		{name: "darwin desktop auto path", os: domain.OSDarwinARM64, expose: desktop(auto("MyApp"))},
		{name: "darwin desktop .app path", os: domain.OSDarwinARM64, expose: desktop(domain.ExposeEntry{Name: "MyApp", Path: "${INSTALL_PATH}/MyApp.app"})},
		{name: "darwin desktop path without .app", os: domain.OSDarwinARM64, expose: desktop(domain.ExposeEntry{Name: "MyApp", Path: "${INSTALL_PATH}/MyApp"}), wantRule: "invalid_desktop_path"},
		{name: "linux desktop path without .app", expose: desktop(domain.ExposeEntry{Name: "MyApp", Path: "${INSTALL_PATH}/MyApp"})},
		{name: "windows external exe", os: domain.OSWindowsAMD64, expose: desktop(domain.ExposeEntry{Name: "App", Path: `${PROGRAMFILES(X86)}/App/app.exe`})},
		{name: "windows external wildcard name", os: domain.OSWindowsAMD64, expose: desktop(domain.ExposeEntry{Name: "App", Path: `${LOCALAPPDATA}/App/app-3*.exe`})},
		{name: "windows external traversal", os: domain.OSWindowsAMD64, expose: desktop(domain.ExposeEntry{Name: "App", Path: `${APPDATA}/../app.exe`}), wantRule: "path_traversal"},
		{name: "windows external unknown root", os: domain.OSWindowsAMD64, expose: desktop(domain.ExposeEntry{Name: "App", Path: `${SYSTEMROOT}/app.exe`}), wantRule: "invalid_path"},
		{name: "windows external not an exe", os: domain.OSWindowsAMD64, expose: desktop(domain.ExposeEntry{Name: "App", Path: `${PROGRAMFILES}/App/app.bat`}), wantRule: "invalid_desktop_path"},
		{name: "windows external wildcard in a directory", os: domain.OSWindowsAMD64, expose: desktop(domain.ExposeEntry{Name: "App", Path: `${PROGRAMFILES}/App*/app.exe`}), wantRule: "invalid_desktop_path"},
		{name: "external root is windows desktop only", os: domain.OSLinuxAMD64, expose: desktop(domain.ExposeEntry{Name: "App", Path: `${PROGRAMFILES}/App/app.exe`}), wantRule: "invalid_path"},
		{name: "external root is not for cli", os: domain.OSWindowsAMD64, expose: cli(domain.ExposeEntry{Name: "app", Path: `${PROGRAMFILES}/App/app.exe`}), wantRule: "invalid_path"},
		{name: "desktop process under workdir", expose: desktop(process("${WORKDIR}/lib/real"))},
		{name: "desktop process in the install path", os: domain.OSDarwinARM64, expose: desktop(process("${INSTALL_PATH}/My.app/Contents/MacOS/real"))},
		{name: "windows desktop process outside", os: domain.OSWindowsAMD64, expose: desktop(process(`${PROGRAMFILES}/App/app.exe`))},
		{name: "outside process elsewhere", expose: desktop(process(`${PROGRAMFILES}/App/app.exe`)), wantRule: "invalid_process"},
		{name: "unanchored process", expose: desktop(process("/usr/bin/real")), wantRule: "invalid_process"},
		{name: "process leaves the folder", expose: desktop(process("${WORKDIR}/../real")), wantRule: "path_traversal"},
		{name: "process on a cli entry", expose: cli(process("${WORKDIR}/real")), wantRule: "invalid_process"},
		{name: "http icon", expose: cli(icon("http://example.com/icon.png"))},
		{name: "https icon", expose: cli(icon("https://example.com/icon.png"))},
		{name: "install-path icon", expose: cli(icon("${INSTALL_PATH}/icon.png"))},
		{name: "workdir icon", expose: cli(icon("${WORKDIR}/icon.png"))},
		{name: "auto icon", expose: cli(icon(domain.ExposeAuto)), wantRule: "invalid_expose_icon"},
		{name: "unanchored icon", expose: cli(icon("/etc/icon.png")), wantRule: "invalid_expose_icon"},
		{name: "traversal icon", expose: cli(icon("${INSTALL_PATH}/../etc/icon.png")), wantRule: "invalid_expose_icon"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			os := cmp.Or(tc.os, domain.OSLinuxAMD64)

			errs := ExposeEntriesRule{}.Validate(&domain.Arrow{Targets: map[domain.OS]domain.Target{os: {Expose: tc.expose}}})

			assert.Equal(t, tc.wantRule, firstRule(errs))
		})
	}
}

func firstRule(
	errs aerrors.RuleErrors,
) string {
	if len(errs) == 0 {
		return ""
	}
	return errs[0].Rule
}
