package runlock

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/itchio/headway/state"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A lock left by a process whose PID now belongs to something else is
// stale and gets replaced.
func Test_RunlockStalePID(t *testing.T) {
	installFolder := t.TempDir()

	consumer := &state.Consumer{
		OnMessage: func(lvl string, msg string) { t.Logf("[%s] %s", lvl, msg) },
	}
	rl := New(consumer, installFolder).(*lock)

	require.NoError(t, os.Mkdir(filepath.Dir(rl.file()), 0755))

	// Our own PID is certainly alive, but the recorded process is not us.
	require.NoError(t, rl.write(&runlockPayload{
		Task:      "stale",
		LockedAt:  time.Now().Format(time.RFC3339Nano),
		ButlerPID: int64(os.Getpid()),
		Identity:  "some-earlier-process",
	}))

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	require.NoError(t, rl.Lock(ctx, "fresh"))

	rp, err := rl.read()
	require.NoError(t, err)
	assert.EqualValues(t, "fresh", rp.Task)
	assert.EqualValues(t, os.Getpid(), rp.ButlerPID)
	assert.NotEmpty(t, rp.Identity)
	require.NoError(t, rl.Unlock())
}

// A lock held by a live process is honored.
func Test_RunlockLivePID(t *testing.T) {
	installFolder := t.TempDir()

	consumer := &state.Consumer{
		OnMessage: func(lvl string, msg string) { t.Logf("[%s] %s", lvl, msg) },
	}
	rl := New(consumer, installFolder).(*lock)
	require.NoError(t, rl.Lock(context.Background(), "held"))

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	err := New(consumer, installFolder).Lock(ctx, "waiting")
	assert.Error(t, err)
	require.NoError(t, rl.Unlock())
}

// Competing claims must produce exactly one owner, even when both callers
// find a partial record left by a previous process.
func TestConcurrentClaims(t *testing.T) {
	for _, stateName := range []string{"fresh", "interrupted", "wrong type", "stale"} {
		t.Run(stateName, func(t *testing.T) {
			dir := t.TempDir()
			consumer := &state.Consumer{}
			first := New(consumer, dir).(*lock)
			require.NoError(t, os.Mkdir(filepath.Dir(first.file()), 0755))
			switch stateName {
			case "interrupted":
				require.NoError(t, os.WriteFile(first.file(), []byte("{"), 0644))
			case "wrong type":
				require.NoError(t, os.WriteFile(first.file(), []byte(`{"butlerPID":"invalid"}`), 0644))
			case "stale":
				require.NoError(t, first.write(&runlockPayload{ButlerPID: int64(os.Getpid()), Identity: "previous process"}))
			}
			type claim struct {
				lock *lock
				ok   bool
				err  error
			}
			const count = 8
			results := make(chan claim, count)
			start := make(chan struct{})
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			for range count {
				go func() {
					l := New(consumer, dir).(*lock)
					<-start
					ok, err := l.tryLock(ctx, "launch")
					results <- claim{l, ok, err}
				}()
			}
			close(start)
			var owners []*lock
			for range count {
				result := <-results
				require.NoError(t, result.err)
				if result.ok {
					owners = append(owners, result.lock)
				}
			}
			require.Len(t, owners, 1)
			require.NoError(t, owners[0].Unlock())
			require.NoError(t, first.Lock(ctx, "next"))
			require.NoError(t, first.Unlock())
		})
	}
}

func TestUnlockAfterReinstall(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "game")
	require.NoError(t, os.Mkdir(folder, 0755))
	original := New(&state.Consumer{}, folder).(*lock)
	require.NoError(t, original.Lock(t.Context(), "uninstall"))
	require.NoError(t, os.Rename(folder, folder+".removed"))
	require.NoError(t, os.Mkdir(folder, 0755))
	replacement := New(&state.Consumer{}, folder).(*lock)
	require.NoError(t, replacement.Lock(t.Context(), "install"))
	require.NoError(t, original.Unlock())
	require.Nil(t, original.held)
	require.NoError(t, original.Unlock())
	record, err := replacement.read()
	require.NoError(t, err)
	require.Equal(t, "install", record.Task)
	require.NoError(t, replacement.Unlock())
}

func TestUnlockAfterRemoval(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "game")
	require.NoError(t, os.Mkdir(folder, 0755))
	rl := New(&state.Consumer{}, folder).(*lock)
	require.NoError(t, rl.Lock(t.Context(), "uninstall"))
	require.NoError(t, os.Rename(folder, folder+".removed"))
	require.NoError(t, rl.Unlock())
	require.Nil(t, rl.held)
	require.NoError(t, rl.Unlock())
}

func TestLockPreservesUnreadableRecord(t *testing.T) {
	rl := New(&state.Consumer{}, t.TempDir()).(*lock)
	require.NoError(t, os.MkdirAll(rl.file(), 0755))
	require.Error(t, rl.Lock(t.Context(), "launch"))
	require.DirExists(t, rl.file())
}
