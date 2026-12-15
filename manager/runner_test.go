package manager_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/itchio/butler/manager"
	"github.com/itchio/headway/state"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_FindRunnersPrefersWine(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("umu is only available on Linux")
	}

	bin := t.TempDir()
	t.Setenv("PATH", bin)
	consumer := &state.Consumer{}

	require.NoError(t, os.WriteFile(filepath.Join(bin, "umu-run"), nil, 0o755))
	runners := manager.FindRunners(consumer)
	require.Len(t, runners, 1)
	assert.Equal(t, "umu", runners[0].Name)

	require.NoError(t, os.WriteFile(filepath.Join(bin, "wine"), nil, 0o755))
	runners = manager.FindRunners(consumer)
	require.Len(t, runners, 2)
	assert.Equal(t, "wine", runners[0].Name)
	assert.Equal(t, "umu", runners[1].Name)
}

func Test_RunnerCommand(t *testing.T) {
	target := filepath.Join("games", "sample", "Game.exe")

	wine := manager.Runner{Wrapper: manager.Wrapper{
		WrapperBinary:      "/usr/bin/wine",
		NeedRelativeTarget: true,
	}}
	name, args, dir := wine.Command(target, []string{"--fullscreen"})
	assert.Equal(t, "/usr/bin/wine", name)
	assert.Equal(t, []string{"Game.exe", "--fullscreen"}, args, "wine is given the executable relative to its folder")
	assert.Equal(t, filepath.Join("games", "sample"), dir)
}
