package manager_test

import (
	"path/filepath"
	"testing"

	"github.com/itchio/butler/manager"
	"github.com/stretchr/testify/assert"
)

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
