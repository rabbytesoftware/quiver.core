package prefetch_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler"
	runtimeMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/prefetch"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

const fileURL = "https://example.com/tool.zip"

func order() domainRuntime.RunOrder {
	return domainRuntime.RunOrder{
		Namespace: "github.com/user/repo@v1.0.0",
		Method:    domain.MethodInstall,
		Variables: map[string]string{"CHANNEL": "beta"},
		Holding:   "/held",
	}
}

func resolvingTo(
	resolved assembler.ResolvedExecution,
	err error,
) assembler.Assembler {
	return &runtimeMocks.MockAssembler{
		AssembleFn: func(context.Context, domain.Namespace, string, map[string]string) (assembler.ResolvedExecution, error) {
			return resolved, err
		},
	}
}

func TestPrefetch_AsksTheWizardForTheStepsOfTheOrder(
	t *testing.T,
) {
	resolved := assembler.ResolvedExecution{
		Steps:     []domainStep.Step{domainStep.NewFetchStep("fetch", fileURL, "tool.zip", "", "", true)},
		Variables: map[string]string{"CHANNEL": "beta", "REF": "v1.0.0"},
		WorkDir:   "/work",
	}
	want := wizardPkg.RunRequest{
		Namespace: "github.com/user/repo@v1.0.0", Method: domain.MethodInstall,
		Steps: resolved.Steps, Variables: resolved.Variables, WorkDir: "/work", Holding: "/held",
	}
	total := int64(8)
	var asked []wizardPkg.RunRequest
	w := &mocks.Wizard{
		FetchFn: func(_ context.Context, req wizardPkg.RunRequest, report func(downloadjob.Progress)) error {
			asked = append(asked, req)
			report(downloadjob.Progress{Files: 1, Received: 4, Total: &total})
			return nil
		},
		FetchSizeFn: func(_ context.Context, req wizardPkg.RunRequest) (downloadjob.Size, error) {
			asked = append(asked, req)
			return downloadjob.Size{Files: 1, Total: &total}, nil
		},
	}
	fetcher := prefetch.New(resolvingTo(resolved, nil), w)

	size, err := fetcher.FetchSize(t.Context(), order())
	require.NoError(t, err)
	assert.Equal(t, downloadjob.Size{Files: 1, Total: &total}, size)

	var reported []downloadjob.Progress
	err = fetcher.Fetch(t.Context(), order(), func(progress downloadjob.Progress) { reported = append(reported, progress) })
	require.NoError(t, err)
	assert.Equal(t, []downloadjob.Progress{{Files: 1, Received: 4, Total: &total}}, reported)
	assert.Equal(t, []wizardPkg.RunRequest{want, want}, asked)
}

func TestPrefetch_StepsThatCannotBeAssembled(
	t *testing.T,
) {
	fetcher := prefetch.New(resolvingTo(assembler.ResolvedExecution{}, apperrors.ErrMethodNotFound), &mocks.Wizard{})

	require.ErrorIs(t, fetcher.Fetch(t.Context(), order(), nil), apperrors.ErrMethodNotFound)
	_, err := fetcher.FetchSize(t.Context(), order())
	require.ErrorIs(t, err, apperrors.ErrMethodNotFound)
}

func TestFetch_NamesWhatFailed(
	t *testing.T,
) {
	mismatch := fmt.Errorf("compare: %w", wizardPkg.ErrChecksumMismatch)
	testCases := []struct {
		name string
		err  error
		want error
	}{
		{
			"the network",
			&wizardPkg.FetchError{URL: fileURL, Err: assert.AnError},
			apperrors.NewFileError(apperrors.ErrDownloadFailed, fileURL, assert.AnError),
		},
		{
			"the content",
			&wizardPkg.FetchError{URL: fileURL, Err: mismatch},
			apperrors.NewFileError(apperrors.ErrChecksumMismatch, fileURL, mismatch),
		},
		{
			"a stop is not a failure of the file",
			&wizardPkg.FetchError{URL: fileURL, Err: context.Canceled},
			&wizardPkg.FetchError{URL: fileURL, Err: context.Canceled},
		},
		{"nothing about a file", assert.AnError, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := &mocks.Wizard{FetchFn: failingWith(tc.err)}

			err := prefetch.New(resolvingTo(assembler.ResolvedExecution{}, nil), w).Fetch(t.Context(), order(), nil)

			assert.Equal(t, tc.want, err)
		})
	}
}

func failingWith(
	err error,
) func(context.Context, wizardPkg.RunRequest, func(downloadjob.Progress)) error {
	return func(context.Context, wizardPkg.RunRequest, func(downloadjob.Progress)) error { return err }
}
