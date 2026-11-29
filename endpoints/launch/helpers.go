package launch

import (
	"context"
	"slices"
	"strings"

	"crawshaw.io/sqlite"
	validation "github.com/go-ozzo/ozzo-validation"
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
	info  withInstallFolderInfo
	hosts []manager.Host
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
	err := validation.ValidateStruct(&params,
		validation.Field(&params.hosts, validation.Required),
	)
	if err != nil {
		return nil, err
	}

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

	targets, err := resolveTargets(rc, appManifest, verdict, info, params.hosts, params.runtimes, params.unpackedAppImages)
	if err != nil {
		if !contentUpload {
			return nil, err
		}
		consumer.Warnf("Could not resolve targets of a (%s) upload: %v", upload.Type, err)
	}

	browse := func(name, icon string) *butlerd.LaunchTarget {
		return &butlerd.LaunchTarget{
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

// resolveTargets lists the ways to launch what is in the install folder:
// the manifest's actions, or what a scan of the folder finds when no
// action applies. Each target is found once and belongs to the one host
// that runs it: this machine, or for an executable of another platform,
// the host that wraps it (wine).
func resolveTargets(rc *butlerd.RequestContext,
	appManifest *manifest.Manifest,
	verdict *dash.Verdict,
	info withInstallFolderInfo,
	hosts []manager.Host,
	runtimes []dash.Flavor,
	unpackedAppImages bool,
) ([]*butlerd.LaunchTarget, error) {
	consumer := rc.Consumer

	native := manager.Host{Runtime: info.runtime}
	var wrappers []manager.Host
	for _, host := range hosts {
		if host.Wrapper != nil && host.Runtime.Platform != native.Runtime.Platform {
			wrappers = append(wrappers, host)
		}
	}

	var targets []*butlerd.LaunchTarget

	if appManifest == nil {
		consumer.Infof("No app manifest.")
	} else {
		failedActionCount := 0
		var firstActionErr error

		for _, action := range appManifest.Actions {
			target, err := resolveAction(rc.Ctx, consumer, native, wrappers, info.installFolder, action, runtimes)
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
		OS:                native.Runtime.OS(),
		Arch:              native.Runtime.Arch(),
		Runtimes:          slices.Clone(runtimes),
		UnpackedAppImages: unpackedAppImages,
	}
	for _, wrapper := range wrappers {
		if wrapper.Runtime.Platform == ox.PlatformWindows {
			filterParams.Runtimes = append(filterParams.Runtimes, dash.FlavorNativeWindows, dash.FlavorScriptWindows)
			break
		}
	}

	filtered := verdict.Filter(consumer, filterParams)
	for _, candidate := range filtered.Candidates {
		if dash.MatchesRuntime(candidate, runtimes) {
			targets = append(targets, RuntimeLaunchTarget(info.installFolder, native, candidate))
			continue
		}

		host, ok := hostFor(candidate, native, wrappers)
		if !ok {
			consumer.Warnf("Nothing here runs (%s), skipping", candidate.Path)
			continue
		}
		target, err := CandidateToLaunchTarget(consumer, info.installFolder, host, candidate)
		if err != nil {
			return nil, err
		}
		// candidates that can't be launched fall back to opening their
		// folder, which is only worth offering once
		if target.Strategy.Strategy == butlerd.LaunchStrategyShell && opensFolder(targets, target.Strategy.FullTargetPath) {
			continue
		}
		targets = append(targets, target)
	}

	return targets, nil
}

// hostFor returns the host that runs a candidate: this machine, unless it
// is an executable for another platform that a wrapper handles.
func hostFor(candidate *dash.Candidate, native manager.Host, wrappers []manager.Host) (manager.Host, bool) {
	platform := flavorToPlatform(candidate.Flavor)
	if platform == nil || *platform == native.Runtime.Platform {
		return native, true
	}
	for _, wrapper := range wrappers {
		if wrapper.Runtime.Platform == *platform {
			return wrapper, true
		}
	}
	return manager.Host{}, false
}

// resolveAction turns a manifest action into a launch target on the host
// that runs it. It returns nil when the action points at something no
// host here runs, and an error when it points at nothing at all.
func resolveAction(ctx context.Context,
	consumer *state.Consumer,
	native manager.Host,
	wrappers []manager.Host,
	installFolder string,
	action manifest.Action,
	runtimes []dash.Flavor,
) (*butlerd.LaunchTarget, error) {
	forNative := action.RunsOn(native.Runtime.Platform)
	resolved := false
	var firstErr error
	// pages, links, folders and payloads are this machine's to open, but
	// only once no host has found an executable: {{EXT}} expands per
	// platform, and "Game" can be a data folder next to "Game.exe"
	var opened *butlerd.LaunchTarget

	for _, host := range append([]manager.Host{native}, wrappers...) {
		target, err := ActionToLaunchTarget(ctx, consumer, host, installFolder, action)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		resolved = true
		isNative := host.Wrapper == nil

		if candidate := target.Strategy.Candidate; candidate != nil {
			if platform := flavorToPlatform(candidate.Flavor); platform != nil {
				// an executable belongs to the host for its platform,
				// whatever the manifest says
				if *platform != host.Runtime.Platform {
					continue
				}
				if isNative {
					target = runtimeTargetForAction(ctx, consumer, host, target, runtimes)
				}
				return target, nil
			}
		}

		// off macOS an app bundle is a folder, not something to offer
		foreignBundle := native.Runtime.Platform != ox.PlatformOSX &&
			strings.HasSuffix(strings.ToLower(target.Strategy.FullTargetPath), ".app")
		if isNative && forNative && !foreignBundle {
			opened = target
		}
	}

	if opened != nil {
		return runtimeTargetForAction(ctx, consumer, native, opened, runtimes), nil
	}
	// an action for another platform may name a file this build lacks
	if resolved || !forNative {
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
