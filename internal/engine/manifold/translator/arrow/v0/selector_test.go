package v0_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/models"
	v0 "github.com/rabbytesoftware/quiver.core/internal/engine/manifold/translator/arrow/v0"
)

func makeInstallTarget(cmd string) models.PrecompiledTarget {
	return models.PrecompiledTarget{
		Lifecycle: domain.TargetLifecycle{
			Install: step.StepList{
				step.NewRunStep("install", cmd, false, "", true),
			},
			Uninstall: step.StepList{},
		},
	}
}

func makeTargets(targets map[string]models.PrecompiledTarget) map[string]models.PrecompiledTarget {
	return targets
}

func TestSelectTarget_ExactMatch(t *testing.T) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"linux/amd64": makeInstallTarget("apt install foo"),
	})
	_, err := v0.SelectTarget(targets, domain.OSLinuxAMD64)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSelectTarget_GlobMatch(t *testing.T) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"linux/*": makeInstallTarget("apt install foo"),
	})

	_, err := v0.SelectTarget(targets, domain.OSLinuxAMD64)
	if err != nil {
		t.Fatalf("linux/amd64: unexpected error: %v", err)
	}

	_, err = v0.SelectTarget(targets, domain.OSLinuxARM64)
	if err != nil {
		t.Fatalf("linux/arm64: unexpected error: %v", err)
	}

	_, err = v0.SelectTarget(targets, domain.OSDarwinAMD64)
	if !errors.Is(err, models.ErrNoTargetForOS) {
		t.Fatalf("darwin/amd64: expected ErrNoTargetForOS, got %v", err)
	}
}

func TestSelectTarget_CatchAll(t *testing.T) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"*": makeInstallTarget("install-all"),
	})
	for _, os := range domain.AllOS() {
		_, err := v0.SelectTarget(targets, os)
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", os, err)
		}
	}
}

func TestSelectTarget_ExactBeatsGlob(t *testing.T) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"linux/amd64": makeInstallTarget("exact-cmd"),
		"linux/*":     makeInstallTarget("glob-cmd"),
	})
	rt, err := v0.SelectTarget(targets, domain.OSLinuxAMD64)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got := rt.Lifecycle.Install[0].(step.RunStep).Command.Default
	if got != "exact-cmd" {
		t.Fatalf("expected exact-cmd, got %q", got)
	}
}

func TestSelectTarget_GlobBeatsCatchAll(t *testing.T) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"linux/*": makeInstallTarget("glob-cmd"),
		"*":       makeInstallTarget("catch-all-cmd"),
	})
	rt, err := v0.SelectTarget(targets, domain.OSLinuxAMD64)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got := rt.Lifecycle.Install[0].(step.RunStep).Command.Default
	if got != "glob-cmd" {
		t.Fatalf("expected glob-cmd, got %q", got)
	}
}

func TestSelectTarget_Tie(t *testing.T) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"linux/*": makeInstallTarget("linux-cmd"),
		"*/amd64": makeInstallTarget("amd64-cmd"),
	})
	_, err := v0.SelectTarget(targets, domain.OSLinuxAMD64)
	var ambig *models.AmbiguousTargetError
	if !errors.As(err, &ambig) {
		t.Fatalf("expected *AmbiguousTargetError, got %v", err)
	}
}

func TestSelectTarget_NoMatch(t *testing.T) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"linux/*": makeInstallTarget("linux-cmd"),
	})
	_, err := v0.SelectTarget(targets, domain.OSDarwinAMD64)
	if !errors.Is(err, models.ErrNoTargetForOS) {
		t.Fatalf("expected ErrNoTargetForOS, got %v", err)
	}
}

func TestSelectTarget_AbstractSkipped(t *testing.T) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"_abstract": makeInstallTarget("abstract-cmd"),
	})
	_, err := v0.SelectTarget(targets, domain.OSLinuxAMD64)
	if !errors.Is(err, models.ErrNoTargetForOS) {
		t.Fatalf("expected ErrNoTargetForOS, got %v", err)
	}
}

func TestSelectTarget_BaseChainInherited(t *testing.T) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"_common": {
			Lifecycle: domain.TargetLifecycle{
				Execute:   step.StepList{step.NewRunStep("execute", "run-it", false, "", true)},
				Stop:      step.StepList{step.NewRunStep("stop", "stop-it", false, "", true)},
				Uninstall: step.StepList{step.NewRunStep("uninstall", "remove-it", false, "", true)},
			},
		},
		"linux/*": {
			Base: "_common",
			Lifecycle: domain.TargetLifecycle{
				Install: step.StepList{step.NewRunStep("install", "apt install foo", false, "", true)},
			},
		},
	})

	rt, err := v0.SelectTarget(targets, domain.OSLinuxAMD64)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rt.Lifecycle.Install) == 0 {
		t.Fatal("expected install steps from child")
	}
	if len(rt.Lifecycle.Execute) == 0 {
		t.Fatal("expected execute steps inherited from _common")
	}
	if len(rt.Lifecycle.Stop) == 0 {
		t.Fatal("expected stop steps inherited from _common")
	}
	if len(rt.Lifecycle.Uninstall) == 0 {
		t.Fatal("expected uninstall steps inherited from _common")
	}
}

func TestSelectTarget_MissingBase(t *testing.T) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"linux/*": {Base: "_nonexistent"},
	})
	_, err := v0.SelectTarget(targets, domain.OSLinuxAMD64)
	if err == nil {
		t.Fatal("expected error for missing base, got nil")
	}
}

func TestSelectTarget_AmbiguousExportOSArch_ReturnsError(t *testing.T) {
	// Two OSArch keys with equal specificity (rank 2) both matching linux/amd64.
	// resolveOverrideable must error rather than pick non-deterministically.
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"linux/*": {
			Exports: map[string]step.Overrideable[string]{
				"BIN": {
					OSArch: map[string]string{
						"linux/*": "/bin/linux",
						"*/amd64": "/bin/amd64",
					},
				},
			},
			Lifecycle: domain.TargetLifecycle{
				Install:   step.StepList{step.NewRunStep("install", "echo ok", false, "", true)},
				Uninstall: step.StepList{step.NewRunStep("uninstall", "echo bye", false, "", true)},
			},
		},
	})
	_, err := v0.SelectTarget(targets, domain.OSLinuxAMD64)
	var ambig *models.AmbiguousTargetError
	if !errors.As(err, &ambig) {
		t.Fatalf("expected *AmbiguousTargetError for tied export OSArch keys, got %v", err)
	}
}

// A step field's Overrideable keys are resolved through the same
// resolveOverrideable exports use, so an equal-specificity tie must raise the
// same *AmbiguousTargetError — naming both keys and the OS, not silently
// picking whichever key Go's map iteration handed over first.
func TestSelectTarget_AmbiguousStepFieldOSArch_ReturnsError(t *testing.T) {
	install := step.NewRunStep("install", "", false, "", true)
	install.Command = step.Overrideable[string]{
		OSArch: map[string]string{
			"linux/*": "echo by-os",
			"*/amd64": "echo by-arch",
		},
	}

	targets := makeTargets(map[string]models.PrecompiledTarget{
		"linux/*": {
			Lifecycle: domain.TargetLifecycle{
				Install:   step.StepList{install},
				Uninstall: step.StepList{step.NewRunStep("uninstall", "echo bye", false, "", true)},
			},
		},
	})

	_, err := v0.SelectTarget(targets, domain.OSLinuxAMD64)
	var ambig *models.AmbiguousTargetError
	if !errors.As(err, &ambig) {
		t.Fatalf("expected *AmbiguousTargetError for tied step-field OSArch keys, got %v", err)
	}
	if ambig.OS != string(domain.OSLinuxAMD64) {
		t.Errorf("OS = %q, want %q", ambig.OS, domain.OSLinuxAMD64)
	}
	if !tieKeysMatch(ambig.Key1, ambig.Key2, "linux/*", "*/amd64") {
		t.Errorf("tie keys = (%q, %q), want linux/* and */amd64", ambig.Key1, ambig.Key2)
	}
}

// The same tie on a step inside a custom method is the same error — methods go
// through the same resolver as a lifecycle does.
func TestSelectTarget_AmbiguousMethodStepOSArch_ReturnsError(t *testing.T) {
	backup := step.NewRunStep("backup", "", false, "", true)
	backup.Command = step.Overrideable[string]{
		OSArch: map[string]string{
			"linux/*": "./backup",
			"*/amd64": "./backup-amd64",
		},
	}

	targets := makeTargets(map[string]models.PrecompiledTarget{
		"linux/*": {
			Lifecycle: domain.TargetLifecycle{
				Install:   step.StepList{step.NewRunStep("install", "echo ok", false, "", true)},
				Uninstall: step.StepList{step.NewRunStep("uninstall", "echo bye", false, "", true)},
			},
			Methods: map[string]domain.Method{
				"backup": {
					AvailableIn: []domain.ArrowState{domain.ArrowStateReady},
					Steps:       step.StepList{backup},
				},
			},
		},
	})

	_, err := v0.SelectTarget(targets, domain.OSLinuxAMD64)
	var ambig *models.AmbiguousTargetError
	if !errors.As(err, &ambig) {
		t.Fatalf("expected *AmbiguousTargetError for a tied method step field, got %v", err)
	}
	if ambig.OS != string(domain.OSLinuxAMD64) {
		t.Errorf("OS = %q, want %q", ambig.OS, domain.OSLinuxAMD64)
	}
	if !tieKeysMatch(ambig.Key1, ambig.Key2, "linux/*", "*/amd64") {
		t.Errorf("tie keys = (%q, %q), want linux/* and */amd64", ambig.Key1, ambig.Key2)
	}
}

func TestAmbiguousTargetError_Error(t *testing.T) {
	err := &models.AmbiguousTargetError{Key1: "linux/*", Key2: "*/amd64", OS: "linux/amd64"}
	msg := err.Error()
	if msg == "" {
		t.Fatal("expected non-empty error message")
	}
	if !containsAll(msg, "linux/*", "*/amd64", "linux/amd64") {
		t.Errorf("error message %q missing expected content", msg)
	}
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			return false
		}
	}
	return true
}

func tieKeysMatch(
	gotKey1 string,
	gotKey2 string,
	wantA string,
	wantB string,
) bool {
	return (gotKey1 == wantA && gotKey2 == wantB) || (gotKey1 == wantB && gotKey2 == wantA)
}

func TestSelectTarget_BuildResolvedTarget_ExportsAndMethods(t *testing.T) {
	exportCmd := step.Overrideable[string]{
		Default: "/usr/bin/tool",
		OSArch:  map[string]string{"linux/amd64": "/usr/bin/tool-amd64"},
	}
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"linux/*": {
			Exports: map[string]step.Overrideable[string]{
				"BIN": exportCmd,
			},
			Methods: map[string]domain.Method{
				"check": {
					AvailableIn: []domain.ArrowState{domain.ArrowStateReady},
					Steps: step.StepList{
						step.RunStep{
							Command: step.Overrideable[string]{
								Default: "check.sh",
								OSArch:  map[string]string{"linux/amd64": "check-amd64.sh"},
							},
							Timeout: step.Overrideable[string]{Default: "10s"},
						},
					},
				},
			},
			Lifecycle: domain.TargetLifecycle{
				Install:   step.StepList{step.NewRunStep("install", "echo ok", false, "", true)},
				Uninstall: step.StepList{step.NewRunStep("uninstall", "echo bye", false, "", true)},
			},
		},
	})
	rt, err := v0.SelectTarget(targets, domain.OSLinuxAMD64)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rt.Exports["BIN"] != "/usr/bin/tool-amd64" {
		t.Errorf("BIN export = %q, want /usr/bin/tool-amd64 (resolved via OSArch for linux/amd64)", rt.Exports["BIN"])
	}
	checkMethod, ok := rt.Methods["check"]
	if !ok {
		t.Fatal("expected check method in resolved target")
	}
	gotCmd := checkMethod.Steps[0].(step.RunStep).Command.Default
	if gotCmd != "check-amd64.sh" {
		t.Errorf("check method command = %q, want check-amd64.sh", gotCmd)
	}
}

func TestSelectTarget_BuildResolvedTarget_Expose(t *testing.T) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"linux/*": {
			Expose: domain.Expose{
				CLI: []domain.ExposeEntry{
					{Name: "mytool", Path: "${INSTALL_PATH}/bin/mytool"},
				},
				Desktop: []domain.ExposeEntry{
					{Name: "MyApp", Path: domain.ExposeAuto, Icon: "${INSTALL_PATH}/icon.png"},
				},
			},
			Lifecycle: domain.TargetLifecycle{
				Install:   step.StepList{step.NewRunStep("install", "echo ok", false, "", true)},
				Uninstall: step.StepList{step.NewRunStep("uninstall", "echo bye", false, "", true)},
			},
		},
	})
	rt, err := v0.SelectTarget(targets, domain.OSLinuxAMD64)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rt.Expose.CLI) != 1 || rt.Expose.CLI[0].Path != "${INSTALL_PATH}/bin/mytool" {
		t.Fatalf("Expose.CLI = %v, want one entry with resolved path", rt.Expose.CLI)
	}
	if len(rt.Expose.Desktop) != 1 || rt.Expose.Desktop[0].Icon != "${INSTALL_PATH}/icon.png" {
		t.Fatalf("Expose.Desktop = %v, want one entry with icon", rt.Expose.Desktop)
	}
}
