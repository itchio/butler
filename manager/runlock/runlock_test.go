package runlock_test

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/itchio/butler/manager/runlock"
	"github.com/itchio/headway/state"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_Runlock(t *testing.T) {
	assert := assert.New(t)

	installFolder := t.TempDir()

	ctx := context.Background()

	var steps []string
	var mutex sync.Mutex
	done := func(step string) {
		mutex.Lock()
		steps = append(steps, step)
		mutex.Unlock()
	}

	consumer := &state.Consumer{
		OnMessage: func(lvl string, msg string) { t.Logf("[%s] %s", lvl, msg) },
	}

	rl1 := runlock.New(consumer, installFolder)
	require.NoError(t, rl1.Lock(ctx, "rl1"))
	done("r1-lock")

	unlocked := make(chan error, 1)
	go func() {
		time.Sleep(1000 * time.Millisecond)
		unlocked <- rl1.Unlock()
	}()

	rl2 := runlock.New(consumer, installFolder)
	timeoutCtx, cancel := context.WithTimeout(ctx, 600*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, rl2.Lock(timeoutCtx, "rl2"), context.DeadlineExceeded)
	done("r2-timeout")

	timeoutCtx, cancel = context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()
	require.NoError(t, rl2.Lock(timeoutCtx, "rl2"))
	done("r2-lock")

	require.NoError(t, <-unlocked)

	require.NoError(t, rl2.Unlock())

	assert.EqualValues([]string{
		"r1-lock",
		"r2-timeout",
		"r2-lock",
	}, steps)
}

func TestRunlockMissingInstall(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "gone")
	lock := runlock.New(&state.Consumer{}, folder)
	err := lock.Lock(t.Context(), "launch")
	require.ErrorIs(t, err, os.ErrNotExist)
	require.NoDirExists(t, folder)
}

func TestRunlockCancelled(t *testing.T) {
	folder := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	lock := runlock.New(&state.Consumer{}, folder)
	require.ErrorIs(t, lock.Lock(ctx, "uninstall"), context.Canceled)
	require.NoDirExists(t, filepath.Join(folder, ".itch"))
}
