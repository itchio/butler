package integrate

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/itchio/butler/butlerd"
	"github.com/itchio/butler/butlerd/messages"
	"github.com/itchio/butler/database/models"
	"github.com/stretchr/testify/require"
)

func Test_FetchCaveWindowsPrefix(t *testing.T) {
	bi, params := externalGame(t)
	rc, _, _ := bi.Unwrap()
	query := butlerd.FetchCaveParams{CaveID: params.CaveID}
	res, err := messages.FetchCave.TestCall(rc, query)
	require.NoError(t, err)
	require.Empty(t, res.WindowsPrefixPath)

	root := filepath.Dir(res.Cave.InstallInfo.InstallFolder)
	prefix := filepath.Join(root, models.PrefixesFolderName, params.CaveID)
	require.NoError(t, os.MkdirAll(prefix, 0o755))

	res, err = messages.FetchCave.TestCall(rc, query)
	require.NoError(t, err)
	require.Equal(t, prefix, res.WindowsPrefixPath)

	_, err = messages.UninstallPerform.TestCall(rc, butlerd.UninstallPerformParams{CaveID: params.CaveID})
	require.NoError(t, err)
	require.NoDirExists(t, prefix)
	res, err = messages.FetchCave.TestCall(rc, query)
	require.NoError(t, err)
	require.Nil(t, res.Cave)
	require.Empty(t, res.WindowsPrefixPath)
}
