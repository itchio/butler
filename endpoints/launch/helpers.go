package launch

import (
	"context"
	"slices"
	"strings"

	"crawshaw.io/sqlite"
	"github.com/itchio/butler/butlerd"
	"github.com/itchio/butler/cmd/configure"
	"github.com/itchio/butler/cmd/operate"
	"github.com/itchio/butler/database/models"
	"github.com/itchio/butler/manager"
	"github.com/itchio/dash"
	itchio "github.com/itchio/go-itchio"
	"github.com/itchio/hades"
	"github.com/itchio/headway/state"
	"github.com/itchio/hush/bfs"
	"github.com/itchio/hush/manifest"
	"github.com/itchio/ox"
	"github.com/pkg/errors"
)

// resolveSandbox gives an explicit client preference precedence over the
// manifest opt-in.
func resolveSandbox(pref *bool, manifestOptIn bool) bool {
	if pref != nil {
		return *pref
	}
	return manifestOptIn
}

// resolveSandboxOptions resolves the sandbox-options tiers. An explicit
// client options object replaces everything below it as a whole: its
// fields aren't pointers, so sending a block is the only way a client
// can express false/empty knobs. Without one, cave settings merge over
// client defaults per knob; both are pointer-typed there, so an explicit
// false or empty list shadows a default. Returns nil when no tier says
// anything.
func resolveSandboxOptions(fromParams *butlerd.SandboxOptions, settings butlerd.CaveSettings, defaults *butlerd.LaunchDefaults) *butlerd.SandboxOptions {
	if fromParams != nil {
		return fromParams
	}

	opts := &butlerd.SandboxOptions{}
	any := false

	switch {
	case settings.SandboxType != nil:
		opts.Type = *settings.SandboxType
		any = true
	case defaults != nil && defaults.SandboxType != nil:
		opts.Type = *defaults.SandboxType
		any = true
	}

	switch {
	case settings.SandboxNoNetwork != nil:
		opts.NoNetwork = *settings.SandboxNoNetwork
		any = true
	case defaults != nil && defaults.SandboxNoNetwork != nil:
		opts.NoNetwork = *defaults.SandboxNoNetwork
		any = true
	}

	// defaults' list is a plain slice where empty means unset
	switch {
	case settings.SandboxAllowEnv != nil:
		opts.AllowEnv = *settings.SandboxAllowEnv
		any = true
	case defaults != nil && len(defaults.SandboxAllowEnv) > 0:
		opts.AllowEnv = defaults.SandboxAllowEnv
		any = true
	}

	if !any {
		return nil
	}
	return opts
}

func getUploadAndBuild(rc *butlerd.RequestContext, info withInstallFolderInfo) (upload *itchio.Upload, build *itchio.Build, err error) {
	consumer := rc.Consumer

	upload = info.cave.Upload
	build = info.cave.Build

	// attempt to refresh upload
	{
		client := rc.Client(info.access.APIKey)
		uploadRes, err := client.GetUpload(rc.Ctx, itchio.GetUploadParams{
			Credentials: info.access.Credentials,
			UploadID:    upload.ID,
		})
		if err != nil {
			consumer.Warnf("Could not refresh upload: %v", err)
		} else {
			upload = uploadRes.Upload
			rc.WithConn(func(conn *sqlite.Conn) {
				models.MustSave(conn, upload, hades.Assoc("Build"))
			})
			consumer.Debugf("Refreshed upload (last updated %s)", upload.UpdatedAt)
		}
	}

	consumer.Infof("Passed:")
	operate.LogUpload(consumer, upload, build)

	receiptIn, err := bfs.ReadReceipt(info.installFolder)
	if err != nil {
		return nil, nil, errors.WithStack(err)
	}

	receiptSaidOtherwise := false

	if receiptIn != nil {
		if receiptIn.Upload != nil {
			if upload == nil || upload.ID != receiptIn.Upload.ID {
				receiptSaidOtherwise = true
				upload = receiptIn.Upload
			}

			if receiptIn.Build != nil {
				if build == nil || build.ID != receiptIn.Build.ID {
					receiptSaidOtherwise = true
					build = receiptIn.Build
				}
			}
		}
	}

	if receiptSaidOtherwise {
		consumer.Warnf("Receipt had different data, switching to:")
		operate.LogUpload(consumer, upload, build)
	}

	return
}

type getTargetsParams struct {
	info withInstallFolderInfo
	// wrappers this machine has for executables of other platforms (wine)
	runners []manager.Runner
	// payload flavors the client runs itself, see LaunchGetTargetsParams
	runtimes []dash.Flavor
	// fill imports, glibc, SDL and display info on native candidates
	deepProbe bool
	// list an unpacked AppImage's AppRun instead of the image
	unpackedAppImages bool
}

type getTargetsResult struct {
	appManifest *manifest.Manifest
	targets     []*butlerd.LaunchTarget
}

func getTargets(rc *butlerd.RequestContext, params getTargetsParams) (*getTargetsResult, error) {
	consumer := rc.Consumer
	info := params.info

	installFolder := info.installFolder

	upload, _, err := getUploadAndBuild(rc, info)
	if err != nil {
		return nil, errors.WithStack(err)
	}

	appManifest, err := manifest.Read(installFolder)
	if err != nil {
		return nil, errors.WithStack(err)
	}

	verdict, err := configure.Do(rc.Ctx, configure.Params{
		Path:      installFolder,
		NoFilter:  true,
		DeepProbe: params.deepProbe,
		Consumer:  consumer,
	})
	if err != nil {
		return nil, errors.WithStack(err)
	}

	// Content uploads (soundtracks, source code, mods...) are not meant to
	// be run but often hold something runnable: a PICO-8 cart is source
	// code, a Doom WAD is a mod. The folder goes first so a lone
	// executable never launches on its own, short of a saved preference
	// or a client that disallows the shell strategy. A manifest that
	// fails to resolve (source code naming a build never made) must not
	// take the folder away.
	contentUpload := upload != nil && isContentUploadType(upload.Type)

	targets, err := resolveTargets(rc, appManifest, verdict, info, params.runners, params.runtimes, params.unpackedAppImages)
	if err != nil {
		if !contentUpload {
			return nil, err
		}
		consumer.Warnf("Could not resolve targets of a (%s) upload: %v", upload.Type, err)
	}

	browse := func(name, icon string) *butlerd.LaunchTarget {
		return &butlerd.LaunchTarget{
			Host: butlerd.LaunchHost{Runtime: info.runtime},
			Action: &manifest.Action{
				Name: name,
				Icon: icon,
				Path: ".",
			},
			Strategy: &butlerd.StrategyResult{
				FullTargetPath: installFolder,
				Strategy:       butlerd.LaunchStrategyShell,
			},
		}
	}

	if contentUpload {
		consumer.Infof("Upload is of type (%s), offering the folder first", upload.Type)
		// it stands in for any target that would only open the same folder
		targets = slices.DeleteFunc(targets, func(target *butlerd.LaunchTarget) bool {
			return opensFolder([]*butlerd.LaunchTarget{target}, installFolder)
		})
		targets = append([]*butlerd.LaunchTarget{browse("Open folder", "folder-open")}, targets...)
	}

	if len(targets) == 0 {
		consumer.Warnf("Falling back to shell strategy")
		targets = append(targets, browse(info.cave.Game.Title, ""))
	}

	return &getTargetsResult{
		appManifest,
		targets,
	}, nil
}

// opensFolder reports whether one of the targets already opens a folder.
func opensFolder(targets []*butlerd.LaunchTarget, folder string) bool {
	for _, target := range targets {
		if target.Strategy.Strategy == butlerd.LaunchStrategyShell && target.Strategy.FullTargetPath == folder {
			return true
		}
	}
	return false
}

// machine is what launch targets are resolved for: this computer, and the
// runners it has for other platforms' executables.
type machine struct {
	runtime ox.Runtime
	runners []manager.Runner
}

// placement is how a target runs here: on the computer itself, or through
// one of its runners.
type placement struct {
	// preferred first, none when the computer runs the target itself
	runners []manager.Runner
	// what the target is run as, the first runner's when there is one
	runtime ox.Runtime
}

func (p placement) applyTo(target *butlerd.LaunchTarget) {
	target.Host = butlerd.LaunchHost{Runtime: p.runtime}
	target.Runners = nil
	for _, runner := range p.runners {
		target.Runners = append(target.Runners, butlerd.LaunchRunner{Name: runner.Name})
	}
}

// runnerForTarget finds the runner a target is launched through. A runner
// requested for this launch has to be one of the target's, or the launch
// fails. So does the cave's saved one, for a target that needs a runner.
// With neither it is the target's first, and nil for a target the machine
// runs itself. A sandboxed launch fails if the sandbox can't be put around
// the runner.
func runnerForTarget(target *butlerd.LaunchTarget, runners []manager.Runner, requested string, saved string, sandbox bool) (*manager.Runner, error) {
	runner, err := pickRunner(target, runners, requested, saved)
	if err != nil {
		return nil, err
	}
	if runner != nil && sandbox && runner.OwnContainer {
		return nil, errors.WithStack(butlerd.CodeLaunchRunnerNoSandbox)
	}
	return runner, nil
}

func pickRunner(target *butlerd.LaunchTarget, runners []manager.Runner, requested string, saved string) (*manager.Runner, error) {
	var found []*manager.Runner
	for _, wanted := range target.Runners {
		for _, runner := range runners {
			if runner.Name == wanted.Name {
				found = append(found, &runner)
				break
			}
		}
	}

	if requested == "" && len(target.Runners) > 0 {
		requested = saved
	}
	if requested != "" {
		for _, runner := range found {
			if runner.Name == requested {
				return runner, nil
			}
		}
		return nil, errors.WithStack(butlerd.CodeLaunchRunnerNotAvailable)
	}

	if len(target.Runners) == 0 {
		return nil, nil
	}
	if len(found) == 0 {
		return nil, errors.Errorf("launch target needs runner (%s), which was not found", target.Runners[0].Name)
	}
	return found[0], nil
}

// placementFor returns how something runs here: on the computer itself,
// or for an executable of another platform, through a runner. A nil
// platform is anything that isn't tied to one.
func (m machine) placementFor(platform *ox.Platform) (placement, bool) {
	if platform == nil || *platform == m.runtime.Platform {
		return placement{runtime: m.runtime}, true
	}
	var runners []manager.Runner
	for _, runner := range m.runners {
		if runner.Platform == *platform {
			runners = append(runners, runner)
		}
	}
	if len(runners) == 0 {
		return placement{}, false
	}
	return placement{runners: runners, runtime: runners[0].Runtime()}, true
}

// resolveTargets lists the ways to launch what is in the install folder:
// the manifest's actions, or what a scan of the folder finds when no
// action applies. Each target is found once.
func resolveTargets(rc *butlerd.RequestContext,
	appManifest *manifest.Manifest,
	verdict *dash.Verdict,
	info withInstallFolderInfo,
	runners []manager.Runner,
	runtimes []dash.Flavor,
	unpackedAppImages bool,
) ([]*butlerd.LaunchTarget, error) {
	consumer := rc.Consumer

	m := machine{runtime: info.runtime}
	for _, runner := range runners {
		if runner.Platform != info.runtime.Platform {
			m.runners = append(m.runners, runner)
		}
	}

	var targets []*butlerd.LaunchTarget

	if appManifest == nil {
		consumer.Infof("No app manifest.")
	} else {
		failedActionCount := 0
		var firstActionErr error

		for _, action := range appManifest.Actions {
			target, err := resolveAction(rc.Ctx, consumer, m, info.installFolder, action, runtimes)
			if err != nil {
				failedActionCount++
				if firstActionErr == nil {
					firstActionErr = err
				}
				consumer.Warnf("Could not resolve launch target for action '%s': %v", action.Name, err)
				continue
			}
			if target == nil {
				consumer.Infof("Nothing here runs action '%s', skipping", action.Name)
				continue
			}
			targets = append(targets, target)
			consumer.Logf("%s", target.Strategy.String())
		}

		if len(targets) > 0 {
			return targets, nil
		}

		if failedActionCount > 0 {
			return nil, errors.Errorf(
				"failed to resolve %d/%d manifest actions (first error: %v)",
				failedActionCount, len(appManifest.Actions), firstActionErr,
			)
		}
	}

	consumer.Infof("Scanning the install folder for launch targets")
	filterParams := dash.FilterParams{
		OS:                m.runtime.OS(),
		Arch:              m.runtime.Arch(),
		Runtimes:          slices.Clone(runtimes),
		UnpackedAppImages: unpackedAppImages,
	}
	for _, runner := range m.runners {
		if runner.Platform == ox.PlatformWindows {
			filterParams.Runtimes = append(filterParams.Runtimes, dash.FlavorNativeWindows, dash.FlavorScriptWindows)
			break
		}
	}

	filtered := verdict.Filter(consumer, filterParams)
	for _, candidate := range filtered.Candidates {
		if dash.MatchesRuntime(candidate, runtimes) {
			target := RuntimeLaunchTarget(info.installFolder, candidate)
			here, _ := m.placementFor(nil)
			here.applyTo(target)
			targets = append(targets, target)
			continue
		}

		where, ok := m.placementFor(flavorToPlatform(candidate.Flavor))
		if !ok {
			consumer.Warnf("Nothing here runs (%s), skipping", candidate.Path)
			continue
		}
		target, err := CandidateToLaunchTarget(consumer, info.installFolder, candidate)
		if err != nil {
			return nil, err
		}
		where.applyTo(target)
		// candidates that can't be launched fall back to opening their
		// folder, which is only worth offering once
		if target.Strategy.Strategy == butlerd.LaunchStrategyShell && opensFolder(targets, target.Strategy.FullTargetPath) {
			continue
		}
		targets = append(targets, target)
	}

	return targets, nil
}

// resolveAction turns a manifest action into a launch target. It returns
// nil when the action points at something this machine has no way to run,
// and an error when it points at nothing at all.
func resolveAction(ctx context.Context,
	consumer *state.Consumer,
	m machine,
	installFolder string,
	action manifest.Action,
	runtimes []dash.Flavor,
) (*butlerd.LaunchTarget, error) {
	finish := func(target *butlerd.LaunchTarget, where placement) *butlerd.LaunchTarget {
		where.applyTo(target)
		if action.Platform == "" {
			target.Action.Platform = where.runtime.Platform
		}
		if len(where.runners) == 0 {
			target = runtimeTargetForAction(ctx, consumer, target, runtimes)
		}
		return target
	}

	// {{EXT}} names a different file per platform: the one this computer
	// would run comes first, then the ones its runners would
	platforms := []ox.Platform{m.runtime.Platform}
	for _, runner := range m.runners {
		platforms = append(platforms, runner.Platform)
	}

	forMachine := action.RunsOn(m.runtime.Platform)
	resolved := false
	var firstErr error
	// a folder or a file to open is the last resort, used only once no
	// executable was found: "Game" can be a data folder next to "Game.exe"
	var opened *butlerd.LaunchTarget
	tried := make(map[string]bool)

	for i, platform := range platforms {
		expandFor := action.Platform
		if expandFor == "" {
			expandFor = platform
		}
		path := action.ExpandPath(expandFor, installFolder)
		if tried[path] {
			continue
		}
		tried[path] = true

		target, err := ActionToLaunchTarget(ctx, consumer, platform, installFolder, action)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		resolved = true

		if candidate := target.Strategy.Candidate; candidate != nil {
			if execPlatform := flavorToPlatform(candidate.Flavor); execPlatform != nil {
				// an executable runs wherever its platform does, whatever
				// the manifest says
				where, ok := m.placementFor(execPlatform)
				if !ok {
					continue
				}
				return finish(target, where), nil
			}
		}

		if i != 0 || !forMachine {
			continue
		}
		if target.Strategy.Strategy != butlerd.LaunchStrategyShell {
			// a script, jar, payload, page or link is the computer's to
			// run, and nothing a runner would find replaces it
			where, _ := m.placementFor(nil)
			return finish(target, where), nil
		}
		// off macOS an app bundle is a folder, not something to offer
		foreignBundle := m.runtime.Platform != ox.PlatformOSX &&
			strings.HasSuffix(strings.ToLower(target.Strategy.FullTargetPath), ".app")
		if !foreignBundle {
			opened = target
		}
	}

	if opened != nil {
		where, _ := m.placementFor(nil)
		return finish(opened, where), nil
	}
	// an action for another platform may name a file this build lacks
	if resolved || !forMachine {
		return nil, nil
	}
	return nil, firstErr
}

func isContentUploadType(uploadType itchio.UploadType) bool {
	switch uploadType {
	case "soundtrack", "book", "video", "documentation", "mod", "audio_assets", "graphical_assets", "sourcecode":
		return true
	}
	return false
}
