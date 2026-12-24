package jobrunner_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type busyFamily struct {
	*harness

	updating work
}

func (h *harness) enqueueUpdate(
	id string,
	ns domain.Namespace,
) {
	h.t.Helper()
	require.NoError(h.t, h.queue.Enqueue(h.t.Context(), downloadjob.Job{
		ID: id, Namespace: ns, Verb: downloadjob.VerbUpdate,
		Target: domain.Available{Ref: "v2", Commit: "c2"}, Holding: h.held.Folder(ns),
	}))
}

func updatingParent(
	t *testing.T,
) *busyFamily {
	t.Helper()
	h := newHarness(t)
	h.extends[nsOf("maps")], h.extends[nsOf("skins")] = nsOf("server"), nsOf("server")
	h.enqueueUpdate("server", nsOf("server"))
	h.start()
	h.next("fetch v2", "server").end <- nil
	return &busyFamily{harness: h, updating: h.next("install", "server")}
}

func (b *busyFamily) crowd() work {
	b.t.Helper()
	b.enqueue("maps")
	b.enqueueUpdate("skins", nsOf("skins"))
	b.enqueue("other")
	return b.next("fetch v1", "other")
}

func TestFamilies_WhoWaitsForTheParentHoldsNobodyElse(
	t *testing.T,
) {
	b := updatingParent(t)
	b.crowd().end <- nil
	b.next("install", "other").end <- nil
	b.reach("other", downloadjob.StageDone)
	waiting := map[string]downloadjob.Stage{
		"server": downloadjob.StageInstalling, "maps": downloadjob.StageQueued,
		"skins": downloadjob.StageQueued, "other": downloadjob.StageDone,
	}
	assert.Equal(t, waiting, b.stages())

	b.updating.end <- nil

	b.next("fetch v1", "maps").end <- nil
	installing := b.next("install", "maps")
	assert.Equal(t, downloadjob.StageQueued, b.stages()["skins"])
	installing.end <- nil
	b.next("fetch v2", "skins").end <- nil
	b.next("install", "skins").end <- nil
	b.reach("skins", downloadjob.StageDone)
}

func TestFamilies_WhoWaitsCanBeCancelled(
	t *testing.T,
) {
	b := updatingParent(t)
	other := b.crowd()

	require.NoError(t, b.queue.Cancel(t.Context(), "maps"))
	require.NoError(t, b.queue.Cancel(t.Context(), "skins"))
	other.end <- nil
	b.next("install", "other").end <- nil
	b.updating.end <- nil

	b.await(func(queue downloadjob.Queue) bool { return len(queue.Finished()) == len(queue.Jobs) }, "other")
	assert.Equal(t, map[string]downloadjob.Stage{
		"server": downloadjob.StageDone, "maps": downloadjob.StageCancelled,
		"skins": downloadjob.StageCancelled, "other": downloadjob.StageDone,
	}, b.stages())
	assert.Empty(t, b.core.works)
}

func TestFamilies_WhoWaitsCanBePaused(
	t *testing.T,
) {
	b := updatingParent(t)
	b.core.sizes[nsOf("maps")] = downloadjob.Size{Files: 0, Total: new(int64)}
	b.crowd().end <- nil
	b.next("install", "other").end <- nil
	b.reach("other", downloadjob.StageDone)

	require.NoError(t, b.queue.Cancel(t.Context(), "skins"))
	require.NoError(t, b.queue.Pause(t.Context(), "maps"))
	b.updating.end <- nil
	b.reach("server", downloadjob.StageDone)
	assert.Equal(t, downloadjob.StageQueued, b.stages()["maps"])
	require.NoError(t, b.queue.Resume(t.Context(), "maps"))

	b.next("install", "maps").end <- nil
	b.reach("maps", downloadjob.StageDone)
}

func TestFamilies_ARestartLetsWhoWaitsGoOn(
	t *testing.T,
) {
	h := newHarness(t)
	h.extends[nsOf("maps")] = nsOf("server")
	h.enqueueUpdate("server", nsOf("server"))
	h.enqueue("maps")
	require.NoError(t, h.queue.Advance(t.Context(), "server", downloadjob.StageInstalling))
	h.core.runtimes[nsOf("server")] = &domainRuntime.ArrowRuntime{}

	h.start()

	h.next("fetch v1", "maps").end <- nil
	h.next("install", "maps").end <- nil
	assert.Equal(t, apperrors.CodeInterrupted, h.reach("server", downloadjob.StageFailed).Ending.Code)
}

func TestFamilies_WhatARestartFoundWaitsForTheFamilyToo(
	t *testing.T,
) {
	h := newHarness(t)
	h.enqueueUpdate("server", nsOf("server"))
	require.NoError(t, h.queue.Advance(t.Context(), "server", downloadjob.StageInstalling))
	done, _, err := h.turns.TakeToUninstall(nsOf("server"))
	require.NoError(t, err)

	h.start()
	assert.Equal(t, downloadjob.StageInstalling, h.stages()["server"])
	done()

	h.reach("server", downloadjob.StageFailed)
}

func TestFamilies_AParentThatChangedIsAskedOnceMore(
	t *testing.T,
) {
	newer := domain.Available{Ref: "v2", Commit: "c2"}
	refusal := apperrors.NewExtensionNotAccepted(nsOf("maps"), nil)
	testCases := []struct {
		name     string
		verdicts []verdict
		again    string
		err      error
		want     downloadjob.Stage
	}{
		{"another release fits", []verdict{{target: newer, moved: true}}, "fetch v2", nil, downloadjob.StageDone},
		{"it goes on refusing", nil, "fetch v1", refusal, downloadjob.StageFailed},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.extends[nsOf("maps")], h.core.verdicts = nsOf("server"), tc.verdicts
			h.enqueue("maps")
			h.start()

			h.next("fetch v1", "maps").end <- refusal
			h.next(tc.again, "maps").end <- tc.err

			if tc.err == nil {
				h.next("install", "maps").end <- nil
			}
			h.reach("maps", tc.want)
		})
	}
}

func TestFamilies_AnUpdateWaitsForTheInstallOfTheSameArrow(
	t *testing.T,
) {
	h := newHarness(t)
	h.enqueue("maps")
	h.start()
	h.next("fetch v1", "maps").end <- nil
	installing := h.next("install", "maps")

	h.enqueueUpdate("update", nsOf("maps"))
	h.enqueue("other")

	h.next("fetch v1", "other").end <- nil
	h.next("install", "other").end <- nil
	assert.Equal(t, downloadjob.StageQueued, h.stages()["update"])
	installing.end <- nil
	h.next("fetch v2", "update").end <- nil
	h.next("install", "update").end <- nil
}

type unreadable struct{}

func (unreadable) Enter(
	context.Context,
	downloadjob.Job,
) (done func(), entered bool, err error) {
	return nil, false, assert.AnError
}

func (unreadable) IsFree(
	context.Context,
	downloadjob.Job,
) (bool, error) {
	return false, assert.AnError
}

func TestFamilies_AFamilyThatCannotBeReadFailsTheJob(
	t *testing.T,
) {
	h := newHarness(t)
	h.runner = jobrunner.New(h.queue, h.core, map[downloadjob.Verb]jobrunner.Performer{downloadjob.VerbInstall: h.core}, h.held, unreadable{})
	h.enqueue("maps")

	h.start()

	h.next("fetch v1", "maps").end <- nil
	assert.Equal(t, apperrors.CodeInternal, h.reach("maps", downloadjob.StageFailed).Ending.Code)
}
