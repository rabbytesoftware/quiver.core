package assembler

import (
	"context"
	"errors"
	"testing"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/allowance"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

const (
	serverRow    = domain.Namespace("github.com/acme/server@stable")
	mapsRow      = domain.Namespace("github.com/acme/maps@stable")
	libraryRow   = domain.Namespace("github.com/acme/library@v2")
	serverFolder = "/quiver/server"
	platform     = domain.OSLinuxAMD64
)

var errDisk = errors.New("disk gone")

type household struct {
	asynx.Asynx[domainRuntime.ArrowRuntime]

	rows       map[domain.Namespace]*domain.Arrow
	state      domain.ArrowState
	parent     domain.Namespace
	parentErr  error
	runtimeErr error
	rowErr     error
	vault      *mocks.Vault
}

func newHousehold() *household {
	return &household{
		rows: map[domain.Namespace]*domain.Arrow{
			serverRow:  acceptingServer(),
			mapsRow:    mapsWith("./add ${REF}"),
			libraryRow: {Namespace: libraryRow},
		},
		state:  domain.ArrowStateReady,
		parent: serverRow,
		vault:  &mocks.Vault{WorkDirValue: serverFolder},
	}
}

func acceptingServer() *domain.Arrow {
	anything := domain.StepRule{Run: []string{
		addTool, "./add ${REF}", "./add ${ARROW_NAMESPACE}", "./add *", "./add ${IFS}", "./add ${GAME_PORT}", "./add ${REF:-x}",
	}}
	return &domain.Arrow{
		Namespace: serverRow,
		Extensions: []domain.ExtensionType{{
			Key: "extension",
			Rules: map[string]domain.StepRule{
				domain.RuleInstall: anything, domain.RuleExecute: anything, domain.RuleStop: anything,
				domain.RuleUninstall: anything, domain.RuleCustomMethods: anything,
			},
			Allow: []allowance.Allowance{allowance.Dependencies},
		}},
	}
}

func mapsWith(
	command string,
) *domain.Arrow {
	steps := domainStep.StepList{domainStep.NewRunStep("add", command, false, "", true)}
	return &domain.Arrow{
		Namespace: mapsRow,
		Extends:   &domain.Extends{Arrow: serverRow.BareNamespace(), Type: "extension"},
		Targets: map[domain.OS]domain.Target{platform: {
			Lifecycle: domain.TargetLifecycle{Install: steps, Execute: steps, Stop: steps, Uninstall: steps},
			Methods:   map[string]domain.Method{"backup": {Steps: steps}},
			Tools:     []domain.DependencyEdge{{Namespace: libraryRow}},
		}},
	}
}

func (h *household) Get(
	_ context.Context,
	_ string,
) (domainRuntime.ArrowRuntime, error) {
	return domainRuntime.ArrowRuntime{State: h.state}, h.runtimeErr
}

func (h *household) getArrow(
	_ context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	if h.rowErr != nil {
		return nil, h.rowErr
	}
	row, found := h.rows[ns]
	if !found {
		return nil, asynxModels.ErrNotFound
	}
	return row, nil
}

func (h *household) parentOf(
	context.Context,
	domain.Namespace,
) (parent domain.Namespace, linked bool, err error) {
	return h.parent, h.parent != "", h.parentErr
}

func (h *household) family() *family {
	return &family{parentOf: h.parentOf, getArrow: h.getArrow, axRuntime: h, vault: h.vault, os: platform}
}

func TestFamily_RequireFit(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		change func(h *household)
		want   error
	}{
		{"it fits", func(*household) {}, nil},
		{"the parent runs", func(h *household) { h.state = domain.ArrowStateRunning }, nil},
		{"no parent was recorded", func(h *household) { h.parent = "" }, apperrors.ErrExtensionParentMissing},
		{"the parent was uninstalled", func(h *household) { h.state = domain.ArrowStateAbsent }, apperrors.ErrExtensionParentMissing},
		{"the parent is leaving", func(h *household) { h.state = domain.ArrowStateUninstalling }, apperrors.ErrExtensionParentMissing},
		{"the parent never ran", func(h *household) { h.runtimeErr, h.state = asynxModels.ErrNotFound, "" }, apperrors.ErrExtensionParentMissing},
		{"the parent has no row", func(h *household) { delete(h.rows, serverRow) }, apperrors.ErrExtensionParentMissing},
		{"the parent takes no extensions", func(h *household) { h.rows[serverRow].Extensions = nil }, apperrors.ErrExtensionNotAccepted},
		{"the link cannot be read", func(h *household) { h.parentErr = errDisk }, errDisk},
		{"the runs cannot be read", func(h *household) { h.runtimeErr = errDisk }, errDisk},
		{"the row cannot be read", func(h *household) { h.rowErr = errDisk }, errDisk},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHousehold()
			tc.change(h)

			err := h.family().requireFit(t.Context(), mapsRow, mapsWith("./add ${REF}"))

			assert.ErrorIs(t, err, tc.want)
			assert.Equal(t, tc.want == nil, err == nil)
		})
	}
}

func TestFamily_AMissingParentIsNamed(
	t *testing.T,
) {
	h := newHousehold()
	h.parent = ""

	ofExtension := h.family().requireFit(t.Context(), mapsRow, mapsWith("./add"))
	ofOneThatWas := h.family().requireFit(t.Context(), mapsRow, &domain.Arrow{Namespace: mapsRow})

	assert.Equal(t, apperrors.NewAffectedArrows(apperrors.ErrExtensionParentMissing, []domain.Namespace{"github.com/acme/server"}), ofExtension)
	assert.Equal(t, apperrors.NewAffectedArrows(apperrors.ErrExtensionParentMissing, nil), ofOneThatWas)
}

func TestFamily_WasExtension(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		ns      domain.Namespace
		change  func(h *household)
		want    bool
		wantErr error
	}{
		{"an extension", mapsRow, func(*household) {}, true, nil},
		{"one linked long ago that is ordinary now", libraryRow, func(*household) {}, false, nil},
		{"one without a link is not even read", mapsRow, func(h *household) { h.parent, h.rowErr = "", errDisk }, false, nil},
		{"no row yet", "github.com/acme/new@v1", func(*household) {}, false, nil},
		{"the row cannot be read", mapsRow, func(h *household) { h.rowErr = errDisk }, false, errDisk},
		{"the link cannot be read", mapsRow, func(h *household) { h.parentErr = errDisk }, false, errDisk},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHousehold()
			tc.change(h)

			got, err := h.family().wasExtension(t.Context(), tc.ns)

			assert.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestFamily_ParentFolder(
	t *testing.T,
) {
	testCases := []struct {
		name       string
		change     func(h *household)
		wantParent domain.Namespace
		wantFolder string
		wantErr    error
	}{
		{"of the recorded parent", func(*household) {}, serverRow, serverFolder, nil},
		{"also when it is gone", func(h *household) { h.state = domain.ArrowStateAbsent }, serverRow, serverFolder, nil},
		{"of nobody", func(h *household) { h.parent = "" }, "", "", nil},
		{"the link cannot be read", func(h *household) { h.parentErr = errDisk }, "", "", errDisk},
		{"it has no path", func(h *household) { h.vault.WorkDirErr = errDisk }, "", "", errDisk},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHousehold()
			tc.change(h)

			parent, folder, err := h.family().parentFolder(t.Context(), mapsRow)

			assert.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantParent, parent)
			assert.Equal(t, tc.wantFolder, folder)
		})
	}
}
