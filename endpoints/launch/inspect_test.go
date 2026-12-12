package launch

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/itchio/dash"
	"github.com/itchio/headway/state"
	"github.com/itchio/hush/manifest"
	"github.com/itchio/ox"
	"github.com/stretchr/testify/require"
)

func TestInspectFolder(t *testing.T) {
	dir := t.TempDir()
	result, err := inspectFolder(t.Context(), &state.Consumer{}, dir, false)
	require.NoError(t, err)
	require.NotNil(t, result.Candidates)
	require.Empty(t, result.Candidates)
	require.NotNil(t, result.Actions)
	require.Empty(t, result.Actions)

	write := func(path, contents string) {
		t.Helper()
		require.NoError(t, os.WriteFile(filepath.Join(dir, path), []byte(contents), 0644))
	}
	write(".itch.toml", `
[[actions]]
name = "Play"
path = "Game{{EXT}}"
args = ["--demo"]
[[actions]]
name = "Carts"
path = "games"
[[actions]]
name = "Missing"
path = "missing"
[[actions]]
name = "Web"
path = "https://itch.io"
`)
	write("Game", "#!/bin/sh\nexit 0\n")
	write("Game.exe", "unrecognized")
	write("other.sh", "#!/bin/sh\nexit 0\n")
	require.NoError(t, os.Mkdir(filepath.Join(dir, "games"), 0755))
	cart := "pico-8 cartridge // http://www.pico-8.com\nversion 27\n__lua__\nfunction _draw() cls() end\n"
	write("games/a.p8", cart)
	write("games/b.p8", cart)
	write("other.p8", cart)
	before, err := os.Stat(filepath.Join(dir, "Game"))
	require.NoError(t, err)
	result, err = inspectFolder(t.Context(), &state.Consumer{}, dir, true)
	require.NoError(t, err)
	after, err := os.Stat(filepath.Join(dir, "Game"))
	require.NoError(t, err)
	require.Equal(t, before.Mode(), after.Mode())
	require.Equal(t, dir, result.InstallFolder)
	require.Len(t, result.Actions, 4)
	play := result.Actions[0]
	require.Equal(t, "Game{{EXT}}", play.Action.Path)
	require.Equal(t, []string{"--demo"}, play.Action.Args)
	require.Len(t, play.Matches, 2)
	require.Equal(t, "Game", play.Matches[0].RelativePath)
	require.Equal(t, dash.FlavorScript, play.Matches[0].Candidate.Flavor)
	require.Equal(t, "Game.exe", play.Matches[1].RelativePath)
	require.Nil(t, play.Matches[1].Candidate)
	var paths []string
	for _, match := range result.Actions[1].Matches {
		paths = append(paths, match.RelativePath)
	}
	require.ElementsMatch(t, []string{"games/a.p8", "games/b.p8"}, paths)
	for _, a := range result.Actions[2:] {
		require.NotNil(t, a.Matches)
		require.Empty(t, a.Matches)
	}
	require.Len(t, result.Candidates, 5)
}

func TestInspectActionFused(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"Game", "Game.exe"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), nil, 0644))
	}
	root, err := os.OpenRoot(dir)
	require.NoError(t, err)
	defer root.Close()
	action := manifest.Action{Path: "Game{{EXT}}", Platform: ox.PlatformWindows}
	candidates := []*dash.Candidate{
		{Path: "Game", Flavor: dash.FlavorNativeLinux},
		{Path: "Game.exe", Flavor: dash.FlavorNativeWindows},
		{Path: "Game.exe", Flavor: dash.FlavorLove},
	}
	matches := inspectAction(root, action, candidates)
	require.Len(t, matches, 2)
	require.Same(t, candidates[1], matches[0].Candidate)
	require.Same(t, candidates[2], matches[1].Candidate)
}

func TestInspectActionEmptyPath(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	require.NoError(t, err)
	defer root.Close()
	candidates := []*dash.Candidate{{Path: "demo.p8", Flavor: dash.FlavorPico8Cart}}
	require.Empty(t, inspectAction(root, manifest.Action{}, candidates))
	require.Len(t, inspectAction(root, manifest.Action{Path: "."}, candidates), 1)
}

func TestInspectActionCase(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, "games"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "games", "demo.p8"), nil, 0644))
	root, err := os.OpenRoot(dir)
	require.NoError(t, err)
	defer root.Close()

	cart := &dash.Candidate{Path: "games/demo.p8", Flavor: dash.FlavorPico8Cart}
	for _, tc := range []struct{ action, actual string }{
		{"Games/DEMO.p8", "games/demo.p8"},
		{"Games", "games"},
	} {
		// Exercise successful case-insensitive lookup even on Linux by
		// supplying the stat result for the file the action resolved to.
		info, err := root.Stat(filepath.FromSlash(tc.actual))
		require.NoError(t, err)
		_, matched := actionSuffix(root, tc.action, info, cart)
		require.True(t, matched)
	}

	// On a case-sensitive filesystem the differently cased tree is
	// distinct. On a case-insensitive one the action resolves to cart.
	err = os.Mkdir(filepath.Join(dir, "Games"), 0755)
	distinct := err == nil
	if distinct {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "Games", "DEMO.p8"), nil, 0644))
	} else {
		require.ErrorIs(t, err, os.ErrExist)
	}
	for _, path := range []string{"Games", "Games/DEMO.p8"} {
		matches := inspectAction(root, manifest.Action{Path: path}, []*dash.Candidate{cart})
		require.Len(t, matches, 1)
		if distinct {
			require.Nil(t, matches[0].Candidate)
		} else {
			require.Same(t, cart, matches[0].Candidate)
			require.Equal(t, cart.Path, matches[0].RelativePath)
		}
	}
}

func TestInspectActionSymlinks(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "install")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "bin", "games"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "bin", "run.sh"), []byte("#!/bin/sh\nexit 0\n"), 0755))
	cart := "pico-8 cartridge // http://www.pico-8.com\nversion 27\n__lua__\nfunction _draw() cls() end\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "bin", "games", "demo.p8"), []byte(cart), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(parent, "outside"), nil, 0644))
	if err := os.Symlink(filepath.Join("bin", "run.sh"), filepath.Join(dir, "start")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	require.NoError(t, os.Symlink(filepath.Join("bin", "games"), filepath.Join(dir, "carts")))
	require.NoError(t, os.Symlink("missing", filepath.Join(dir, "broken")))
	require.NoError(t, os.Symlink(filepath.Join("..", "outside"), filepath.Join(dir, "escape")))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".itch.toml"), []byte(`
[[actions]]
name = "play"
path = "start"
[[actions]]
name = "collection"
path = "carts"
[[actions]]
name = "single"
path = "carts/demo.p8"
[[actions]]
name = "broken"
path = "broken"
[[actions]]
name = "escape"
path = "escape"
`), 0644))
	result, err := inspectFolder(t.Context(), &state.Consumer{}, dir, false)
	require.NoError(t, err)
	require.Len(t, result.Actions, 5)
	require.Len(t, result.Candidates, 2)
	for i, want := range []struct{ entry, candidate string }{
		{"start", "bin/run.sh"},
		{"carts/demo.p8", "bin/games/demo.p8"},
		{"carts/demo.p8", "bin/games/demo.p8"},
	} {
		matches := result.Actions[i].Matches
		require.Len(t, matches, 1)
		require.Equal(t, want.entry, matches[0].RelativePath)
		require.NotNil(t, matches[0].Candidate)
		require.Equal(t, want.candidate, matches[0].Candidate.Path)
	}
	require.Empty(t, result.Actions[3].Matches)
	require.Empty(t, result.Actions[4].Matches)
}
