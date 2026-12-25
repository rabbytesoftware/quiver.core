package basechain_test

import (
	"slices"
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/translator/arrow/v0/internal/basechain"
)

func makeTargets(
	targets map[string]models.PrecompiledTarget,
) map[string]models.PrecompiledTarget {
	return targets
}

func TestBaseChain_MissingBase(
	t *testing.T,
) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"linux/*": {Base: "_nonexistent"},
	})
	_, err := basechain.BaseChain("linux/*", targets)
	if err == nil {
		t.Fatal("expected error for missing base, got nil")
	}
}

func TestBaseChain_PreinstalledLifecycle_Inherited(
	t *testing.T,
) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"_common": {
			Lifecycle: domain.TargetLifecycle{
				Preinstalled: step.StepList{step.NewRunStep("preinstall", "base-preinstall", false, "", true)},
			},
		},
		"linux/*": {
			Base: "_common",
			Lifecycle: domain.TargetLifecycle{
				Install: step.StepList{step.NewRunStep("install", "child-install", false, "", true)},
			},
		},
	})

	rt, err := basechain.BaseChain("linux/*", targets)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rt.Lifecycle.Preinstalled) == 0 {
		t.Fatal("expected preinstalled steps inherited from _common")
	}
	got := rt.Lifecycle.Preinstalled[0].(step.RunStep).Command.Default
	if got != "base-preinstall" {
		t.Fatalf("expected base-preinstall, got %q", got)
	}
}

func TestBaseChain_ChildOverridesParentInstall(
	t *testing.T,
) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"_base": {
			Lifecycle: domain.TargetLifecycle{
				Install: step.StepList{step.NewRunStep("install", "parent-install", false, "", true)},
			},
		},
		"linux/*": {
			Base: "_base",
			Lifecycle: domain.TargetLifecycle{
				Install: step.StepList{step.NewRunStep("install", "child-install", false, "", true)},
			},
		},
	})

	rt, err := basechain.BaseChain("linux/*", targets)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got := rt.Lifecycle.Install[0].(step.RunStep).Command.Default
	if got != "child-install" {
		t.Fatalf("expected child-install, got %q", got)
	}
}

func TestBaseChain_Cycle(
	t *testing.T,
) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"_a":      {Base: "_b"},
		"_b":      {Base: "_a"},
		"linux/*": {Base: "_a"},
	})
	_, err := basechain.BaseChain("linux/*", targets)
	if err == nil {
		t.Fatal("expected error for cycle, got nil")
	}
}

func TestBaseChain_MergeRequirements_ChildOverridesParent(
	t *testing.T,
) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"_base": {
			Requirements: domain.Requirement{
				CpuCores: 2,
				MemoryGB: 4,
				DiskGB:   10,
			},
			Lifecycle: domain.TargetLifecycle{
				Install:   step.StepList{step.NewRunStep("install", "echo ok", false, "", true)},
				Uninstall: step.StepList{step.NewRunStep("uninstall", "echo bye", false, "", true)},
			},
		},
		"linux/*": {
			Base: "_base",
			Requirements: domain.Requirement{
				CpuCores: 4,
				MemoryGB: 8,
			},
			Lifecycle: domain.TargetLifecycle{},
		},
	})
	rt, err := basechain.BaseChain("linux/*", targets)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rt.Requirements.CpuCores != 4 {
		t.Errorf("CpuCores = %d, want 4 (overridden by child)", rt.Requirements.CpuCores)
	}
	if rt.Requirements.MemoryGB != 8 {
		t.Errorf("MemoryGB = %d, want 8 (overridden by child)", rt.Requirements.MemoryGB)
	}
	if rt.Requirements.DiskGB != 10 {
		t.Errorf("DiskGB = %d, want 10 (inherited from parent)", rt.Requirements.DiskGB)
	}
}

func TestBaseChain_MergeRequirements_ChildPartial(
	t *testing.T,
) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"_base": {
			Requirements: domain.Requirement{
				CpuCores: 2,
				MemoryGB: 4,
				DiskGB:   10,
			},
			Lifecycle: domain.TargetLifecycle{
				Install:   step.StepList{step.NewRunStep("install", "echo ok", false, "", true)},
				Uninstall: step.StepList{step.NewRunStep("uninstall", "echo bye", false, "", true)},
			},
		},
		"linux/*": {
			Base: "_base",
			Requirements: domain.Requirement{
				MemoryGB: 8,
			},
			Lifecycle: domain.TargetLifecycle{},
		},
	})
	rt, err := basechain.BaseChain("linux/*", targets)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rt.Requirements.CpuCores != 2 {
		t.Errorf("CpuCores = %d, want 2 (inherited from parent)", rt.Requirements.CpuCores)
	}
	if rt.Requirements.MemoryGB != 8 {
		t.Errorf("MemoryGB = %d, want 8 (overridden by child)", rt.Requirements.MemoryGB)
	}
	if rt.Requirements.DiskGB != 10 {
		t.Errorf("DiskGB = %d, want 10 (inherited from parent)", rt.Requirements.DiskGB)
	}
}

func TestBaseChain_MergeExports_ParentAndChild(
	t *testing.T,
) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"_base": {
			Exports: map[string]step.Overrideable[string]{
				"PATH_A": {Default: "/a"},
				"PATH_B": {Default: "/b-parent"},
			},
			Lifecycle: domain.TargetLifecycle{
				Install:   step.StepList{step.NewRunStep("install", "echo ok", false, "", true)},
				Uninstall: step.StepList{step.NewRunStep("uninstall", "echo bye", false, "", true)},
			},
		},
		"linux/*": {
			Base: "_base",
			Exports: map[string]step.Overrideable[string]{
				"PATH_B": {Default: "/b-child"},
				"PATH_C": {Default: "/c"},
			},
			Lifecycle: domain.TargetLifecycle{},
		},
	})
	rt, err := basechain.BaseChain("linux/*", targets)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rt.Exports["PATH_A"].Default != "/a" {
		t.Errorf("PATH_A = %q, want /a (inherited from parent)", rt.Exports["PATH_A"].Default)
	}
	if rt.Exports["PATH_B"].Default != "/b-child" {
		t.Errorf("PATH_B = %q, want /b-child (overridden by child)", rt.Exports["PATH_B"].Default)
	}
	if rt.Exports["PATH_C"].Default != "/c" {
		t.Errorf("PATH_C = %q, want /c (from child)", rt.Exports["PATH_C"].Default)
	}
}

func TestBaseChain_MergeMethods_ParentAndChild(
	t *testing.T,
) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"_base": {
			Methods: map[string]domain.Method{
				"validate": {
					AvailableIn: []domain.ArrowState{domain.ArrowStateReady},
					Steps:       step.StepList{step.NewRunStep("v", "validate.sh", false, "", true)},
				},
			},
			Lifecycle: domain.TargetLifecycle{
				Install:   step.StepList{step.NewRunStep("install", "echo ok", false, "", true)},
				Uninstall: step.StepList{step.NewRunStep("uninstall", "echo bye", false, "", true)},
			},
		},
		"linux/*": {
			Base: "_base",
			Methods: map[string]domain.Method{
				"restart": {
					AvailableIn: []domain.ArrowState{domain.ArrowStateRunning},
					Steps:       step.StepList{step.NewRunStep("r", "restart.sh", false, "", true)},
				},
			},
			Lifecycle: domain.TargetLifecycle{},
		},
	})
	rt, err := basechain.BaseChain("linux/*", targets)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := rt.Methods["validate"]; !ok {
		t.Error("expected validate method inherited from parent")
	}
	if _, ok := rt.Methods["restart"]; !ok {
		t.Error("expected restart method from child")
	}
}

func TestBaseChain_MergeNamespaces_ParentInherited(
	t *testing.T,
) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"_base": {
			Tools: []domain.Namespace{
				domain.Namespace("github.com/org/tool"),
			},
			Lifecycle: domain.TargetLifecycle{
				Install:   step.StepList{step.NewRunStep("install", "echo ok", false, "", true)},
				Uninstall: step.StepList{step.NewRunStep("uninstall", "echo bye", false, "", true)},
			},
		},
		"linux/*": {
			Base:      "_base",
			Lifecycle: domain.TargetLifecycle{},
		},
	})
	rt, err := basechain.BaseChain("linux/*", targets)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rt.Tools) != 1 {
		t.Errorf("Tools count = %d, want 1 (inherited from parent)", len(rt.Tools))
	}
}

func TestBaseChain_MergeNamespaces_EmptyChildOverridesParent(
	t *testing.T,
) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"_base": {
			Tools: []domain.Namespace{"github.com/org/tool"},
			Lifecycle: domain.TargetLifecycle{
				Install:   step.StepList{step.NewRunStep("install", "echo ok", false, "", true)},
				Uninstall: step.StepList{step.NewRunStep("uninstall", "echo bye", false, "", true)},
			},
		},
		"linux/*": {
			Base:      "_base",
			Tools:     []domain.Namespace{},
			Lifecycle: domain.TargetLifecycle{},
		},
	})
	rt, err := basechain.BaseChain("linux/*", targets)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rt.Tools) != 0 {
		t.Errorf("Tools = %v, want empty (child declared tools: [])", rt.Tools)
	}
}

func TestBaseChain_MergeRequirements_PartialOverride(
	t *testing.T,
) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"_base": {
			Requirements: domain.Requirement{CpuCores: 2, MemoryGB: 4, DiskGB: 10},
			Lifecycle: domain.TargetLifecycle{
				Install:   step.StepList{step.NewRunStep("install", "echo ok", false, "", true)},
				Uninstall: step.StepList{step.NewRunStep("uninstall", "echo bye", false, "", true)},
			},
		},
		"linux/*": {
			Base:         "_base",
			Requirements: domain.Requirement{DiskGB: 50},
			Lifecycle:    domain.TargetLifecycle{},
		},
	})
	rt, err := basechain.BaseChain("linux/*", targets)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rt.Requirements.CpuCores != 2 {
		t.Errorf("CpuCores = %d, want 2 (inherited from parent)", rt.Requirements.CpuCores)
	}
	if rt.Requirements.MemoryGB != 4 {
		t.Errorf("MemoryGB = %d, want 4 (inherited from parent)", rt.Requirements.MemoryGB)
	}
	if rt.Requirements.DiskGB != 50 {
		t.Errorf("DiskGB = %d, want 50 (overridden by child)", rt.Requirements.DiskGB)
	}
}

func TestBaseChain_MergeNamespaces_EmptyChildInheritsParent(
	t *testing.T,
) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"_base": {
			Services: []domain.Namespace{"github.com/org/svc"},
			Lifecycle: domain.TargetLifecycle{
				Install:   step.StepList{step.NewRunStep("install", "echo ok", false, "", true)},
				Uninstall: step.StepList{step.NewRunStep("uninstall", "echo bye", false, "", true)},
			},
		},
		"linux/*": {
			Base:      "_base",
			Services:  nil,
			Lifecycle: domain.TargetLifecycle{},
		},
	})
	rt, err := basechain.BaseChain("linux/*", targets)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rt.Services) != 1 {
		t.Errorf("Services count = %d, want 1 (inherited from parent)", len(rt.Services))
	}
}

func TestBaseChain_MergeRequirements_AllZeroChildInheritsAll(
	t *testing.T,
) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"_base": {
			Requirements: domain.Requirement{CpuCores: 4, MemoryGB: 8, DiskGB: 20},
			Lifecycle: domain.TargetLifecycle{
				Install:   step.StepList{step.NewRunStep("install", "echo ok", false, "", true)},
				Uninstall: step.StepList{step.NewRunStep("uninstall", "echo bye", false, "", true)},
			},
		},
		"linux/*": {
			Base:         "_base",
			Requirements: domain.Requirement{},
			Lifecycle:    domain.TargetLifecycle{},
		},
	})
	rt, err := basechain.BaseChain("linux/*", targets)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rt.Requirements.CpuCores != 4 {
		t.Errorf("CpuCores = %d, want 4 (inherited from parent)", rt.Requirements.CpuCores)
	}
	if rt.Requirements.MemoryGB != 8 {
		t.Errorf("MemoryGB = %d, want 8 (inherited from parent)", rt.Requirements.MemoryGB)
	}
	if rt.Requirements.DiskGB != 20 {
		t.Errorf("DiskGB = %d, want 20 (inherited from parent)", rt.Requirements.DiskGB)
	}
}

func TestBaseChain_BaseInheritance_OmittedChildLifecycle(
	t *testing.T,
) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"_base": {
			Lifecycle: domain.TargetLifecycle{
				Install: step.StepList{
					step.NewRunStep("base install", "echo base-install", false, "30s", false),
				},
				Execute: step.StepList{
					step.NewRunStep("base execute", "echo base-execute", false, "30s", false),
				},
			},
		},
		"linux/*": {
			Base: "_base",
			Lifecycle: domain.TargetLifecycle{
				Install: step.StepList{
					step.NewRunStep("child install", "echo child-install", false, "30s", false),
				},
				Execute: nil,
			},
		},
	})

	result, err := basechain.BaseChain("linux/*", targets)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result.Lifecycle.Execute) == 0 {
		t.Fatal("expected inherited execute steps from _base, got none")
	}
	if len(result.Lifecycle.Install) == 0 {
		t.Fatal("expected child install steps, got none")
	}
	installCmd := result.Lifecycle.Install[0].(step.RunStep).Command.Default
	if installCmd != "echo child-install" {
		t.Fatalf("expected child install, got %q", installCmd)
	}
	execCmd := result.Lifecycle.Execute[0].(step.RunStep).Command.Default
	if execCmd != "echo base-execute" {
		t.Fatalf("expected base execute, got %q", execCmd)
	}
}

func TestBaseChain_MergeExpose_ChildInheritsParent(
	t *testing.T,
) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"_base": {
			Expose: domain.Expose{
				CLI: []domain.ExposeEntry{
					{Name: "mytool", Path: "${INSTALL_PATH}/bin/mytool"},
				},
			},
			Lifecycle: domain.TargetLifecycle{
				Install:   step.StepList{step.NewRunStep("install", "echo ok", false, "", true)},
				Uninstall: step.StepList{step.NewRunStep("uninstall", "echo bye", false, "", true)},
			},
		},
		"linux/*": {
			Base:      "_base",
			Lifecycle: domain.TargetLifecycle{},
		},
	})
	rt, err := basechain.BaseChain("linux/*", targets)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rt.Expose.CLI) != 1 || rt.Expose.CLI[0].Name != "mytool" {
		t.Fatalf("Expose.CLI = %v, want inherited entry from parent", rt.Expose.CLI)
	}
}

func TestBaseChain_MergeExpose_ChildReplacesParent(
	t *testing.T,
) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"_base": {
			Expose: domain.Expose{
				CLI: []domain.ExposeEntry{
					{Name: "basetool", Path: "${INSTALL_PATH}/bin/basetool"},
				},
			},
			Lifecycle: domain.TargetLifecycle{
				Install:   step.StepList{step.NewRunStep("install", "echo ok", false, "", true)},
				Uninstall: step.StepList{step.NewRunStep("uninstall", "echo bye", false, "", true)},
			},
		},
		"linux/*": {
			Base: "_base",
			Expose: domain.Expose{
				CLI: []domain.ExposeEntry{
					{Name: "childtool", Path: "${INSTALL_PATH}/bin/childtool"},
				},
			},
			Lifecycle: domain.TargetLifecycle{},
		},
	})
	rt, err := basechain.BaseChain("linux/*", targets)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rt.Expose.CLI) != 1 || rt.Expose.CLI[0].Name != "childtool" {
		t.Fatalf("Expose.CLI = %v, want only childtool (child replaces parent)", rt.Expose.CLI)
	}
}

func TestBaseChain_MergeExpose_EmptyChildOverridesParent(
	t *testing.T,
) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"_base": {
			Expose: domain.Expose{
				CLI: []domain.ExposeEntry{
					{Name: "basetool", Path: "${INSTALL_PATH}/bin/basetool"},
				},
			},
			Lifecycle: domain.TargetLifecycle{
				Install:   step.StepList{step.NewRunStep("install", "echo ok", false, "", true)},
				Uninstall: step.StepList{step.NewRunStep("uninstall", "echo bye", false, "", true)},
			},
		},
		"linux/*": {
			Base:      "_base",
			Expose:    domain.Expose{CLI: []domain.ExposeEntry{}},
			Lifecycle: domain.TargetLifecycle{},
		},
	})
	rt, err := basechain.BaseChain("linux/*", targets)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rt.Expose.CLI) != 0 {
		t.Fatalf("Expose.CLI = %v, want empty (child declared cli: [])", rt.Expose.CLI)
	}
}

func TestBaseChain_MethodOrder_BaseFirst(
	t *testing.T,
) {
	targets := makeTargets(map[string]models.PrecompiledTarget{
		"_base":   {MethodOrder: []string{"zip", "backup"}},
		"_middle": {Base: "_base", MethodOrder: []string{"seed", "backup"}},
		"linux/*": {Base: "_middle", MethodOrder: []string{"zip", "audit"}},
	})

	rt, err := basechain.BaseChain("linux/*", targets)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := []string{"zip", "backup", "seed", "audit"}
	if !slices.Equal(rt.MethodOrder, want) {
		t.Fatalf("MethodOrder = %v, want %v", rt.MethodOrder, want)
	}
}
