package native

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/itchio/butler/butlerd"
	"github.com/itchio/butler/endpoints/launch"
	"github.com/itchio/butler/manager"
	"github.com/itchio/dash"
	"github.com/itchio/headway/state"
	"github.com/stretchr/testify/require"
)

func TestUmuLaunch(t *testing.T) {
	for _, tc := range []struct {
		name       string
		script     string
		wantEvents []string
		wantError  bool
	}{
		{"warm", `echo "` + handoverLine + `" >&2
echo "INFO: Running 'steamrt4' using runtime 'host'" >&2
echo "game output" >&2`, []string{"LaunchRunning", "LaunchExited"}, false},
		{"setup failure", "exit 1", []string{"LaunchExited"}, true},
		{"quiet exit", "exit 0", []string{"LaunchExited"}, false},
		{"quick exit", `echo "` + handoverLine + `" >&2
exit 1`, []string{"LaunchRunning", "LaunchExited"}, true},
		{"cancel", "echo 'downloading' >&2\nexec sleep 30", []string{"LaunchCompatibilityLayerSetup", "LaunchExited"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			script := filepath.Join(dir, "umu-run")
			require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\n"+tc.script+"\n"), 0o755))
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			rc := &butlerd.RequestContext{Ctx: ctx, Consumer: &state.Consumer{}}
			var events []string
			var setupLines []butlerd.LaunchCompatibilityLayerSetupNotification
			for _, method := range []string{"LaunchCompatibilityLayerSetup", "LaunchRunning", "LaunchExited"} {
				rc.InterceptNotification(method, func(method string, p any) error {
					events = append(events, method)
					if method == "LaunchCompatibilityLayerSetup" {
						setupLines = append(setupLines, p.(butlerd.LaunchCompatibilityLayerSetupNotification))
						if tc.name == "cancel" {
							cancel()
						}
					}
					return nil
				})
			}
			starts := 0
			err := (&Launcher{}).Do(launch.LauncherParams{
				RequestContext: rc, Ctx: ctx,
				InstallFolder: dir, FullTargetPath: script,
				Candidate: &dash.Candidate{},
				CompatibilityLayer: &manager.CompatibilityLayer{
					Name: "umu", ProvidesPrereqs: true,
					Wrapper: manager.Wrapper{WrapperBinary: script},
				},
				SessionStarted: func() { starts++ },
			})
			if tc.wantError {
				require.ErrorContains(t, err, "Exit code")
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, tc.wantEvents, events)
			if tc.wantEvents[0] == "LaunchRunning" {
				require.Equal(t, 1, starts)
			} else {
				require.Zero(t, starts)
			}
			if tc.name == "cancel" {
				require.ErrorIs(t, ctx.Err(), context.Canceled)
				require.Equal(t, []butlerd.LaunchCompatibilityLayerSetupNotification{{Name: "umu", Message: "downloading"}}, setupLines)
			}
		})
	}
}
