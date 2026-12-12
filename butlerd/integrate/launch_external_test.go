package integrate

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/itchio/butler/butlerd"
	"github.com/itchio/butler/butlerd/jsonrpc2"
	"github.com/itchio/butler/butlerd/messages"
	"github.com/itchio/dash"
	"github.com/itchio/mitch"
	"github.com/stretchr/testify/require"
)

func externalGame(t *testing.T) (*ButlerInstance, butlerd.LaunchExternalParams) {
	t.Helper()
	bi := newInstance(t)
	t.Cleanup(bi.Cancel)
	profile := bi.Authenticate()
	game := bi.Server.Store().MakeUser("Test author").MakeGame("External game")
	game.Publish()
	upload := game.MakeUpload("cart")
	upload.SetAllPlatforms()
	upload.SetZipContentsCustom(func(ac *mitch.ArchiveContext) {
		ac.Entry(".itch.toml").String(`
[[actions]]
name = "play"
path = "games"
args = ["--test"]
`)
		ac.Entry("games/demo.p8").String("pico-8 cartridge // http://www.pico-8.com\nversion 27\n__lua__\nfunction _draw() cls() end\n")
	})
	install := bi.Install(butlerd.InstallQueueParams{Game: bi.FetchGame(game.ID)})
	return bi, butlerd.LaunchExternalParams{CaveID: install.CaveID, ProfileID: profile.ID}
}

func Test_LaunchExternalInvalidParams(t *testing.T) {
	bi := newInstance(t)
	rc, _, cancel := bi.Unwrap()
	defer cancel()

	// A missing cave would return CodeInstallFolderDisappeared if a
	// malformed request made it past validation into launch preparation.
	for _, params := range []butlerd.LaunchExternalParams{
		{},
		{CaveID: "missing", Target: &butlerd.LaunchExternalSelector{}},
		{CaveID: "missing", Target: &butlerd.LaunchExternalSelector{RelativePath: "game", ActionName: "play"}},
		{CaveID: "missing", Target: &butlerd.LaunchExternalSelector{RelativePath: "game", ActionPath: "game"}},
	} {
		_, err := messages.LaunchExternal.TestCall(rc, params)
		var rpcErr *jsonrpc2.Error
		require.ErrorAs(t, err, &rpcErr)
		require.EqualValues(t, jsonrpc2.CodeInvalidParams, rpcErr.Code, "params: %+v", params)
	}
}

func Test_LaunchExternal(t *testing.T) {
	bi, params := externalGame(t)
	rc, h, _ := bi.Unwrap()
	inspection, err := messages.LaunchInspect.TestCall(rc, butlerd.LaunchInspectParams{CaveID: params.CaveID, DeepProbe: true})
	require.NoError(t, err)
	require.Len(t, inspection.Actions, 1)
	action := inspection.Actions[0]
	require.Len(t, action.Matches, 1)
	match := action.Matches[0]
	require.NotNil(t, match.Candidate)

	requests := make(chan butlerd.ExternalLaunchParams, 4)
	lock := filepath.Join(inspection.InstallFolder, ".itch", "runlock.json")
	waits := make(chan struct{}, 4)
	messages.ExternalLaunch.TestRegister(h, func(rc *butlerd.RequestContext, p butlerd.ExternalLaunchParams) (*butlerd.ExternalLaunchResult, error) {
		requests <- p
		if _, err := os.Stat(lock); err != nil {
			return nil, err
		}
		started := p.Target != nil
		return &butlerd.ExternalLaunchResult{Started: &started}, nil
	})
	messages.ExternalLaunchWait.TestRegister(h, func(rc *butlerd.RequestContext, p butlerd.ExternalLaunchWaitParams) (*butlerd.ExternalLaunchWaitResult, error) {
		if _, err := os.Stat(lock); err != nil {
			return nil, err
		}
		waits <- struct{}{}
		crashed := false
		return &butlerd.ExternalLaunchWaitResult{Crashed: &crashed}, nil
	})
	// The client can supply an executable. A failed spawn ends the call
	// without a wait request or a local or remote session.
	_, err = messages.LaunchExternal.TestCall(rc, params)
	require.NoError(t, err)
	require.Len(t, requests, 1)
	custom := <-requests
	require.Equal(t, inspection.InstallFolder, custom.InstallFolder)
	require.Nil(t, custom.Target)
	require.Empty(t, custom.WorkingDirectory)
	require.Empty(t, custom.Args)
	require.Equal(t, map[string]string{"ITCHIO_APP": "1"}, custom.Env)
	require.Empty(t, waits)
	require.Empty(t, bi.Server.Store().UserGameSessions)
	cave, err := messages.FetchCave.TestCall(rc, butlerd.FetchCaveParams{CaveID: params.CaveID})
	require.NoError(t, err)
	require.Nil(t, cave.Cave.Stats.LocalLastRunAt)

	params.Target = &butlerd.LaunchExternalSelector{
		ActionName: action.Action.Name, ActionPath: action.Action.Path,
		RelativePath: match.RelativePath, Flavor: match.Candidate.Flavor,
	}
	_, err = messages.LaunchExternal.TestCall(rc, params)
	require.NoError(t, err)
	require.Len(t, requests, 1)
	launch := <-requests
	require.NotNil(t, launch.Target)
	require.NotNil(t, launch.Target.Candidate)
	require.Equal(t, dash.FlavorPico8Cart, launch.Target.Candidate.Flavor)
	require.Equal(t, match.RelativePath, launch.Target.RelativePath)
	require.Equal(t, filepath.Join(inspection.InstallFolder, "games", "demo.p8"), launch.Target.FullTargetPath)
	require.Equal(t, filepath.Dir(launch.Target.FullTargetPath), launch.WorkingDirectory)
	require.Equal(t, &action.Action, launch.Target.Action)
	require.Equal(t, []string{"--test"}, launch.Args)
	require.Equal(t, custom.Env, launch.Env)
	require.Len(t, waits, 1)
	require.Len(t, bi.Server.Store().UserGameSessions, 1)
	cave, err = messages.FetchCave.TestCall(rc, butlerd.FetchCaveParams{CaveID: params.CaveID})
	require.NoError(t, err)
	require.NotNil(t, cave.Cave.Stats.LocalLastRunAt)

	require.NoError(t, os.Remove(launch.Target.FullTargetPath))
	_, err = messages.LaunchExternal.TestCall(rc, params)
	var rpcErr *jsonrpc2.Error
	require.ErrorAs(t, err, &rpcErr)
	require.EqualValues(t, butlerd.CodeLaunchTargetNotFound, rpcErr.Code)
	require.Empty(t, requests)
}

func Test_LaunchExternalDisconnect(t *testing.T) {
	bi, params := externalGame(t)
	control, _, _ := bi.Unwrap()
	inspection, err := messages.LaunchInspect.TestCall(control, butlerd.LaunchInspectParams{CaveID: params.CaveID})
	require.NoError(t, err)
	lock := filepath.Join(inspection.InstallFolder, ".itch", "runlock.json")
	for _, afterStart := range []bool{false, true} {
		rc, h, _ := bi.Connect()
		disconnected := make(chan struct{}, 1)
		disconnect := func(cb *butlerd.RequestContext) {
			disconnected <- struct{}{}
			cb.Conn.Close()
		}
		messages.ExternalLaunch.TestRegister(h, func(cb *butlerd.RequestContext, p butlerd.ExternalLaunchParams) (*butlerd.ExternalLaunchResult, error) {
			if !afterStart {
				disconnect(cb)
			}
			return &butlerd.ExternalLaunchResult{Started: &afterStart}, nil
		})
		messages.ExternalLaunchWait.TestRegister(h, func(cb *butlerd.RequestContext, p butlerd.ExternalLaunchWaitParams) (*butlerd.ExternalLaunchWaitResult, error) {
			disconnect(cb)
			return nil, nil
		})
		_, err = messages.LaunchExternal.TestCall(rc, params)
		require.Error(t, err)
		require.Len(t, disconnected, 1)
		require.Eventually(t, func() bool {
			_, err := os.Stat(lock)
			return os.IsNotExist(err)
		}, 5*time.Second, 10*time.Millisecond)
		cave, err := messages.FetchCave.TestCall(control, butlerd.FetchCaveParams{CaveID: params.CaveID})
		require.NoError(t, err)
		require.Equal(t, afterStart, cave.Cave.Stats.LocalLastRunAt != nil)
	}
}
