package integrate

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/itchio/butler/butlerd"
	"github.com/itchio/butler/butlerd/messages"
	"github.com/itchio/mitch"
	"github.com/stretchr/testify/require"
)

func Test_LaunchUmuSession(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	umu := filepath.Join(bin, "umu-run")
	require.NoError(t, os.WriteFile(umu, []byte("#!/bin/sh\nexit 1\n"), 0o755))

	bi := newInstance(t)
	rc, _, cancel := bi.Unwrap()
	defer cancel()
	profile := bi.Authenticate()
	game := bi.Server.Store().MakeUser("Test author").MakeGame("Windows game")
	game.Publish()
	upload := game.MakeUpload("game")
	upload.SetAllPlatforms()
	exe, err := os.ReadFile("../../endpoints/launch/testdata/windows-executable.bin")
	require.NoError(t, err)
	upload.SetZipContentsCustom(func(ac *mitch.ArchiveContext) {
		ac.Entry("game.exe").Write(exe)
	})
	install := bi.Install(butlerd.InstallQueueParams{Game: bi.FetchGame(game.ID)})
	params := butlerd.LaunchParams{CaveID: install.CaveID, ProfileID: profile.ID, CompatibilityLayer: "umu"}

	_, err = messages.Launch.TestCall(rc, params)
	require.ErrorContains(t, err, "Exit code")
	require.Empty(t, bi.Server.Store().UserGameSessions)
	cave, err := messages.FetchCave.TestCall(rc, butlerd.FetchCaveParams{CaveID: install.CaveID})
	require.NoError(t, err)
	require.Nil(t, cave.Cave.Stats.LocalLastRunAt)

	require.NoError(t, os.WriteFile(umu, []byte(`#!/bin/sh
echo "INFO: Running 'UMU-Proton' using runtime 'steamrt4'" >&2
echo "INFO: Running 'steamrt4' using runtime 'host'" >&2
`), 0o755))
	_, err = messages.Launch.TestCall(rc, params)
	require.NoError(t, err)
	require.Len(t, bi.Server.Store().UserGameSessions, 1)
	cave, err = messages.FetchCave.TestCall(rc, butlerd.FetchCaveParams{CaveID: install.CaveID})
	require.NoError(t, err)
	require.NotNil(t, cave.Cave.Stats.LocalLastRunAt)
}
