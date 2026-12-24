package steplist_test

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/translator/arrow/v0/internal/steplist"
)

func TestStepList_AmbiguousFieldOSArch_ReturnsError(
	t *testing.T,
) {
	install := step.NewRunStep("install", "", false, "", true)
	install.Command = step.Overrideable[string]{
		OSArch: map[string]string{
			"linux/*": "echo by-os",
			"*/amd64": "echo by-arch",
		},
	}

	_, err := steplist.StepList(step.StepList{install}, domain.OSLinuxAMD64)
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

func TestStepList_DependenciesStep_PassesThroughUnchanged(
	t *testing.T,
) {
	steps := step.StepList{
		step.NewDependenciesStep("deps"),
		step.NewRunStep("install", "echo ok", false, "", true),
	}

	resolved, err := steplist.StepList(steps, domain.OSLinuxAMD64)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if _, ok := resolved[0].(step.DependenciesStep); !ok {
		t.Fatalf("expected a dependencies step, got %T", resolved[0])
	}
}

func tieKeysMatch(
	gotKey1 string,
	gotKey2 string,
	wantA string,
	wantB string,
) bool {
	return (gotKey1 == wantA && gotKey2 == wantB) || (gotKey1 == wantB && gotKey2 == wantA)
}

func TestStepList_OverrideableResolution(
	t *testing.T,
) {
	cmd := step.Overrideable[string]{
		Default: "default-cmd",
		OSArch: map[string]string{
			"linux/amd64": "amd64-cmd",
		},
	}
	steps := step.StepList{
		step.RunStep{
			Command:  cmd,
			Elevated: step.Overrideable[bool]{Default: false},
			Timeout:  step.Overrideable[string]{Default: ""},
		},
	}

	rt, err := steplist.StepList(steps, domain.OSLinuxAMD64)
	if err != nil {
		t.Fatalf("linux/amd64: unexpected error: %v", err)
	}
	got := rt[0].(step.RunStep).Command.Default
	if got != "amd64-cmd" {
		t.Fatalf("linux/amd64: expected amd64-cmd, got %q", got)
	}

	rt2, err := steplist.StepList(steps, domain.OSLinuxARM64)
	if err != nil {
		t.Fatalf("linux/arm64: unexpected error: %v", err)
	}
	got2 := rt2[0].(step.RunStep).Command.Default
	if got2 != "default-cmd" {
		t.Fatalf("linux/arm64: expected default-cmd, got %q", got2)
	}
}

type fromToKind struct {
	name  string
	build func(from, to step.Overrideable[string]) step.Step
	from  func(step.Step) string
}

func fromToSteps() []fromToKind {
	return []fromToKind{
		{
			name:  "extract",
			build: func(from, to step.Overrideable[string]) step.Step { return step.ExtractStep{From: from, To: to} },
			from:  func(s step.Step) string { return s.(step.ExtractStep).From.Default },
		},
		{
			name:  "portable",
			build: func(from, to step.Overrideable[string]) step.Step { return step.PortableStep{From: from, To: to} },
			from:  func(s step.Step) string { return s.(step.PortableStep).From.Default },
		},
	}
}

func TestStepList_FromTo_OverrideableResolution(
	t *testing.T,
) {
	for _, tc := range fromToSteps() {
		t.Run(tc.name, func(t *testing.T) {
			from := step.Overrideable[string]{
				Default: "./default",
				OSArch:  map[string]string{"linux/amd64": "./linux-amd64"},
			}
			steps := step.StepList{tc.build(from, step.Overrideable[string]{Default: "./"})}

			requireFrom(t, tc, steps, domain.OSLinuxAMD64, "./linux-amd64")
			requireFrom(t, tc, steps, domain.OSLinuxARM64, "./default")
		})
	}
}

func requireFrom(
	t *testing.T,
	kind fromToKind,
	steps step.StepList,
	os domain.OS,
	want string,
) {
	t.Helper()
	resolved, err := steplist.StepList(steps, os)
	if err != nil {
		t.Fatalf("%s: unexpected error: %v", os, err)
	}
	if got := kind.from(resolved[0]); got != want {
		t.Fatalf("%s: expected %s, got %q", os, want, got)
	}
}

func TestStepList_FromTo_AmbiguousOSArch_ReturnsError(
	t *testing.T,
) {
	for _, tc := range fromToSteps() {
		t.Run(tc.name, func(t *testing.T) {
			to := step.Overrideable[string]{OSArch: map[string]string{"linux/*": "./by-os/", "*/amd64": "./by-arch/"}}
			steps := step.StepList{tc.build(step.Overrideable[string]{Default: "./in"}, to)}

			_, err := steplist.StepList(steps, domain.OSLinuxAMD64)

			requireTie(t, err, "linux/*", "*/amd64")
		})
	}
}

func requireTie(
	t *testing.T,
	err error,
	wantA string,
	wantB string,
) {
	t.Helper()
	var ambig *models.AmbiguousTargetError
	if !errors.As(err, &ambig) {
		t.Fatalf("expected *AmbiguousTargetError for tied OSArch keys, got %v", err)
	}
	if !tieKeysMatch(ambig.Key1, ambig.Key2, wantA, wantB) {
		t.Errorf("tied keys = %q, %q, want %s and %s in either order", ambig.Key1, ambig.Key2, wantA, wantB)
	}
}

func TestStepList_EveryField_AmbiguousOSArch_NamesTheField(
	t *testing.T,
) {
	tied := step.Overrideable[string]{OSArch: map[string]string{"linux/*": "a", "*/amd64": "b"}}
	tiedSignal := step.Overrideable[step.SignalKind]{OSArch: map[string]step.SignalKind{"linux/*": "TERM", "*/amd64": "KILL"}}
	tiedFlag := step.Overrideable[bool]{OSArch: map[string]bool{"linux/*": true, "*/amd64": false}}

	testCases := []struct {
		name string
		step step.Step
	}{
		{name: "command", step: &step.RunStep{Command: tied}},
		{name: "elevated", step: &step.RunStep{Elevated: tiedFlag}},
		{name: "timeout", step: &step.RunStep{Timeout: tied}},
		{name: "url", step: &step.FetchStep{URL: tied}},
		{name: "to", step: &step.FetchStep{To: tied}},
		{name: "checksum", step: &step.FetchStep{Checksum: tied}},
		{name: "timeout", step: &step.FetchStep{Timeout: tied}},
		{name: "from", step: &step.ExtractStep{From: tied}},
		{name: "timeout", step: &step.PortableStep{Timeout: tied}},
		{name: "signal", step: &step.SignalStep{Signal: tiedSignal}},
		{name: "timeout", step: &step.SignalStep{Timeout: tied}},
	}

	for _, tc := range testCases {
		t.Run(fmt.Sprintf("%T %s", tc.step, tc.name), func(t *testing.T) {
			_, err := steplist.StepList(step.StepList{tc.step}, domain.OSLinuxAMD64)
			require.ErrorContains(t, err, ": "+tc.name+": ")
		})
	}
}

func TestStepList_ResolvedFieldsKeepOnlyTheChosenValue(
	t *testing.T,
) {
	perOS := func(value string) step.Overrideable[string] {
		return step.Overrideable[string]{Default: "default", OSArch: map[string]string{"linux/*": value}}
	}
	chosen := func(value string) step.Overrideable[string] {
		return step.Overrideable[string]{Default: value}
	}

	signalPerOS := step.Overrideable[step.SignalKind]{Default: "KILL", OSArch: map[string]step.SignalKind{"linux/*": "TERM"}}

	resolved, err := steplist.StepList(step.StepList{
		step.FetchStep{URL: perOS("url"), To: perOS("to"), Checksum: perOS("sum"), Timeout: perOS("1s")},
		step.SignalStep{Signal: signalPerOS, Timeout: perOS("2s")},
	}, domain.OSLinuxAMD64)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := step.StepList{
		step.FetchStep{URL: chosen("url"), To: chosen("to"), Checksum: chosen("sum"), Timeout: chosen("1s")},
		step.SignalStep{Signal: step.Overrideable[step.SignalKind]{Default: "TERM"}, Timeout: chosen("2s")},
	}
	if !reflect.DeepEqual(resolved, want) {
		t.Fatalf("resolved = %+v, want %+v", resolved, want)
	}
}

func TestStepList_NotDeclared_StaysNil(
	t *testing.T,
) {
	resolved, err := steplist.StepList(nil, domain.OSLinuxAMD64)
	if err != nil || resolved != nil {
		t.Fatalf("StepList(nil) = %v, %v, want nil, nil", resolved, err)
	}
}
