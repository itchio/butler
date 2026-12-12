package integrate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/itchio/butler/butlerd"
	"github.com/itchio/butler/butlerd/jsonrpc2"
	"github.com/itchio/butler/butlerd/messages"
	"github.com/itchio/butler/manager/runlock"
	"github.com/stretchr/testify/require"
)

func Test_UninstallWaitsForLaunch(t *testing.T) {
	for _, mode := range []string{"graceful", "hard"} {
		t.Run(mode, func(t *testing.T) {
			bi, params := externalGame(t)
			launch, h, _ := bi.Unwrap()
			uninstall, uh, _ := bi.Connect()
			running := make(chan string, 1)
			exit := make(chan struct{}, 1)
			defer close(exit)
			messages.ExternalLaunch.TestRegister(h, func(rc *butlerd.RequestContext, p butlerd.ExternalLaunchParams) (*butlerd.ExternalLaunchResult, error) {
				running <- p.InstallFolder
				started := true
				return &butlerd.ExternalLaunchResult{Started: &started}, nil
			})
			messages.ExternalLaunchWait.TestRegister(h, func(rc *butlerd.RequestContext, p butlerd.ExternalLaunchWaitParams) (*butlerd.ExternalLaunchWaitResult, error) {
				<-exit
				crashed := false
				return &butlerd.ExternalLaunchWaitResult{Crashed: &crashed}, nil
			})
			launched := make(chan error, 1)
			go func() {
				_, err := messages.LaunchExternal.TestCall(launch, params)
				launched <- err
			}()
			var folder string
			select {
			case folder = <-running:
			case err := <-launched:
				t.Fatalf("launch returned before spawn: %v", err)
			case <-time.After(5 * time.Second):
				t.Fatal("timed out waiting for launch")
			}

			waiting := watchLockWait(uh)
			uninstalled := make(chan error, 1)
			go func() {
				_, err := messages.UninstallPerform.TestCall(uninstall, butlerd.UninstallPerformParams{
					CaveID: params.CaveID,
					Hard:   mode == "hard",
				})
				uninstalled <- err
			}()
			select {
			case <-waiting:
			case err := <-uninstalled:
				t.Fatalf("uninstall returned during play: %v", err)
			case <-time.After(5 * time.Second):
				t.Fatal("uninstall did not wait for launch")
			}
			require.FileExists(t, filepath.Join(folder, "games", "demo.p8"))
			exit <- struct{}{}
			require.NoError(t, <-launched)
			require.NoError(t, <-uninstalled)
			require.NoDirExists(t, folder)
		})
	}
}

func Test_UninstallMissingFolder(t *testing.T) {
	bi, params := externalGame(t)
	rc, _, _ := bi.Unwrap()
	query := butlerd.LaunchInspectParams{CaveID: params.CaveID}
	snapshot, err := messages.LaunchInspect.TestCall(rc, query)
	require.NoError(t, err)
	require.NoError(t, os.Rename(snapshot.InstallFolder, snapshot.InstallFolder+".moved"))
	_, err = messages.UninstallPerform.TestCall(rc, butlerd.UninstallPerformParams{CaveID: params.CaveID})
	require.NoError(t, err)
	require.NoDirExists(t, snapshot.InstallFolder)
	// The cave record must be gone even if the original path reappears.
	require.NoError(t, os.Rename(snapshot.InstallFolder+".moved", snapshot.InstallFolder))
	_, err = messages.LaunchInspect.TestCall(rc, query)
	var rpcErr *jsonrpc2.Error
	require.ErrorAs(t, err, &rpcErr)
	require.EqualValues(t, butlerd.CodeInstallFolderDisappeared, rpcErr.Code)
}

func watchLockWait(h *handler) <-chan struct{} {
	waiting := make(chan struct{}, 1)
	messages.Log.Register(h, func(log butlerd.LogNotification) {
		if strings.HasPrefix(log.Message, "Waiting for another ") {
			select {
			case waiting <- struct{}{}:
			default:
			}
		}
	})
	return waiting
}

func Test_LaunchInstallRemovedDuringWait(t *testing.T) {
	bi, params := externalGame(t)
	rc, h, _ := bi.Unwrap()
	snapshot, err := messages.LaunchInspect.TestCall(rc, butlerd.LaunchInspectParams{CaveID: params.CaveID})
	require.NoError(t, err)

	// Simulate another process removing the installation with the lock
	// still inside it. The waiting launch must not rebuild its directory.
	folder := snapshot.InstallFolder
	lock := runlock.New(bi.Consumer, folder)
	require.NoError(t, lock.Lock(t.Context(), "uninstall"))
	waiting := watchLockWait(h)
	done := make(chan error, 1)
	go func() {
		_, err := messages.LaunchExternal.TestCall(rc, params)
		done <- err
	}()
	select {
	case <-waiting:
	case err := <-done:
		t.Fatalf("launch returned without waiting: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("launch did not wait for uninstall")
	}
	require.NoError(t, os.Rename(folder, folder+".removed"))
	var rpcErr *jsonrpc2.Error
	require.ErrorAs(t, <-done, &rpcErr)
	require.EqualValues(t, butlerd.CodeInstallFolderDisappeared, rpcErr.Code)
	require.NoDirExists(t, folder)
}
