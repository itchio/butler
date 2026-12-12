package launch

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/itchio/butler/butlerd"
	"github.com/itchio/butler/cmd/configure"
	"github.com/itchio/butler/manager"
	"github.com/itchio/dash"
	"github.com/itchio/headway/state"
	"github.com/itchio/hush/manifest"
	"github.com/itchio/ox"
)

func linuxWithWine() (ox.Runtime, []manager.Runner) {
	native := ox.Runtime{Platform: ox.PlatformLinux, Is64: true}
	return native, []manager.Runner{
		{
			Name:     "wine",
			Platform: ox.PlatformWindows,
			Wrapper:  manager.Wrapper{WrapperBinary: "wine"},
		},
	}
}

func TestResolveTargets_AllManifestActionsFail(t *testing.T) {
	t.Parallel()

	runtime, wine := linuxWithWine()
	rc := &butlerd.RequestContext{Ctx: t.Context(), Consumer: &state.Consumer{}}
	info := withInstallFolderInfo{installFolder: t.TempDir(), runtime: runtime}

	appManifest := &manifest.Manifest{
		Actions: manifest.Actions{
			{
				Name: "Default",
				Path: "Missing{{EXT}}",
			},
		},
	}

	_, err := resolveTargets(rc, appManifest, &dash.Verdict{}, info, wine, nil, false)
	if err == nil {
		t.Fatalf("expected error when all manifest actions fail")
	}
	if !strings.Contains(err.Error(), "failed to resolve 1/1 manifest actions") {
		t.Fatalf("expected manifest failure error, got: %v", err)
	}
}

func TestResolveTargets_OneTargetPerAction(t *testing.T) {
	t.Parallel()

	installFolder := t.TempDir()
	for name, contents := range map[string]string{
		"index.html": "<p>hi</p>",
		"game.bat":   "@echo off\r\n",
	} {
		if err := os.WriteFile(filepath.Join(installFolder, name), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	runtime, wine := linuxWithWine()
	rc := &butlerd.RequestContext{Ctx: t.Context(), Consumer: &state.Consumer{}}
	info := withInstallFolderInfo{installFolder: installFolder, runtime: runtime}

	appManifest := &manifest.Manifest{
		Actions: manifest.Actions{
			{Name: "web", Path: "index.html"},
			{Name: "play", Path: "game.bat"},
			{Name: "configure", Path: "game.bat", Args: []string{"--config"}},
			{Name: "site", Path: "https://itch.io"},
			{Name: "folder", Path: "."},
		},
	}

	describe := func(runners []manager.Runner) []string {
		targets, err := resolveTargets(rc, appManifest, &dash.Verdict{}, info, runners, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		var res []string
		for _, target := range targets {
			runner := "native"
			if len(target.Runners) > 0 {
				runner = target.Runners[0].Name
			}
			res = append(res, target.Action.Name+" "+string(target.Strategy.Strategy)+" "+runner)
		}
		return res
	}

	// what this machine opens itself is never also handed to wine, and
	// actions on the same file stay apart
	want := []string{"web html native", "play native wine", "configure native wine", "site url native", "folder shell native"}
	if got := describe(wine); !slices.Equal(got, want) {
		t.Fatalf("with wine:\n got %v\nwant %v", got, want)
	}

	want = []string{"web html native", "site url native", "folder shell native"}
	if got := describe(nil); !slices.Equal(got, want) {
		t.Fatalf("without wine:\n got %v\nwant %v", got, want)
	}
}

func TestResolveTargets_ScanAddsWrappedExecutables(t *testing.T) {
	t.Parallel()

	runtime, wine := linuxWithWine()
	rc := &butlerd.RequestContext{Ctx: t.Context(), Consumer: &state.Consumer{}}
	info := withInstallFolderInfo{installFolder: t.TempDir(), runtime: runtime}
	verdict := &dash.Verdict{Candidates: []*dash.Candidate{
		{Path: "game.x86_64", Flavor: dash.FlavorNativeLinux, Arch: dash.ArchAmd64},
		{Path: "game.exe", Flavor: dash.FlavorNativeWindows},
	}}

	targets, err := resolveTargets(rc, nil, verdict, info, wine, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 2 || len(targets[0].Runners) != 0 || len(targets[1].Runners) != 1 {
		t.Fatalf("expected the native build, then the windows build under wine, got %+v", targets)
	}

	targets, err = resolveTargets(rc, nil, verdict, info, nil, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 1 || targets[0].Strategy.Candidate.Flavor != dash.FlavorNativeLinux {
		t.Fatalf("expected only the native build without wine, got %+v", targets)
	}
}

func TestResolveTargets_PartialManifestResolution(t *testing.T) {
	t.Parallel()

	installFolder := t.TempDir()
	runtime := ox.Runtime{Platform: ox.PlatformLinux, Is64: true}

	rc := &butlerd.RequestContext{Ctx: t.Context(), Consumer: &state.Consumer{}}
	info := withInstallFolderInfo{
		installFolder: installFolder,
		runtime:       runtime,
	}

	validActionDir := filepath.Join(installFolder, "Sample Evil App")
	if err := os.MkdirAll(validActionDir, 0o755); err != nil {
		t.Fatalf("creating valid action dir: %v", err)
	}

	appManifest := &manifest.Manifest{
		Actions: manifest.Actions{
			{
				Name: "Valid",
				Path: "Sample Evil App{{EXT}}",
			},
			{
				Name: "Missing",
				Path: "Missing{{EXT}}",
			},
		},
	}

	targets, err := resolveTargets(rc, appManifest, &dash.Verdict{}, info, nil, nil, false)
	if err != nil {
		t.Fatalf("expected no error when at least one native action resolves, got: %v", err)
	}
	if len(targets) == 0 {
		t.Fatalf("expected at least one resolved target")
	}
}

func TestResolveSandbox(t *testing.T) {
	t.Parallel()

	yes := true
	no := false

	tests := []struct {
		name          string
		pref          *bool
		manifestOptIn bool
		want          bool
	}{
		{"no preference, no opt-in", nil, false, false},
		{"no preference, manifest opts in", nil, true, true},
		{"forced on", &yes, false, true},
		{"forced on, manifest also opts in", &yes, true, true},
		{"forced off", &no, false, false},
		{"forced off overrides manifest opt-in", &no, true, false},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			got := resolveSandbox(tt.pref, tt.manifestOptIn)
			if got != tt.want {
				t.Errorf("resolveSandbox(%v, %v) = %v, want %v", tt.pref, tt.manifestOptIn, got, tt.want)
			}
		})
	}
}

func TestResolveSandboxOptions(t *testing.T) {
	t.Parallel()

	if got := resolveSandboxOptions(nil, butlerd.CaveSettings{}, nil); got != nil {
		t.Errorf("expected nil options when no tier says anything, got %+v", got)
	}

	yes := true
	no := false
	bubblewrap := butlerd.SandboxTypeBubblewrap

	noNetwork := true
	settings := butlerd.CaveSettings{
		SandboxNoNetwork: &noNetwork,
		SandboxAllowEnv:  &[]string{"DISPLAY"},
	}

	// an explicit params block replaces the lower tiers as a whole
	explicit := &butlerd.SandboxOptions{Type: butlerd.SandboxTypeFirejail}
	if got := resolveSandboxOptions(explicit, settings, nil); got != explicit {
		t.Errorf("expected explicit params to win as a whole, got %+v", got)
	}

	got := resolveSandboxOptions(nil, settings, nil)
	if got == nil || !got.NoNetwork || len(got.AllowEnv) != 1 || got.AllowEnv[0] != "DISPLAY" || got.Type != "" {
		t.Errorf("expected options built from settings, got %+v", got)
	}

	defaults := &butlerd.LaunchDefaults{
		SandboxType:      &bubblewrap,
		SandboxNoNetwork: &yes,
		SandboxAllowEnv:  []string{"PULSE_SERVER"},
	}

	got = resolveSandboxOptions(nil, butlerd.CaveSettings{}, defaults)
	if got == nil || got.Type != butlerd.SandboxTypeBubblewrap || !got.NoNetwork ||
		len(got.AllowEnv) != 1 || got.AllowEnv[0] != "PULSE_SERVER" {
		t.Errorf("expected options built from defaults, got %+v", got)
	}

	// a per-game override beats a default, including an explicit false
	settingsNoNetworkOff := butlerd.CaveSettings{SandboxNoNetwork: &no}
	got = resolveSandboxOptions(nil, settingsNoNetworkOff, defaults)
	if got == nil || got.NoNetwork {
		t.Errorf("expected settings' explicit false to beat the default true, got %+v", got)
	}

	// a present-but-empty per-game allowlist clears the default one
	settingsEmptyAllowEnv := butlerd.CaveSettings{SandboxAllowEnv: &[]string{}}
	got = resolveSandboxOptions(nil, settingsEmptyAllowEnv, defaults)
	if got == nil || len(got.AllowEnv) != 0 {
		t.Errorf("expected settings' empty allowlist to shadow the default, got %+v", got)
	}
}

func TestResolveTargets_Runtimes(t *testing.T) {
	t.Parallel()

	installFolder := t.TempDir()
	rom := make([]byte, 16+16384)
	copy(rom, "NES\x1a")
	if err := os.WriteFile(filepath.Join(installFolder, "game.nes"), rom, 0644); err != nil {
		t.Fatal(err)
	}

	runtime := ox.Runtime{Platform: ox.PlatformLinux, Is64: true}
	rc := &butlerd.RequestContext{Ctx: t.Context(), Consumer: &state.Consumer{}}
	info := withInstallFolderInfo{
		installFolder: installFolder,
		runtime:       runtime,
	}

	verdict, err := dash.Configure(context.Background(), installFolder, dash.ConfigureParams{Consumer: &state.Consumer{}})
	if err != nil {
		t.Fatal(err)
	}

	// no runtimes: the lone payload falls back to the shell strategy, as before
	targets, err := resolveTargets(rc, nil, verdict, info, nil, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 1 || targets[0].Strategy.Strategy != butlerd.LaunchStrategyShell {
		t.Fatalf("expected one shell target without runtimes, got %+v", targets)
	}

	// a runtime for another system changes nothing
	targets, err = resolveTargets(rc, nil, verdict, info, nil, []dash.Flavor{"rom:gba"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 1 || targets[0].Strategy.Strategy != butlerd.LaunchStrategyShell {
		t.Fatalf("expected one shell target with a non-matching runtime, got %+v", targets)
	}

	for _, runtimes := range [][]dash.Flavor{{"rom:nes"}, {"rom"}} {
		targets, err = resolveTargets(rc, nil, verdict, info, nil, runtimes, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(targets) != 1 {
			t.Fatalf("runtimes %v: expected one target, got %d", runtimes, len(targets))
		}
		s := targets[0].Strategy
		if s.Strategy != butlerd.LaunchStrategyRuntime {
			t.Fatalf("runtimes %v: expected runtime strategy, got %s", runtimes, s.Strategy)
		}
		if s.FullTargetPath != filepath.Join(installFolder, "game.nes") {
			t.Fatalf("runtimes %v: expected the ROM path, got %s", runtimes, s.FullTargetPath)
		}
		if s.Candidate == nil || s.Candidate.Flavor != dash.FlavorROM || s.Candidate.Engine.Details["system"] != "nes" {
			t.Fatalf("runtimes %v: candidate lacks ROM system: %+v", runtimes, s.Candidate)
		}
	}
}

func TestConfigure_DeepProbe(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" {
		t.Skip("needs a host ELF")
	}
	sh, err := os.ReadFile("/bin/sh")
	if err != nil {
		t.Skip("no /bin/sh")
	}
	installFolder := t.TempDir()
	if err := os.WriteFile(filepath.Join(installFolder, "sh"), sh, 0755); err != nil {
		t.Fatal(err)
	}

	for _, deep := range []bool{false, true} {
		verdict, err := configure.Do(context.Background(), configure.Params{
			Path:      installFolder,
			NoFilter:  true,
			DeepProbe: deep,
			Consumer:  &state.Consumer{},
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(verdict.Candidates) != 1 || verdict.Candidates[0].LinuxInfo == nil {
			t.Fatalf("deepProbe=%v: expected one linux candidate, got %+v", deep, verdict.Candidates)
		}
		hasImports := len(verdict.Candidates[0].LinuxInfo.Imports) > 0
		if hasImports != deep {
			t.Fatalf("deepProbe=%v: imports present=%v", deep, hasImports)
		}
	}
}

func TestResolveTargets_UnpackedAppImages(t *testing.T) {
	t.Parallel()

	runtime := ox.Runtime{Platform: ox.PlatformLinux, Is64: true}
	rc := &butlerd.RequestContext{Ctx: t.Context(), Consumer: &state.Consumer{}}
	info := withInstallFolderInfo{installFolder: t.TempDir(), runtime: runtime}
	verdict := &dash.Verdict{Candidates: []*dash.Candidate{
		{Path: "Game.AppImage", Depth: 0, Flavor: dash.FlavorNativeLinux, Arch: dash.ArchAmd64, LinuxInfo: &dash.LinuxInfo{AppImage: true}},
		{Path: "Game.AppImage.d/AppRun", Depth: 1, Flavor: dash.FlavorNativeLinux, Arch: dash.ArchAmd64, LinuxInfo: &dash.LinuxInfo{}},
	}}

	// the image wins the depth cut unless the client said it unpacks them
	for _, tc := range []struct {
		unpacked bool
		want     string
	}{{false, "Game.AppImage"}, {true, "Game.AppImage.d/AppRun"}} {
		targets, err := resolveTargets(rc, nil, verdict, info, nil, nil, tc.unpacked)
		if err != nil {
			t.Fatal(err)
		}
		if len(targets) != 1 || targets[0].Strategy.FullTargetPath != filepath.Join(info.installFolder, tc.want) {
			t.Fatalf("unpackedAppImages=%v: expected %s, got %+v", tc.unpacked, tc.want, targets)
		}
	}
}

func TestResolveTargets_ActionForAnotherPlatform(t *testing.T) {
	t.Parallel()

	runtime, wine := linuxWithWine()
	rc := &butlerd.RequestContext{Ctx: t.Context(), Consumer: &state.Consumer{}}
	info := withInstallFolderInfo{installFolder: t.TempDir(), runtime: runtime}
	verdict := &dash.Verdict{Candidates: []*dash.Candidate{
		{Path: "game.x86_64", Flavor: dash.FlavorNativeLinux, Arch: dash.ArchAmd64},
	}}

	// a windows-only action naming a file this build does not ship is not
	// a broken manifest: the folder is scanned as if it had none
	appManifest := &manifest.Manifest{
		Actions: manifest.Actions{
			{Name: "config", Path: "config.exe", Platform: ox.PlatformWindows},
		},
	}

	for _, runners := range [][]manager.Runner{wine, nil} {
		targets, err := resolveTargets(rc, appManifest, verdict, info, runners, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(targets) != 1 || targets[0].Strategy.Candidate.Flavor != dash.FlavorNativeLinux {
			t.Fatalf("expected the scanned linux build, got %+v", targets)
		}
	}
}

func TestResolveTargets_ExtAction(t *testing.T) {
	t.Parallel()

	exe, err := os.ReadFile(filepath.Join("testdata", "windows-executable.bin"))
	if err != nil {
		t.Fatal(err)
	}

	appManifest := &manifest.Manifest{
		Actions: manifest.Actions{
			{Name: "play", Path: "Game{{EXT}}"},
		},
	}

	for _, tc := range []struct {
		name string
		// what sits at "Game", next to Game.exe
		setup    func(path string) error
		want     string
		wantWine bool
	}{
		{
			name:     "only the windows executable",
			setup:    func(path string) error { return nil },
			want:     "Game.exe",
			wantWine: true,
		},
		{
			name:     "a data folder of the same name",
			setup:    func(path string) error { return os.Mkdir(path, 0o755) },
			want:     "Game.exe",
			wantWine: true,
		},
		{
			name:  "a launcher script for this machine",
			setup: func(path string) error { return os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755) },
			want:  "Game",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			installFolder := t.TempDir()
			if err := os.WriteFile(filepath.Join(installFolder, "Game.exe"), exe, 0o644); err != nil {
				t.Fatal(err)
			}
			if err := tc.setup(filepath.Join(installFolder, "Game")); err != nil {
				t.Fatal(err)
			}

			runtime, wine := linuxWithWine()
			rc := &butlerd.RequestContext{Ctx: t.Context(), Consumer: &state.Consumer{}}
			info := withInstallFolderInfo{installFolder: installFolder, runtime: runtime}

			targets, err := resolveTargets(rc, appManifest, &dash.Verdict{}, info, wine, nil, false)
			if err != nil {
				t.Fatal(err)
			}
			if len(targets) != 1 {
				t.Fatalf("expected one target, got %+v", targets)
			}
			got := filepath.Base(targets[0].Strategy.FullTargetPath)
			gotWine := len(targets[0].Runners) > 0
			if got != tc.want || gotWine != tc.wantWine {
				t.Fatalf("got %s (wine: %v), want %s (wine: %v)", got, gotWine, tc.want, tc.wantWine)
			}
		})
	}
}

func TestResolveTargets_SeveralRunners(t *testing.T) {
	t.Parallel()

	runtime, wine := linuxWithWine()
	runners := append([]manager.Runner{{Name: "umu", Platform: ox.PlatformWindows}}, wine...)
	rc := &butlerd.RequestContext{Ctx: t.Context(), Consumer: &state.Consumer{}}
	info := withInstallFolderInfo{installFolder: t.TempDir(), runtime: runtime}
	verdict := &dash.Verdict{Candidates: []*dash.Candidate{
		{Path: "game.exe", Flavor: dash.FlavorNativeWindows},
	}}

	targets, err := resolveTargets(rc, nil, verdict, info, runners, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 1 {
		t.Fatalf("expected one target for the executable, got %+v", targets)
	}
	var names []string
	for _, runner := range targets[0].Runners {
		names = append(names, runner.Name)
	}
	if !slices.Equal(names, []string{"umu", "wine"}) {
		t.Fatalf("expected both runners, preferred first, got %v", names)
	}

	runner, err := runnerForTarget(targets[0], runners, "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if runner == nil || runner.Name != "umu" {
		t.Fatalf("expected the launch to go through the first runner, got %+v", runner)
	}

	runners[0].OwnContainer = true
	_, err = runnerForTarget(targets[0], runners, "", "", true)
	if !errors.Is(err, butlerd.CodeLaunchRunnerNoSandbox) {
		t.Fatalf("expected a sandboxed launch not to switch runners but fail, got %v", err)
	}
	runner, err = runnerForTarget(targets[0], runners, "wine", "", true)
	if err != nil || runner.Name != "wine" {
		t.Fatalf("expected a sandboxed launch through wine, got %+v, %v", runner, err)
	}

	// the launch's own request, then the cave's saved choice
	for _, tc := range []struct {
		requested, saved, want string
	}{
		{"", "wine", "wine"},
		{"wine", "", "wine"},
		{"umu", "wine", "umu"},
		{"wine", "retroarch", "wine"},
	} {
		runner, err = runnerForTarget(targets[0], runners, tc.requested, tc.saved, false)
		if err != nil {
			t.Fatal(err)
		}
		if runner == nil || runner.Name != tc.want {
			t.Fatalf("requested (%s), saved (%s): expected (%s), got %+v", tc.requested, tc.saved, tc.want, runner)
		}
	}

	// a request that can't be met fails, whatever is saved
	notAvailable := func(target *butlerd.LaunchTarget, requested string) {
		t.Helper()
		_, err := runnerForTarget(target, runners, requested, "wine", false)
		if !errors.Is(err, butlerd.CodeLaunchRunnerNotAvailable) {
			t.Fatalf("requesting (%s): expected CodeLaunchRunnerNotAvailable, got %v", requested, err)
		}
	}
	notAvailable(targets[0], "retroarch")
	notAvailable(&butlerd.LaunchTarget{}, "wine")

	_, err = runnerForTarget(targets[0], runners, "", "retroarch", false)
	if !errors.Is(err, butlerd.CodeLaunchRunnerNotAvailable) {
		t.Fatalf("expected a saved runner the target doesn't have to fail, got %v", err)
	}
	// the saved runner is for the cave's targets that need one
	runner, err = runnerForTarget(&butlerd.LaunchTarget{}, runners, "", "wine", false)
	if err != nil || runner != nil {
		t.Fatalf("expected a target the machine runs to ignore the saved runner, got %+v, %v", runner, err)
	}
}

func TestPrepareLaunchUnscoped(t *testing.T) {
	rc := &butlerd.RequestContext{Ctx: t.Context(), Consumer: &state.Consumer{}}
	info := withInstallFolderInfo{}
	action := &manifest.Action{Args: []string{"--windowed"}}
	args, env, err := prepareLaunch(rc, info, action)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(args, action.Args) {
		t.Fatalf("unexpected launch arguments: %v", args)
	}
	// Execution can add runner-specific settings without changing the
	// manifest or a subsequent launch's base environment.
	args[0] = "--fullscreen"
	env["WINEPREFIX"] = "/prefix"
	if action.Args[0] != "--windowed" {
		t.Fatal("launcher mutated the manifest arguments")
	}

	args, env, err = prepareLaunch(rc, info, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(args) != 0 || len(env) != 1 || env["ITCHIO_APP"] != "1" {
		t.Fatal("launch without an action should only set ITCHIO_APP")
	}
}
