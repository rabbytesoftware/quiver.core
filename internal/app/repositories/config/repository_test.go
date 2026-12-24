package config

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type file struct {
	data    Data
	loadErr error
	saveErr error
	saves   int
}

func (f *file) repository() Config {
	return &repository{
		configured: func() (Data, []FieldError, error) { return f.data, nil, f.loadErr },
		save: func(data Data) error {
			f.saves++
			if f.saveErr == nil {
				f.data = data
			}
			return f.saveErr
		},
	}
}

func following(
	channel string,
) func(
	configured Data,
) (next Data, isChanged bool) {
	return func(configured Data) (Data, bool) {
		isChanged := configured.Arrows.SelfUpdateChannel != channel
		configured.Arrows.SelfUpdateChannel = channel
		return configured, isChanged
	}
}

func TestEdit_WritesOnlyWhatChanged(
	t *testing.T,
) {
	f := &file{}
	repo := f.repository()

	require.NoError(t, repo.Edit(following("beta")))
	require.NoError(t, repo.Edit(following("beta")))

	configured, _, err := repo.Configured()
	require.NoError(t, err)
	assert.Equal(t, "beta", configured.Arrows.SelfUpdateChannel)
	assert.Equal(t, 1, f.saves)
}

func TestEdit_TwoAtTheSameTime_LoseNothing(
	t *testing.T,
) {
	f := &file{}
	repo := f.repository()
	longer := func(configured Data) (Data, bool) {
		configured.Arrows.SelfUpdateChannel += "x"
		return configured, true
	}

	var editing sync.WaitGroup
	for range editors {
		editing.Go(func() { assert.NoError(t, repo.Edit(longer)) })
	}
	editing.Wait()

	assert.Len(t, f.data.Arrows.SelfUpdateChannel, editors)
}

const editors = 20

func TestEdit_Failures(
	t *testing.T,
) {
	for name, f := range map[string]*file{"read configured": {loadErr: assert.AnError}, "save": {saveErr: assert.AnError}} {
		err := f.repository().Edit(following("beta"))

		require.ErrorIs(t, err, assert.AnError)
		assert.ErrorContains(t, err, name)
		assert.Empty(t, f.data.Arrows.SelfUpdateChannel)
	}
}
