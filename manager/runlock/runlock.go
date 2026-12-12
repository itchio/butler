package runlock

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/gofrs/flock"
	"github.com/itchio/headway/state"
)

type Lock interface {
	Lock(ctx context.Context, task string) error
	Unlock() error
}

type lock struct {
	consumer      *state.Consumer
	installFolder string
	held          *runlockPayload
}

type runlockPayload struct {
	Task      string `json:"task"`
	LockedAt  string `json:"lockedAt"`
	ButlerPID int64  `json:"butlerPID"`
	// Identity tells the process apart from a later one with the same PID.
	Identity string `json:"identity,omitempty"`
}

func New(consumer *state.Consumer, installFolder string) Lock {
	rl := &lock{
		consumer:      consumer,
		installFolder: installFolder,
	}
	return rl
}

func (rl *lock) Lock(ctx context.Context, task string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// Only installers create the installation directory. A launch waiting
	// for an uninstall must never bring a removed installation back.
	if err := os.Mkdir(filepath.Dir(rl.file()), 0o755); err != nil && !os.IsExist(err) {
		return err
	}
	for waiting := false; ; waiting = true {
		ok, err := rl.tryLock(ctx, task)
		if err != nil || ok {
			return err
		}
		if !waiting {
			rl.consumer.Infof("Waiting for another operation to finish before %s", task)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// Serialize checks and changes to the PID record across Butler processes.
// Keep the guard file stable across claims. The OS lock is short-lived so
// installers and uninstallers can move or remove files even on Windows.
func (rl *lock) guard() *flock.Flock {
	return flock.New(filepath.Join(rl.installFolder, ".itch", "runlock.guard"))
}

func (rl *lock) tryLock(ctx context.Context, task string) (bool, error) {
	guard := rl.guard()
	if _, err := guard.TryLockContext(ctx, 10*time.Millisecond); err != nil {
		return false, err
	}
	defer guard.Close()

	current, err := rl.read()
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	if err == nil {
		if current != nil && current.live() {
			return false, nil
		}
		if err := os.Remove(rl.file()); err != nil && !os.IsNotExist(err) {
			return false, err
		}
	}

	identity, _ := processIdentity(os.Getpid())
	rp := &runlockPayload{
		Task:      task,
		LockedAt:  time.Now().Format(time.RFC3339Nano),
		ButlerPID: int64(os.Getpid()),
		Identity:  identity,
	}
	if err := rl.write(rp); err != nil {
		if os.IsExist(err) {
			return false, nil
		}
		return false, err
	}
	rl.held = rp
	return true, nil
}

func (rp *runlockPayload) live() bool {
	if rp.ButlerPID <= 0 {
		return false
	}
	proc, err := os.FindProcess(int(rp.ButlerPID))
	if err != nil {
		return false
	}
	defer proc.Release()
	if runtime.GOOS != "windows" {
		if err := proc.Signal(syscall.Signal(0)); err != nil && !errors.Is(err, os.ErrPermission) {
			return false
		}
	}
	// Compare start times to catch PID reuse when both are available.
	if rp.Identity == "" {
		return true
	}
	identity, err := processIdentity(int(rp.ButlerPID))
	return err != nil || identity == rp.Identity
}

func (rl *lock) Unlock() error {
	if rl.held == nil {
		return nil
	}
	// Uninstall may already have removed the directory.
	if err := rl.release(); err != nil && !os.IsNotExist(err) {
		return err
	}
	rl.held = nil
	return nil
}

func (rl *lock) release() error {
	guard := rl.guard()
	if err := guard.Lock(); err != nil {
		return err
	}
	defer guard.Close()

	// The folder may have been replaced while uninstall was finishing.
	current, err := rl.read()
	if err != nil {
		return err
	}
	if current == nil || *current != *rl.held {
		return nil
	}
	return os.Remove(rl.file())
}

func (rl *lock) file() string {
	return filepath.Join(rl.installFolder, ".itch", "runlock.json")
}

func (rl *lock) write(rp *runlockPayload) error {
	contents, err := json.Marshal(rp)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(rl.file(), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = file.Write(contents)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	return closeErr
}

func (rl *lock) read() (*runlockPayload, error) {
	var rp runlockPayload
	contents, err := os.ReadFile(rl.file())
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(contents, &rp); err != nil {
		// A malformed record has no owner. Preserve filesystem errors above.
		return nil, nil
	}
	return &rp, nil
}
