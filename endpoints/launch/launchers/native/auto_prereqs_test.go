package native

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/itchio/butler/butlerd"
	"github.com/itchio/butler/endpoints/launch"
	"github.com/itchio/dash"
	"github.com/itchio/headway/state"
	"github.com/stretchr/testify/require"
)

func TestAutoPrereqsSkipsExeThatIsNotAnExecutable(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "readme.exe"), []byte("not a program"), 0o644))

	ctx := context.Background()
	params := launch.LauncherParams{
		RequestContext: &butlerd.RequestContext{Ctx: ctx, Consumer: &state.Consumer{}},
		Ctx:            ctx,
		InstallFolder:  dir,
		Candidate:      &dash.Candidate{Flavor: dash.FlavorNativeWindows, Arch: dash.ArchAmd64},
	}

	names, err := handleAutoPrereqsWindows(params, nil)
	require.NoError(t, err)
	require.Empty(t, names)
}
