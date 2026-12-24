package parser_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/compiler"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/internal/parser"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/translator"
	v0 "github.com/rabbytesoftware/quiver.core/internal/engine/manifold/translator/arrow/v0"
)

type stubTranslator struct {
	arrowErr      error
	arrow         *domain.Arrow
	precompiled   map[string]models.PrecompiledTarget
	quiverErr     error
	quiver        *domain.Collection
	quiverEntries []domain.CollectionArrowEntry
	readme        string
	readmeOK      bool
}

func (s *stubTranslator) Arrow(
	data []byte,
) (translator.Module, error) {
	if s.arrowErr != nil {
		return translator.Module{}, s.arrowErr
	}
	return translator.Module{
		Manifest:    s.arrow,
		Precompiled: s.precompiled,
		Selector:    v0.New().Selector(),
	}, nil
}

func (s *stubTranslator) Collection(
	data []byte,
) (translator.CollectionModule, error) {
	if s.quiverErr != nil {
		return translator.CollectionModule{}, s.quiverErr
	}
	var manifest domain.Collection
	if s.quiver != nil {
		manifest = *s.quiver
	}
	return translator.CollectionModule{Manifest: manifest, Entries: s.quiverEntries}, nil
}

func (s *stubTranslator) ReadSchemaInfo(
	data []byte,
) (*translator.ManifestInfo, error) {
	return nil, nil
}

func (s *stubTranslator) ExtractReadme(
	data []byte,
) (string, bool) {
	return s.readme, s.readmeOK
}

func TestParser_Arrow_TranslatorError(
	t *testing.T,
) {
	translateErr := errors.New("bad yaml")
	m := parser.New(&stubTranslator{arrowErr: translateErr}, compiler.New(), ruleset.New())
	_, err := m.Arrow([]byte("bad yaml"))
	if !errors.Is(err, translateErr) {
		t.Fatalf("expected translateErr, got %v", err)
	}
	if !errors.Is(err, parser.ErrInvalidManifest) {
		t.Fatalf("expected ErrInvalidManifest, got %v", err)
	}
}

func TestParser_Arrow_RuleError_ReturnsStructuredErrors(
	t *testing.T,
) {
	precompiled := map[string]models.PrecompiledTarget{
		"*": {
			Lifecycle: domain.TargetLifecycle{
				Install: step.StepList{
					step.NewRunStep("Install", "install.sh", false, "", true),
				},
			},
		},
	}
	invalidManifest := &domain.Arrow{}
	m := parser.New(&stubTranslator{arrow: invalidManifest, precompiled: precompiled}, compiler.New(), ruleset.New())
	_, err := m.Arrow([]byte("any"))
	if err == nil {
		t.Fatal("expected assembler error")
	}
	var asmErrs ruleset.RuleErrors
	if !errors.As(err, &asmErrs) {
		t.Fatalf("expected RuleErrors, got %T: %v", err, err)
	}
	if !errors.Is(err, parser.ErrInvalidManifest) {
		t.Fatalf("expected ErrInvalidManifest, got %v", err)
	}
}

func TestParser_Arrow_ValidManifest_ReturnsManifest(
	t *testing.T,
) {
	precompiled := map[string]models.PrecompiledTarget{
		"*": {
			Lifecycle: domain.TargetLifecycle{
				Install: step.StepList{
					step.NewRunStep("install", "echo ok", false, "10s", true),
				},
				Uninstall: step.StepList{
					step.NewRunStep("uninstall", "echo bye", false, "10s", true),
				},
			},
		},
	}
	validManifest := &domain.Arrow{
		ArrowMeta: domain.ArrowMeta{
			Name: "my-arrow",
		},
	}
	m := parser.New(&stubTranslator{arrow: validManifest, precompiled: precompiled}, compiler.New(), ruleset.New())
	result, err := m.Arrow([]byte("any"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Name != "my-arrow" {
		t.Errorf("Name = %q, want my-arrow", result.Name)
	}
}

func TestParser_Arrow_ExtractsReadme(
	t *testing.T,
) {
	precompiled := map[string]models.PrecompiledTarget{
		"*": {
			Lifecycle: domain.TargetLifecycle{
				Install:   step.StepList{step.NewRunStep("install", "echo ok", false, "10s", true)},
				Uninstall: step.StepList{step.NewRunStep("uninstall", "echo bye", false, "10s", true)},
			},
		},
	}
	validManifest := &domain.Arrow{
		ArrowMeta: domain.ArrowMeta{Name: "my-arrow"},
	}
	m := parser.New(&stubTranslator{arrow: validManifest, precompiled: precompiled, readme: "# Docs", readmeOK: true}, compiler.New(), ruleset.New())
	result, err := m.Arrow([]byte("any"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Readme != "# Docs" {
		t.Errorf("Readme = %q, want %q", result.Readme, "# Docs")
	}
}

func TestParser_Arrow_NoReadme_LeavesFieldEmpty(
	t *testing.T,
) {
	precompiled := map[string]models.PrecompiledTarget{
		"*": {
			Lifecycle: domain.TargetLifecycle{
				Install:   step.StepList{step.NewRunStep("install", "echo ok", false, "10s", true)},
				Uninstall: step.StepList{step.NewRunStep("uninstall", "echo bye", false, "10s", true)},
			},
		},
	}
	validManifest := &domain.Arrow{
		ArrowMeta: domain.ArrowMeta{Name: "my-arrow"},
	}
	m := parser.New(&stubTranslator{arrow: validManifest, precompiled: precompiled}, compiler.New(), ruleset.New())
	result, err := m.Arrow([]byte("any"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Readme != "" {
		t.Errorf("Readme = %q, want empty", result.Readme)
	}
}

func TestParser_Arrow_PostCompileValidationError(
	t *testing.T,
) {
	precompiled := map[string]models.PrecompiledTarget{
		"*": {
			Lifecycle: domain.TargetLifecycle{
				Install: step.StepList{
					step.NewRunStep("install", "echo ok", false, "10s", true),
				},
				Uninstall: step.StepList{
					step.NewRunStep("uninstall", "echo bye", false, "10s", true),
				},
			},
		},
	}
	validManifest := &domain.Arrow{
		ArrowMeta: domain.ArrowMeta{
			Name: "my-arrow",
		},
	}
	stubRuleset := &stubRuleset{postCompileErr: errors.New("post-compile validation failed")}
	m := parser.New(&stubTranslator{arrow: validManifest, precompiled: precompiled}, compiler.New(), stubRuleset)
	_, err := m.Arrow([]byte("any"))
	if err == nil {
		t.Fatal("expected error for post-compile validation failure")
	}
	if !errors.Is(err, parser.ErrInvalidManifest) {
		t.Fatalf("expected ErrInvalidManifest, got %v", err)
	}
}

type stubRuleset struct {
	precompileErr  error
	postCompileErr error
	quiverErr      error
}

func (s *stubRuleset) ValidatePrecompile(
	m *domain.Arrow,
	p map[string]models.PrecompiledTarget,
) error {
	return s.precompileErr
}

func (s *stubRuleset) ValidateCompiled(
	m *domain.Arrow,
) error {
	return s.postCompileErr
}

func (s *stubRuleset) ValidateCollection(
	m *domain.Collection,
) error {
	return s.quiverErr
}

func (s *stubRuleset) ValidateCollectionEntries(
	entries []domain.CollectionArrowEntry,
) error {
	return nil
}

func TestParser_Arrow_CompileError(
	t *testing.T,
) {
	precompiled := map[string]models.PrecompiledTarget{
		"*": {
			Lifecycle: domain.TargetLifecycle{
				Install: step.StepList{
					step.NewRunStep("install", "echo ok", false, "10s", true),
				},
				Uninstall: step.StepList{
					step.NewRunStep("uninstall", "echo bye", false, "10s", true),
				},
			},
		},
	}
	validManifest := &domain.Arrow{
		ArrowMeta: domain.ArrowMeta{
			Name: "my-arrow",
		},
	}
	compileErr := errors.New("compile failed")
	m := parser.New(&stubTranslator{arrow: validManifest, precompiled: precompiled}, &stubCompiler{err: compileErr}, ruleset.New())
	_, err := m.Arrow([]byte("any"))
	if !errors.Is(err, compileErr) {
		t.Fatalf("expected compile error, got %v", err)
	}
	if !errors.Is(err, parser.ErrInvalidManifest) {
		t.Fatalf("expected ErrInvalidManifest, got %v", err)
	}
}

type stubCompiler struct {
	err error
}

func (s *stubCompiler) Compile(
	_ *domain.Arrow,
	_ map[string]models.PrecompiledTarget,
	_ models.Selector,
) error {
	return s.err
}

func TestParser_Collection_DeriveLocalArrowNamespace(
	t *testing.T,
) {
	m := parser.New(&stubTranslator{
		quiver: &domain.Collection{
			Meta: domain.CollectionMeta{Name: "Gaming", Description: "desc"},
		},
		quiverEntries: []domain.CollectionArrowEntry{
			{Path: "servers/cs2"},
		},
	}, compiler.New(), ruleset.New())
	ns := domain.Namespace("github.com/char2cs/gaming.quiver")
	manifest, err := m.Collection([]byte("any"), ns)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(manifest.Arrows) != 1 {
		t.Fatalf("expected 1 arrow, got %d", len(manifest.Arrows))
	}
	want := domain.Namespace("github.com/char2cs/gaming.quiver/cs2")
	if manifest.Arrows[0].Namespace != want {
		t.Errorf("Namespace = %q, want %q", manifest.Arrows[0].Namespace, want)
	}
}

func TestParser_Collection_ExternalArrowPassthrough(
	t *testing.T,
) {
	m := parser.New(&stubTranslator{
		quiver: &domain.Collection{
			Meta: domain.CollectionMeta{Name: "Gaming", Description: "desc"},
		},
		quiverEntries: []domain.CollectionArrowEntry{
			{Namespace: "github.com/other/pkg"},
		},
	}, compiler.New(), ruleset.New())
	manifest, err := m.Collection([]byte("any"), domain.Namespace("github.com/char2cs/gaming.quiver"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(manifest.Arrows) != 1 {
		t.Fatalf("expected 1 arrow, got %d", len(manifest.Arrows))
	}
	want := domain.Namespace("github.com/other/pkg")
	if manifest.Arrows[0].Namespace != want {
		t.Errorf("Namespace = %q, want %q", manifest.Arrows[0].Namespace, want)
	}
}

func TestParser_Collection_MixedLocalAndExternal(
	t *testing.T,
) {
	m := parser.New(&stubTranslator{
		quiver: &domain.Collection{
			Meta: domain.CollectionMeta{Name: "Gaming", Description: "desc"},
		},
		quiverEntries: []domain.CollectionArrowEntry{
			{Path: "servers/cs2"},
			{Namespace: "github.com/other/pkg"},
		},
	}, compiler.New(), ruleset.New())
	manifest, err := m.Collection([]byte("any"), domain.Namespace("github.com/char2cs/gaming.quiver"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(manifest.Arrows) != 2 {
		t.Fatalf("expected 2 arrows, got %d", len(manifest.Arrows))
	}
	if manifest.Arrows[0].Namespace != "github.com/char2cs/gaming.quiver/cs2" {
		t.Errorf("arrow[0] Namespace = %q, want github.com/char2cs/gaming.quiver/cs2", manifest.Arrows[0].Namespace)
	}
	if manifest.Arrows[1].Namespace != "github.com/other/pkg" {
		t.Errorf("arrow[1] Namespace = %q, want github.com/other/pkg", manifest.Arrows[1].Namespace)
	}
}

func TestParser_Collection_ValidateCollectionError_MissingName(
	t *testing.T,
) {
	m := parser.New(&stubTranslator{
		quiver: &domain.Collection{
			Meta: domain.CollectionMeta{Description: "desc"},
		},
	}, compiler.New(), ruleset.New())
	_, err := m.Collection([]byte("any"), domain.Namespace("github.com/char2cs/gaming.quiver"))
	if err == nil {
		t.Fatal("expected error for missing name")
	}
}

func TestParser_Collection_ValidateCollectionError_DuplicateArrows(
	t *testing.T,
) {
	m := parser.New(&stubTranslator{
		quiver: &domain.Collection{
			Meta: domain.CollectionMeta{Name: "Gaming", Description: "desc"},
		},
		quiverEntries: []domain.CollectionArrowEntry{
			{Path: "arrows/cs2"},
			{Path: "other/cs2"},
		},
	}, compiler.New(), ruleset.New())
	_, err := m.Collection([]byte("any"), domain.Namespace("github.com/char2cs/gaming.quiver"))
	if err == nil {
		t.Fatal("expected error for duplicate arrow namespaces")
	}
}

func TestParser_Collection_BothPathAndNamespaceSet_ReturnsError(
	t *testing.T,
) {
	m := parser.New(&stubTranslator{
		quiver: &domain.Collection{
			Meta: domain.CollectionMeta{Name: "Gaming", Description: "desc"},
		},
		quiverEntries: []domain.CollectionArrowEntry{
			{Path: "servers/cs2", Namespace: "github.com/other/pkg"},
		},
	}, compiler.New(), ruleset.New())
	_, err := m.Collection([]byte("any"), domain.Namespace("github.com/char2cs/gaming.quiver"))
	if err == nil {
		t.Fatal("expected error when both path and namespace are set")
	}
}

func TestParser_Collection_TranslatorError(
	t *testing.T,
) {
	translateErr := errors.New("quiver translator failed")
	m := parser.New(&stubTranslator{quiverErr: translateErr}, compiler.New(), ruleset.New())
	_, err := m.Collection([]byte("bad"), domain.Namespace("github.com/char2cs/gaming.quiver"))
	if !errors.Is(err, translateErr) {
		t.Fatalf("expected translateErr, got %v", err)
	}
}

func TestParser_Collection_VersionedNamespace_LocalArrowInheritsRef(
	t *testing.T,
) {
	m := parser.New(&stubTranslator{
		quiver: &domain.Collection{
			Meta: domain.CollectionMeta{Name: "Gaming", Description: "desc"},
		},
		quiverEntries: []domain.CollectionArrowEntry{
			{Path: "servers/cs2"},
		},
	}, compiler.New(), ruleset.New())
	ns := domain.Namespace("github.com/char2cs/gaming.quiver@v1.2.3")
	manifest, err := m.Collection([]byte("any"), ns)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := domain.Namespace("github.com/char2cs/gaming.quiver/cs2@v1.2.3")
	if manifest.Arrows[0].Namespace != want {
		t.Errorf("Namespace = %q, want %q", manifest.Arrows[0].Namespace, want)
	}
}

func TestParser_Collection_AuthoredPathRefIsReplacedByTheCollectionRef(
	t *testing.T,
) {
	testCases := []struct {
		name       string
		collection string
		want       domain.Namespace
	}{
		{
			name:       "collection carries a ref",
			collection: "github.com/char2cs/gaming.quiver@v2.0.0",
			want:       "github.com/char2cs/gaming.quiver/cs2@v2.0.0",
		},
		{
			name:       "collection is refless",
			collection: "github.com/char2cs/gaming.quiver",
			want:       "github.com/char2cs/gaming.quiver/cs2",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			m := parser.New(&stubTranslator{
				quiver: &domain.Collection{
					Meta: domain.CollectionMeta{Name: "Gaming", Description: "desc"},
				},
				quiverEntries: []domain.CollectionArrowEntry{
					{Path: "servers/cs2@v1.0.0"},
				},
			}, compiler.New(), ruleset.New())
			manifest, err := m.Collection([]byte("any"), domain.Namespace(tc.collection))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if manifest.Arrows[0].Namespace != tc.want {
				t.Errorf("Namespace = %q, want %q", manifest.Arrows[0].Namespace, tc.want)
			}
		})
	}
}

func TestParser_Collection_ReflessNamespace_LocalArrowStaysRefless(
	t *testing.T,
) {
	m := parser.New(&stubTranslator{
		quiver: &domain.Collection{
			Meta: domain.CollectionMeta{Name: "Gaming", Description: "desc"},
		},
		quiverEntries: []domain.CollectionArrowEntry{
			{Path: "servers/cs2"},
		},
	}, compiler.New(), ruleset.New())
	manifest, err := m.Collection([]byte("any"), domain.Namespace("validation.dummy/collection"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := domain.Namespace("validation.dummy/collection/cs2")
	if manifest.Arrows[0].Namespace != want {
		t.Errorf("Namespace = %q, want %q", manifest.Arrows[0].Namespace, want)
	}
}

func TestParser_Collection_PathWithNoSegment_ReturnsError(
	t *testing.T,
) {
	m := parser.New(&stubTranslator{
		quiver: &domain.Collection{
			Meta: domain.CollectionMeta{Name: "Gaming", Description: "desc"},
		},
		quiverEntries: []domain.CollectionArrowEntry{
			{Path: "/"},
		},
	}, compiler.New(), ruleset.New())
	_, err := m.Collection([]byte("any"), domain.Namespace("github.com/char2cs/gaming.quiver"))
	if err == nil {
		t.Fatal("expected error for a path with no namespace segment")
	}
}

func TestParser_Collection_NeitherPathNorNamespace_ReturnsError(
	t *testing.T,
) {
	m := parser.New(&stubTranslator{
		quiver: &domain.Collection{
			Meta: domain.CollectionMeta{Name: "Gaming", Description: "desc"},
		},
		quiverEntries: []domain.CollectionArrowEntry{
			{},
		},
	}, compiler.New(), ruleset.New())
	_, err := m.Collection([]byte("any"), domain.Namespace("github.com/char2cs/gaming.quiver"))
	if err == nil {
		t.Fatal("expected error when neither path nor namespace are set")
	}
}

func TestParser_Collection_IsLocal_SetCorrectly(
	t *testing.T,
) {
	m := parser.New(&stubTranslator{
		quiver: &domain.Collection{
			Meta: domain.CollectionMeta{Name: "Gaming", Description: "desc"},
		},
		quiverEntries: []domain.CollectionArrowEntry{
			{Path: "servers/cs2"},
			{Namespace: "github.com/owner/repo/arrow-a"},
		},
	}, compiler.New(), ruleset.New())
	coll, err := m.Collection([]byte("any"), domain.Namespace("github.com/char2cs/gaming.quiver"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(coll.Arrows) != 2 {
		t.Fatalf("expected 2 arrows, got %d", len(coll.Arrows))
	}
	if !coll.Arrows[0].IsLocal {
		t.Errorf("path: entry should be IsLocal=true, got false")
	}
	if coll.Arrows[1].IsLocal {
		t.Errorf("namespace: entry should be IsLocal=false, got true")
	}
}

func emptyCommandArrowYAML(
	phase string,
) []byte {
	install := `      install:
        - type: run
          command: echo installed
          title: Install
          timeout: 10s
          exit_on_failure: true
`
	if phase == "install" {
		install = ""
	}

	return []byte(`schema: "arrow@v0"
metadata:
  name: empty-command-probe
  description: test
targets:
  "*":
    lifecycle:
` + install + `      uninstall:
        - type: run
          command: echo uninstalled
          title: Uninstall
          timeout: 10s
          exit_on_failure: false
      ` + phase + `:
        - type: run
          title: detect
`)
}

func TestParser_Arrow_EmptyCommand_RejectedInPreinstalled(
	t *testing.T,
) {
	m := parser.New(translator.NewTranslator(), compiler.New(), ruleset.New())

	_, err := m.Arrow(emptyCommandArrowYAML("preinstalled"))
	if err == nil {
		t.Fatal("expected a preinstalled run step with no command to be rejected, got nil")
	}
	if !errors.Is(err, parser.ErrInvalidManifest) {
		t.Fatalf("expected ErrInvalidManifest, got: %v", err)
	}
	requireRuleOnField(t, err, "insufficient_coverage", "lifecycle.preinstalled[0].command")
}

func requireRuleOnField(
	t *testing.T,
	err error,
	rule string,
	fieldSuffix string,
) {
	t.Helper()
	var rules ruleset.RuleErrors
	if !errors.As(err, &rules) {
		t.Fatalf("expected rule errors, got: %v", err)
	}
	for _, r := range rules {
		if r.Rule == rule && strings.HasSuffix(r.Field, fieldSuffix) {
			return
		}
	}
	t.Fatalf("expected rule %q on a field ending in %q, got: %+v", rule, fieldSuffix, rules)
}

func TestParser_Arrow_EmptyCommand_RejectedInInstall(
	t *testing.T,
) {
	m := parser.New(translator.NewTranslator(), compiler.New(), ruleset.New())

	_, err := m.Arrow(emptyCommandArrowYAML("install"))
	if err == nil {
		t.Fatal("expected an install run step with no command to be rejected, got nil")
	}
	if !errors.Is(err, parser.ErrInvalidManifest) {
		t.Fatalf("expected ErrInvalidManifest, got: %v", err)
	}
	requireRuleOnField(t, err, "insufficient_coverage", "lifecycle.install[0].command")
}

func globKeyArrowYAML() []byte {
	return []byte(`schema: "arrow@v0"
metadata:
  name: glob-key-resolution
  description: test
targets:
  "*":
    exports:
      BIN:
        "linux/*": /usr/bin/foo
        "darwin/*": /usr/local/bin/foo
        "windows/*": C:\foo.exe
    lifecycle:
      install:
        - type: run
          title: Install
          timeout: 10s
          command:
            "linux/*": echo linux
            "darwin/*": echo darwin
            "windows/*": .\install.exe
      uninstall:
        - type: run
          command: echo bye
          title: Uninstall
          timeout: 10s
`)
}

func TestParser_Arrow_StepFieldGlobKey_ResolvesPerOS(
	t *testing.T,
) {
	m := parser.New(translator.NewTranslator(), compiler.New(), ruleset.New())
	arrow, err := m.Arrow(globKeyArrowYAML())
	if err != nil {
		t.Fatalf("a glob-only field satisfies the coverage rule, so this must parse: %v", err)
	}

	want := map[domain.OS]string{
		domain.OSWindowsAMD64: `.\install.exe`,
		domain.OSWindowsARM64: `.\install.exe`,
		domain.OSLinuxAMD64:   "echo linux",
		domain.OSLinuxARM64:   "echo linux",
		domain.OSDarwinAMD64:  "echo darwin",
		domain.OSDarwinARM64:  "echo darwin",
	}

	for os, wantCmd := range want {
		target, ok := arrow.Targets[os]
		if !ok {
			t.Fatalf("%s: the `*` target matches every OS, so one must have compiled", os)
		}
		run, ok := target.Lifecycle.Install[0].(step.RunStep)
		if !ok {
			t.Fatalf("%s: expected a run step, got %T", os, target.Lifecycle.Install[0])
		}
		if got := run.Command.Resolve(string(os)); got != wantCmd {
			t.Fatalf("%s: install command resolved to %q, want %q", os, got, wantCmd)
		}
	}
}

func TestParser_Arrow_ExportGlobKey_StillResolvesPerOS(
	t *testing.T,
) {
	m := parser.New(translator.NewTranslator(), compiler.New(), ruleset.New())
	arrow, err := m.Arrow(globKeyArrowYAML())
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	want := map[domain.OS]string{
		domain.OSWindowsAMD64: `C:\foo.exe`,
		domain.OSWindowsARM64: `C:\foo.exe`,
		domain.OSLinuxAMD64:   "/usr/bin/foo",
		domain.OSDarwinARM64:  "/usr/local/bin/foo",
	}

	for os, wantBin := range want {
		if got := arrow.Targets[os].Exports["BIN"]; got != wantBin {
			t.Fatalf("%s: export BIN resolved to %q, want %q", os, got, wantBin)
		}
	}
}

func TestParser_Arrow_StepFieldExactKey_BeatsGlob(
	t *testing.T,
) {
	y := []byte(`schema: "arrow@v0"
metadata:
  name: exact-beats-glob
  description: test
targets:
  "*":
    lifecycle:
      install:
        - type: run
          title: Install
          timeout: 10s
          command:
            default: echo default
            "*": echo star
            "windows/*": echo any-windows
            windows/arm64: echo exactly-arm64
      uninstall:
        - type: run
          command: echo bye
          title: Uninstall
          timeout: 10s
`)

	m := parser.New(translator.NewTranslator(), compiler.New(), ruleset.New())
	arrow, err := m.Arrow(y)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	want := map[domain.OS]string{
		domain.OSWindowsARM64: "echo exactly-arm64",
		domain.OSWindowsAMD64: "echo any-windows",
		domain.OSLinuxAMD64:   "echo star",
	}

	for os, wantCmd := range want {
		run, ok := arrow.Targets[os].Lifecycle.Install[0].(step.RunStep)
		if !ok {
			t.Fatalf("%s: expected a run step", os)
		}
		if got := run.Command.Resolve(string(os)); got != wantCmd {
			t.Fatalf("%s: install command resolved to %q, want %q", os, got, wantCmd)
		}
	}
}

func TestParser_Arrow_StepFieldNoMatchingKey_FallsBackToDefault(
	t *testing.T,
) {
	y := []byte(`schema: "arrow@v0"
metadata:
  name: glob-default-fallback
  description: test
targets:
  "*":
    lifecycle:
      install:
        - type: run
          title: Install
          timeout: 10s
          command:
            default: echo default
            "windows/*": echo windows
      uninstall:
        - type: run
          command: echo bye
          title: Uninstall
          timeout: 10s
`)

	m := parser.New(translator.NewTranslator(), compiler.New(), ruleset.New())
	arrow, err := m.Arrow(y)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	run, ok := arrow.Targets[domain.OSLinuxAMD64].Lifecycle.Install[0].(step.RunStep)
	if !ok {
		t.Fatalf("expected a run step")
	}
	if got := run.Command.Resolve(string(domain.OSLinuxAMD64)); got != "echo default" {
		t.Fatalf("install command resolved to %q, want the default", got)
	}
}

func TestParser_Arrow_StepFieldAmbiguousGlobKeys_Rejected(
	t *testing.T,
) {
	y := []byte(`schema: "arrow@v0"
metadata:
  name: ambiguous-step-glob
  description: test
targets:
  "*":
    lifecycle:
      install:
        - type: run
          title: Install
          timeout: 10s
          command:
            default: echo default
            "windows/*": echo by-os
            "*/amd64": echo by-arch
      uninstall:
        - type: run
          command: echo bye
          title: Uninstall
          timeout: 10s
`)

	m := parser.New(translator.NewTranslator(), compiler.New(), ruleset.New())
	_, err := m.Arrow(y)
	if err == nil {
		t.Fatal("expected windows/amd64 to be ambiguous between windows/* and */amd64")
	}
	if !errors.Is(err, parser.ErrInvalidManifest) {
		t.Fatalf("expected ErrInvalidManifest, got: %v", err)
	}
	var ambig *models.AmbiguousTargetError
	if !errors.As(err, &ambig) {
		t.Fatalf("expected *AmbiguousTargetError, got: %v", err)
	}
	if ambig.OS != string(domain.OSWindowsAMD64) {
		t.Fatalf("ambiguous OS = %q, want %q", ambig.OS, domain.OSWindowsAMD64)
	}
}

func TestParser_Arrow_ExportAmbiguousGlobKeys_StillRejected(
	t *testing.T,
) {
	y := []byte(`schema: "arrow@v0"
metadata:
  name: ambiguous-export-glob
  description: test
targets:
  "*":
    exports:
      BIN:
        default: /usr/bin/foo
        "windows/*": C:\by-os.exe
        "*/amd64": C:\by-arch.exe
    lifecycle:
      install:
        - type: run
          command: echo hi
          title: Install
          timeout: 10s
      uninstall:
        - type: run
          command: echo bye
          title: Uninstall
          timeout: 10s
`)

	m := parser.New(translator.NewTranslator(), compiler.New(), ruleset.New())
	_, err := m.Arrow(y)
	if err == nil {
		t.Fatal("expected windows/amd64 to be ambiguous between windows/* and */amd64")
	}
	if !errors.Is(err, parser.ErrInvalidManifest) {
		t.Fatalf("expected ErrInvalidManifest, got: %v", err)
	}
}

func TestParser_Arrow_FetchAndSignalGlobKeys_Resolve(
	t *testing.T,
) {
	y := []byte(`schema: "arrow@v0"
metadata:
  name: glob-all-step-types
  description: test
targets:
  "*":
    lifecycle:
      install:
        - type: fetch
          title: Fetch
          timeout: 10s
          url:
            "windows/*": https://example.com/tool-windows.zip
            "linux/*": https://example.com/tool-linux.tar.gz
            "darwin/*": https://example.com/tool-darwin.tar.gz
          to:
            "*": ${WORKDIR}/tool
      execute:
        - type: run
          command: ./tool
          title: Run
          timeout: 10s
      stop:
        - type: signal
          title: Stop
          signal:
            "windows/*": kill
            "linux/*": graceful
            "darwin/*": graceful
          timeout:
            "*": 5s
      uninstall:
        - type: run
          command: echo bye
          title: Uninstall
          timeout: 10s
`)

	m := parser.New(translator.NewTranslator(), compiler.New(), ruleset.New())
	arrow, err := m.Arrow(y)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	win := arrow.Targets[domain.OSWindowsAMD64]
	fetch, ok := win.Lifecycle.Install[0].(step.FetchStep)
	if !ok {
		t.Fatalf("expected a fetch step, got %T", win.Lifecycle.Install[0])
	}
	if got := fetch.URL.Resolve(string(domain.OSWindowsAMD64)); got != "https://example.com/tool-windows.zip" {
		t.Fatalf("fetch url resolved to %q", got)
	}
	if got := fetch.To.Resolve(string(domain.OSWindowsAMD64)); got != "${WORKDIR}/tool" {
		t.Fatalf("fetch to resolved to %q", got)
	}

	sig, ok := win.Lifecycle.Stop[0].(step.SignalStep)
	if !ok {
		t.Fatalf("expected a signal step, got %T", win.Lifecycle.Stop[0])
	}
	if got := sig.Signal.Resolve(string(domain.OSWindowsAMD64)); got != step.SignalKindKill {
		t.Fatalf("windows signal resolved to %q, want kill", got)
	}
	if got := sig.Timeout.Resolve(string(domain.OSWindowsAMD64)); got != "5s" {
		t.Fatalf("signal timeout resolved to %q", got)
	}

	lin := arrow.Targets[domain.OSLinuxAMD64]
	linSig, ok := lin.Lifecycle.Stop[0].(step.SignalStep)
	if !ok {
		t.Fatalf("expected a signal step, got %T", lin.Lifecycle.Stop[0])
	}
	if got := linSig.Signal.Resolve(string(domain.OSLinuxAMD64)); got != step.SignalKindGraceful {
		t.Fatalf("linux signal resolved to %q, want graceful", got)
	}
}

func TestParser_Arrow_MethodStepGlobKey_Resolves(
	t *testing.T,
) {
	y := []byte(`schema: "arrow@v0"
metadata:
  name: glob-method-step
  description: test
targets:
  "*":
    lifecycle:
      install:
        - type: run
          command: echo hi
          title: Install
          timeout: 10s
      uninstall:
        - type: run
          command: echo bye
          title: Uninstall
          timeout: 10s
    methods:
      backup:
        available_in: [ready]
        steps:
          - type: run
            title: Backup
            timeout: 10s
            command:
              "windows/*": .\backup.exe
              "linux/*": ./backup
              "darwin/*": ./backup
`)

	m := parser.New(translator.NewTranslator(), compiler.New(), ruleset.New())
	arrow, err := m.Arrow(y)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	run, ok := arrow.Targets[domain.OSWindowsARM64].Methods["backup"].Steps[0].(step.RunStep)
	if !ok {
		t.Fatalf("expected a run step")
	}
	if got := run.Command.Resolve(string(domain.OSWindowsARM64)); got != `.\backup.exe` {
		t.Fatalf("method step command resolved to %q", got)
	}
}

func TestParser_Collection_ExplicitAUID_OverridesLastSegment(
	t *testing.T,
) {
	m := parser.New(&stubTranslator{
		quiver: &domain.Collection{
			Meta: domain.CollectionMeta{Name: "Essentials", Description: "desc"},
		},
		quiverEntries: []domain.CollectionArrowEntry{
			{Path: "tools/legacy/runtime-binary", AUID: "appimage-runtime"},
		},
	}, compiler.New(), ruleset.New())
	ns := domain.Namespace("github.com/rabbytesoftware/quiver.essentials")
	manifest, err := m.Collection([]byte("any"), ns)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := domain.Namespace("github.com/rabbytesoftware/quiver.essentials/appimage-runtime")
	if manifest.Arrows[0].Namespace != want {
		t.Errorf("Namespace = %q, want %q", manifest.Arrows[0].Namespace, want)
	}
	if manifest.Arrows[0].SourcePath != "tools/legacy/runtime-binary" {
		t.Errorf("SourcePath = %q, want tools/legacy/runtime-binary", manifest.Arrows[0].SourcePath)
	}
}

func TestParser_Collection_SourcePath_SetForImplicitAUID(
	t *testing.T,
) {
	m := parser.New(&stubTranslator{
		quiver: &domain.Collection{
			Meta: domain.CollectionMeta{Name: "Gaming", Description: "desc"},
		},
		quiverEntries: []domain.CollectionArrowEntry{
			{Path: "servers/cs2"},
		},
	}, compiler.New(), ruleset.New())
	manifest, err := m.Collection([]byte("any"), domain.Namespace("github.com/char2cs/gaming.quiver"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if manifest.Arrows[0].SourcePath != "servers/cs2" {
		t.Errorf("SourcePath = %q, want servers/cs2", manifest.Arrows[0].SourcePath)
	}
}

func TestParser_Collection_SourcePath_EmptyForExternalArrow(
	t *testing.T,
) {
	m := parser.New(&stubTranslator{
		quiver: &domain.Collection{
			Meta: domain.CollectionMeta{Name: "Gaming", Description: "desc"},
		},
		quiverEntries: []domain.CollectionArrowEntry{
			{Namespace: "github.com/other/pkg"},
		},
	}, compiler.New(), ruleset.New())
	manifest, err := m.Collection([]byte("any"), domain.Namespace("github.com/char2cs/gaming.quiver"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if manifest.Arrows[0].SourcePath != "" {
		t.Errorf("SourcePath = %q, want empty for an external arrow", manifest.Arrows[0].SourcePath)
	}
}

func TestParser_Collection_AuthoredPathRef_StrippedFromSourcePath(
	t *testing.T,
) {
	m := parser.New(&stubTranslator{
		quiver: &domain.Collection{
			Meta: domain.CollectionMeta{Name: "Gaming", Description: "desc"},
		},
		quiverEntries: []domain.CollectionArrowEntry{
			{Path: "servers/cs2@v1.0.0"},
		},
	}, compiler.New(), ruleset.New())
	manifest, err := m.Collection([]byte("any"), domain.Namespace("github.com/char2cs/gaming.quiver@v2.0.0"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if manifest.Arrows[0].SourcePath != "servers/cs2" {
		t.Errorf("SourcePath = %q, want servers/cs2 (ref suffix stripped)", manifest.Arrows[0].SourcePath)
	}
}
