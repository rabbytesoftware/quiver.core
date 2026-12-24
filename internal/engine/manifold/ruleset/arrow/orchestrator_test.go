package arrow

import (
	"context"
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/arrow/internal/extensionrule"
)

func TestAllPrecompile_ReturnsAllRules(t *testing.T) {
	rules := AllPrecompile()
	if len(rules) == 0 {
		t.Fatal("expected AllPrecompile() to return at least one rule")
	}
	for _, r := range rules {
		if r.Name() == "" {
			t.Fatalf("precompile rule has empty name: %T", r)
		}
	}
}

func TestAllCompiled_ReturnsAllRules(t *testing.T) {
	rules := AllCompiled()
	if len(rules) == 0 {
		t.Fatal("expected AllCompiled() to return at least one rule")
	}
	for _, r := range rules {
		if r.Name() == "" {
			t.Fatalf("compiled rule has empty name: %T", r)
		}
	}
}

func TestPrecompileRuleNames(
	t *testing.T,
) {
	cases := []struct {
		rule PrecompileRule
		want string
	}{
		{MetadataRule{}, "metadata"},
		{VariablesRule{}, "variables"},
		{NetbridgeRule{}, "netbridge"},
		{BaseIntegrityRule{}, "base_integrity"},
		{OverrideableKeysRule{}, "overrideable_keys"},
		{OverrideableCoverageRule{}, "overrideable_coverage"},
		{extensionrule.ShapeRule{}, "extension_shape"},
		{extensionrule.WildcardRule{}, "extension_wildcard"},
	}
	for _, tc := range cases {
		if got := tc.rule.Name(); got != tc.want {
			t.Errorf("%T.Name() = %q, want %q", tc.rule, got, tc.want)
		}
	}
}

func TestCompiledRuleNames(
	t *testing.T,
) {
	cases := []struct {
		rule CompiledRule
		want string
	}{
		{ToolsServicesRule{}, "tools_services"},
		{ExportStaticRule{}, "export_static"},
		{VariableRefsRule{}, "variable_refs"},
		{ServicePackageRule{}, "service_package"},
		{LifecyclePairsRule{}, "lifecycle_pairs"},
		{TimeoutFormatRule{}, "timeout_format"},
		{MethodStatesRule{}, "method_states"},
		{ExposeEntriesRule{}, "expose_entries"},
		{extensionrule.ForbiddenRule{}, "extension_forbidden"},
	}
	for _, tc := range cases {
		if got := tc.rule.Name(); got != tc.want {
			t.Errorf("%T.Name() = %q, want %q", tc.rule, got, tc.want)
		}
	}
}

func TestRunPrecompile_ValidManifest_ReturnsNil(t *testing.T) {
	m := &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "test.arrow"}}
	err := RunPrecompile(context.Background(), m, map[string]models.PrecompiledTarget{})
	if err != nil {
		t.Fatalf("expected nil for valid manifest, got: %v", err)
	}
}

func TestRunCompiled_ValidManifest_ReturnsNil(t *testing.T) {
	m := &domain.Arrow{
		Targets: map[domain.OS]domain.Target{
			domain.OSLinuxAMD64: {
				Lifecycle: domain.TargetLifecycle{
					Install: step.StepList{
						step.NewRunStep("install", "echo ok", false, "10s", true),
					},
					Uninstall: step.StepList{
						step.NewRunStep("uninstall", "echo ok", false, "10s", false),
					},
				},
			},
		},
	}
	err := RunCompiled(context.Background(), m)
	if err != nil {
		t.Fatalf("expected nil for valid manifest, got: %v", err)
	}
}

func TestRunPrecompile_InvalidManifest_ReturnsError(t *testing.T) {
	m := &domain.Arrow{
		Variables: []domain.Variable{
			{Name: ""},
		},
	}
	err := RunPrecompile(context.Background(), m, map[string]models.PrecompiledTarget{})
	if err == nil {
		t.Fatal("expected error for invalid manifest, got nil")
	}
}

func TestRunCompiled_InvalidManifest_ReturnsError(t *testing.T) {
	m := &domain.Arrow{
		Targets: map[domain.OS]domain.Target{
			domain.OSLinuxAMD64: {
				Exports: map[string]string{
					"PATH": "${SOME_VAR}/bin",
				},
			},
		},
	}
	err := RunCompiled(context.Background(), m)
	if err == nil {
		t.Fatal("expected error for manifest with variable ref in export, got nil")
	}
}
