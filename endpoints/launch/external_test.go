package launch

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/itchio/butler/butlerd"
	"github.com/itchio/butler/butlerd/jsonrpc2"
	"github.com/itchio/dash"
	"github.com/itchio/headway/state"
	"github.com/itchio/hush/manifest"
	"github.com/stretchr/testify/require"
)

func TestExternalSelector(t *testing.T) {
	native := &dash.Candidate{Path: "Game.exe", Flavor: dash.FlavorNativeWindows}
	love := &dash.Candidate{Path: native.Path, Flavor: dash.FlavorLove}
	play := butlerd.InspectedAction{
		Action:  manifest.Action{Name: "Play", Path: "Game{{EXT}}", Scope: "profile:me"},
		Matches: []butlerd.ActionMatch{{RelativePath: native.Path, Candidate: native}, {RelativePath: love.Path, Candidate: love}},
	}
	demo := play
	demo.Action.Name = "Demo"
	demo.Action.Scope = ""
	snapshot := &butlerd.LaunchInspectResult{
		Candidates: []*dash.Candidate{native, love},
		Actions:    []butlerd.InspectedAction{play, demo},
	}
	selector := butlerd.LaunchExternalSelector{RelativePath: native.Path}
	reject := func() {
		t.Helper()
		_, err := selectExternalTarget(snapshot, selector)
		require.ErrorIs(t, err, butlerd.CodeLaunchTargetNotFound)
	}
	reject()
	selector.Flavor = dash.FlavorLove
	target, err := selectExternalTarget(snapshot, selector)
	require.NoError(t, err)
	require.Nil(t, target.Action)
	require.Same(t, love, target.Candidate)

	selector.ActionName, selector.ActionPath = play.Action.Name, play.Action.Path
	target, err = selectExternalTarget(snapshot, selector)
	require.NoError(t, err)
	require.Equal(t, &play.Action, target.Action)
	require.Same(t, love, target.Candidate)
	selector.ActionPath = "Game.exe"
	reject()
	selector.ActionPath = play.Action.Path
	selector.Flavor = ""
	reject()
	selector.Flavor = dash.FlavorROM
	reject()
	selector.Flavor = dash.FlavorLove
	snapshot.Actions = append(snapshot.Actions, play)
	reject()
}

func TestExternalTargetPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix executable permissions")
	}
	dir := t.TempDir()
	rc := &butlerd.RequestContext{Ctx: t.Context(), Consumer: &state.Consumer{}}
	for _, name := range []string{"run.sh", "helper.sh"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nexit 0\n"), 0644))
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.lua"), []byte("function love.draw() end"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "conf.lua"), []byte(`function love.conf(t) t.version = "11.5" end`), 0644))
	checkExecutable := func(want bool) {
		t.Helper()
		for _, name := range []string{"run.sh", "helper.sh"} {
			stat, err := os.Stat(filepath.Join(dir, name))
			require.NoError(t, err)
			require.Equal(t, want, stat.Mode()&0100 != 0)
		}
	}
	_, cwd, err := resolveExternalTarget(rc, dir, butlerd.LaunchExternalSelector{RelativePath: ".", Flavor: dash.FlavorLove})
	require.NoError(t, err)
	require.Equal(t, dir, cwd)
	checkExecutable(false)
	_, _, err = resolveExternalTarget(rc, dir, butlerd.LaunchExternalSelector{RelativePath: "run.sh", Flavor: dash.FlavorROM})
	require.ErrorIs(t, err, butlerd.CodeLaunchTargetNotFound)
	checkExecutable(false)
	target, _, err := resolveExternalTarget(rc, dir, butlerd.LaunchExternalSelector{RelativePath: "run.sh", Flavor: dash.FlavorScript})
	require.NoError(t, err)
	checkExecutable(true)
	require.EqualValues(t, 0755, target.Candidate.Mode&0777)

	outside := filepath.Join(t.TempDir(), "outside")
	require.NoError(t, os.WriteFile(outside, nil, 0644))
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, "link")))
	_, _, err = resolveExternalTarget(rc, dir, butlerd.LaunchExternalSelector{RelativePath: "link"})
	require.ErrorIs(t, err, butlerd.CodeLaunchTargetNotFound)
	root, err := os.OpenRoot(dir)
	require.NoError(t, err)
	defer root.Close()
	require.Error(t, repairLaunchPermissions(root, rc.Consumer, []*dash.Candidate{{Path: "link", Flavor: dash.FlavorScript}}))
	stat, err := os.Stat(outside)
	require.NoError(t, err)
	require.Zero(t, stat.Mode()&0100)
}

type externalClient struct {
	jsonrpc2.Conn
	call func(string, any) error
}

func (c externalClient) Call(_ context.Context, method string, _ any, result any) error {
	return c.call(method, result)
}

func TestExternalCallbacks(t *testing.T) {
	yes, no := true, false
	for _, tc := range []struct {
		name                            string
		spawn, wait                     *bool
		failWait                        bool
		wantStarted, wantCrash, wantErr bool
	}{
		{"missing started", nil, nil, false, false, false, true},
		{"aborted", &no, nil, false, false, false, false},
		{"normal", &yes, &no, false, true, false, false},
		{"crash", &yes, &yes, false, true, true, false},
		{"missing crashed", &yes, nil, false, true, false, true},
		{"lost connection", &yes, nil, true, true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var events []string
			rc := &butlerd.RequestContext{Ctx: t.Context(), Conn: externalClient{call: func(method string, result any) error {
				events = append(events, method)
				switch reply := result.(type) {
				case *butlerd.ExternalLaunchResult:
					reply.Started = tc.spawn
				case *butlerd.ExternalLaunchWaitResult:
					if tc.failWait {
						return errors.New("disconnected")
					}
					reply.Crashed = tc.wait
				}
				return nil
			}}}
			crashed, err := runExternal(rc, butlerd.ExternalLaunchParams{}, func() { events = append(events, "started") })
			want := []string{"ExternalLaunch"}
			if tc.wantStarted {
				want = append(want, "started", "ExternalLaunch.Wait")
			}
			require.Equal(t, want, events)
			require.Equal(t, tc.wantCrash, crashed)
			require.Equal(t, tc.wantErr, err != nil)
		})
	}
}

func TestExternalAppRun(t *testing.T) {
	dir := t.TempDir()
	tree := filepath.Join(dir, "Game.AppImage.d")
	require.NoError(t, os.MkdirAll(filepath.Join(tree, "usr", "bin"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(tree, "usr", "bin", "game"), []byte("#!/bin/sh\nexit 0\n"), 0644))
	if err := os.Symlink(filepath.Join("usr", "bin", "game"), filepath.Join(tree, "AppRun")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	rc := &butlerd.RequestContext{Ctx: t.Context(), Consumer: &state.Consumer{}}
	target, cwd, err := resolveExternalTarget(rc, dir, butlerd.LaunchExternalSelector{
		RelativePath: "Game.AppImage.d/AppRun", Flavor: dash.FlavorScript,
	})
	require.NoError(t, err)
	require.Equal(t, tree, cwd)
	require.Equal(t, filepath.Join(tree, "AppRun"), target.FullTargetPath)
	require.Nil(t, target.Action)
}
