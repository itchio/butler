package integrate

import (
	"testing"

	"github.com/itchio/butler/butlerd"
	"github.com/itchio/butler/butlerd/jsonrpc2"
	"github.com/itchio/butler/butlerd/messages"
	"github.com/itchio/mitch"
	"github.com/stretchr/testify/require"
)

// Opening a document requires the same license as running a game, but
// the shell returns immediately and gives us no play interval to record.
func Test_LaunchLicenseAndShell(t *testing.T) {
	bi := newInstance(t)
	rc, h, cancel := bi.Unwrap()
	defer cancel()
	profile := bi.Authenticate()
	game := bi.Server.Store().MakeUser("Test author").MakeGame("Manual")
	game.Publish()
	upload := game.MakeUpload("manual")
	upload.SetAllPlatforms()
	upload.SetZipContentsCustom(func(ac *mitch.ArchiveContext) {
		ac.Entry(".itch/sla.txt").String("Sample license")
		ac.Entry(".itch.toml").String(`
[[actions]]
name = "read"
path = "manual.txt"
`)
		ac.Entry("manual.txt").String("Instructions")
	})
	queue, err := messages.InstallQueue.TestCall(rc, butlerd.InstallQueueParams{
		Game: bi.FetchGame(game.ID), InstallLocationID: "tmp",
	})
	require.NoError(t, err)
	_, err = messages.InstallPerform.TestCall(rc, butlerd.InstallPerformParams{
		ID: queue.ID, StagingFolder: queue.StagingFolder,
	})
	require.NoError(t, err)

	var calls []string
	messages.AcceptLicense.TestRegister(h, func(rc *butlerd.RequestContext, p butlerd.AcceptLicenseParams) (*butlerd.AcceptLicenseResult, error) {
		calls = append(calls, p.Text)
		return &butlerd.AcceptLicenseResult{Accept: len(calls) > 1}, nil
	})
	messages.ShellLaunch.TestRegister(h, func(rc *butlerd.RequestContext, p butlerd.ShellLaunchParams) (*butlerd.ShellLaunchResult, error) {
		calls = append(calls, "open")
		return &butlerd.ShellLaunchResult{}, nil
	})

	params := butlerd.LaunchParams{CaveID: queue.CaveID, ProfileID: profile.ID, Target: "read"}
	_, err = messages.Launch.TestCall(rc, params)
	var rpcErr *jsonrpc2.Error
	require.ErrorAs(t, err, &rpcErr)
	require.EqualValues(t, butlerd.CodeOperationCancelled, rpcErr.Code)
	require.Equal(t, []string{"Sample license"}, calls)

	// A refused license must release the lock. Acceptance persists for
	// subsequent launches of the same installation.
	for range 2 {
		_, err = messages.Launch.TestCall(rc, params)
		require.NoError(t, err)
	}
	require.Equal(t, []string{"Sample license", "Sample license", "open", "open"}, calls)
	cave, err := messages.FetchCave.TestCall(rc, butlerd.FetchCaveParams{CaveID: queue.CaveID})
	require.NoError(t, err)
	require.Nil(t, cave.Cave.Stats.LocalLastRunAt)
}

func Test_LaunchMissingCave(t *testing.T) {
	bi := newInstance(t)
	rc, _, cancel := bi.Unwrap()
	defer cancel()

	_, err := messages.Launch.TestCall(rc, butlerd.LaunchParams{CaveID: "uninstalled"})
	var rpcErr *jsonrpc2.Error
	require.ErrorAs(t, err, &rpcErr)
	require.EqualValues(t, butlerd.CodeInstallFolderDisappeared, rpcErr.Code)
}
