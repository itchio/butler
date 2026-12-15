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
	layers []manager.CompatibilityLayer
	// fill imports, glibc, SDL and display info on native candidates
	deepProbe bool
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

	targets, err := resolveTargets(rc, appManifest, verdict, info, params.layers)
	if err != nil {
		if !contentUpload {
			return nil, err
		}
		consumer.Warnf("Could not resolve targets of a (%s) upload: %v", upload.Type, err)
	}

	browse := func(name, icon string) *butlerd.LaunchTarget {
		return &butlerd.LaunchTarget{
			Host:                butlerd.LaunchHost{Runtime: info.runtime},
			CompatibilityLayers: []butlerd.CompatibilityLayer{},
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
// layers it has for other platforms' executables.
type machine struct {
	runtime ox.Runtime
	layers  []manager.CompatibilityLayer
}

// placement is how a target runs here: on the computer itself, or through
// one of its layers.
type placement struct {
	// preferred first, none when the computer runs the target itself
	layers []manager.CompatibilityLayer
	// what the target is run as, the first layer's when there is one
	runtime ox.Runtime
}

func (p placement) applyTo(target *butlerd.LaunchTarget) {
	target.Host = butlerd.LaunchHost{Runtime: p.runtime}
	target.CompatibilityLayers = []butlerd.CompatibilityLayer{}
	for _, layer := range p.layers {
		target.CompatibilityLayers = append(target.CompatibilityLayers, butlerd.CompatibilityLayer{Name: layer.Name})
	}
}

// A saved layer applies only to targets that need one. An explicit
// request must match even when the target can run directly.
func compatibilityLayerForTarget(target *butlerd.LaunchTarget, layers []manager.CompatibilityLayer, requested string, saved string, sandbox bool) (*manager.CompatibilityLayer, error) {
	layer, err := pickCompatibilityLayer(target, layers, requested, saved)
	if err != nil {
		return nil, err
	}
	if layer != nil && sandbox && layer.OwnContainer {
		return nil, errors.WithStack(butlerd.CodeLaunchCompatibilityLayerNoSandbox)
	}
	return layer, nil
}

func pickCompatibilityLayer(target *butlerd.LaunchTarget, layers []manager.CompatibilityLayer, requested string, saved string) (*manager.CompatibilityLayer, error) {
	var found []*manager.CompatibilityLayer
	for _, wanted := range target.CompatibilityLayers {
		for _, layer := range layers {
			if layer.Name == wanted.Name {
				found = append(found, &layer)
				break
			}
		}
	}

	if requested == "" && len(target.CompatibilityLayers) > 0 {
		requested = saved
	}
	if requested != "" {
		for _, layer := range found {
			if layer.Name == requested {
				return layer, nil
			}
		}
		return nil, errors.WithStack(butlerd.CodeLaunchCompatibilityLayerNotAvailable)
	}

	if len(target.CompatibilityLayers) == 0 {
		return nil, nil
	}
	if len(found) == 0 {
		return nil, errors.Errorf("launch target needs compatibility layer (%s), which was not found", target.CompatibilityLayers[0].Name)
	}
	return found[0], nil
}

// placementFor returns how something runs here: on the computer itself,
// or for an executable of another platform, through a compatibility layer. A nil
// platform is anything that isn't tied to one.
func (m machine) placementFor(platform *ox.Platform) (placement, bool) {
	if platform == nil || *platform == m.runtime.Platform {
		return placement{runtime: m.runtime}, true
	}
	var layers []manager.CompatibilityLayer
	for _, layer := range m.layers {
		if layer.Platform == *platform {
			layers = append(layers, layer)
		}
	}
	if len(layers) == 0 {
		return placement{}, false
	}
	return placement{layers: layers, runtime: layers[0].Runtime()}, true
}

// resolveTargets lists the ways to launch what is in the install folder:
// the manifest's actions, or what a scan of the folder finds when no
// action applies. Each target is found once.
func resolveTargets(rc *butlerd.RequestContext,
	appManifest *manifest.Manifest,
	verdict *dash.Verdict,
	info withInstallFolderInfo,
	layers []manager.CompatibilityLayer,
) ([]*butlerd.LaunchTarget, error) {
	consumer := rc.Consumer

	m := machine{runtime: info.runtime}
	for _, layer := range layers {
		if layer.Platform != info.runtime.Platform {
			m.layers = append(m.layers, layer)
		}
	}

	var targets []*butlerd.LaunchTarget

	if appManifest == nil {
		consumer.Infof("No app manifest.")
	} else {
		failedActionCount := 0
		var firstActionErr error

		for _, action := range appManifest.Actions {
			target, err := resolveAction(rc.Ctx, consumer, m, info.installFolder, action)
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
		OS:   m.runtime.OS(),
		Arch: m.runtime.Arch(),
	}
	for _, layer := range m.layers {
		if layer.Platform == ox.PlatformWindows {
			filterParams.Runtimes = []dash.Flavor{dash.FlavorNativeWindows, dash.FlavorScriptWindows}
			break
		}
	}

	filtered := verdict.Filter(consumer, filterParams)
	for _, candidate := range filtered.Candidates {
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
) (*butlerd.LaunchTarget, error) {
	finish := func(target *butlerd.LaunchTarget, where placement) *butlerd.LaunchTarget {
		where.applyTo(target)
		if action.Platform == "" {
			target.Action.Platform = where.runtime.Platform
		}
		return target
	}

	// {{EXT}} names a different file per platform: the one this computer
	// would run comes first, then the ones its layers would
	platforms := []ox.Platform{m.runtime.Platform}
	for _, layer := range m.layers {
		platforms = append(platforms, layer.Platform)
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
			// run, and nothing a compatibility layer would find replaces it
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
