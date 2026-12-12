package launch

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/itchio/butler/butlerd"
	"github.com/itchio/butler/butlerd/messages"
	"github.com/itchio/dash"
	"github.com/itchio/headway/state"
	"github.com/itchio/hush/manifest"
	"github.com/pkg/errors"
)

func LaunchExternal(rc *butlerd.RequestContext, params butlerd.LaunchExternalParams) (*butlerd.LaunchExternalResult, error) {
	err := withLaunch(withLaunchParams{
		rc:        rc,
		caveID:    params.CaveID,
		profileID: params.ProfileID,
		reason:    "Launch.External",
	}, func(info withInstallFolderInfo) error {
		request := butlerd.ExternalLaunchParams{InstallFolder: info.installFolder}
		var action *manifest.Action
		if params.Target != nil {
			target, cwd, err := resolveExternalTarget(rc, info.installFolder, *params.Target)
			if err != nil {
				return err
			}
			request.Target = target
			request.WorkingDirectory = cwd
			action = target.Action
		}
		args, env, err := prepareLaunch(rc, info, action)
		if err != nil {
			return err
		}
		request.Args, request.Env = args, env
		return withLaunchSession(rc, info, func(started func()) (bool, error) {
			return runExternal(rc, request, started)
		})
	})
	if err != nil {
		return nil, err
	}
	return &butlerd.LaunchExternalResult{}, nil
}

func runExternal(rc *butlerd.RequestContext, request butlerd.ExternalLaunchParams, started func()) (bool, error) {
	spawn, err := messages.ExternalLaunch.Call(rc, request)
	if err != nil {
		return false, errors.WithStack(err)
	}
	if spawn.Started == nil {
		return false, errors.New("ExternalLaunch reply requires started")
	}
	if !*spawn.Started {
		return false, nil
	}

	started()
	exit, err := messages.ExternalLaunchWait.Call(rc, butlerd.ExternalLaunchWaitParams{})
	if err != nil {
		// Losing the connection tells us nothing about how the game exited.
		return false, errors.WithStack(err)
	}
	if exit.Crashed == nil {
		return false, errors.New("ExternalLaunch.Wait reply requires crashed")
	}
	return *exit.Crashed, nil
}

func resolveExternalTarget(rc *butlerd.RequestContext, folder string, selector butlerd.LaunchExternalSelector) (*butlerd.ExternalLaunchTarget, string, error) {
	path, err := filepath.Localize(selector.RelativePath)
	if err != nil {
		return nil, "", butlerd.CodeLaunchTargetNotFound
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, "", err
	}
	defer root.Close()
	stat, err := root.Stat(path)
	if err != nil {
		return nil, "", butlerd.CodeLaunchTargetNotFound
	}

	// Reuse the locked scan for matching and permission repair. Deep probing
	// reports dependencies but doesn't affect the identity of a candidate.
	snapshot, err := inspectFolder(rc.Ctx, rc.Consumer, folder, false)
	if err != nil {
		return nil, "", err
	}
	target, err := selectExternalTarget(snapshot, selector)
	if err != nil {
		return nil, "", err
	}
	if c := target.Candidate; c != nil && (c.Flavor == dash.FlavorNativeLinux || c.Flavor == dash.FlavorScript) {
		if err := repairLaunchPermissions(root, rc.Consumer, snapshot.Candidates); err != nil {
			return nil, "", err
		}
	}
	target.FullTargetPath = filepath.Join(folder, path)
	cwd := target.FullTargetPath
	if !stat.IsDir() {
		cwd = filepath.Dir(cwd)
	}
	return target, cwd, nil
}

// A bare path selects a scanned candidate. Only an explicitly selected
// manifest action can supply arguments or request a scoped key.
func selectExternalTarget(snapshot *butlerd.LaunchInspectResult, selector butlerd.LaunchExternalSelector) (*butlerd.ExternalLaunchTarget, error) {
	var matches []*butlerd.ExternalLaunchTarget
	consider := func(path string, c *dash.Candidate, action *manifest.Action) {
		if path != selector.RelativePath {
			return
		}
		if selector.Flavor != "" && (c == nil || selector.Flavor != c.Flavor) {
			return
		}
		matches = append(matches, &butlerd.ExternalLaunchTarget{
			RelativePath: path, Candidate: c, Action: action,
		})
	}
	if selector.ActionPath == "" {
		for _, c := range snapshot.Candidates {
			consider(c.Path, c, nil)
		}
	} else {
		for _, entry := range snapshot.Actions {
			if entry.Action.Name != selector.ActionName || entry.Action.Path != selector.ActionPath {
				continue
			}
			for _, match := range entry.Matches {
				consider(match.RelativePath, match.Candidate, &entry.Action)
			}
		}
	}
	if len(matches) != 1 {
		return nil, butlerd.CodeLaunchTargetNotFound
	}
	return matches[0], nil
}

// A launcher script can invoke siblings that also lost their executable
// bits. Let dash identify all affected files, then apply the changes through
// the install root so a symlink cannot redirect a repair outside the cave.
func repairLaunchPermissions(root *os.Root, consumer *state.Consumer, candidates []*dash.Candidate) error {
	// FixPermissions clears the mode of every candidate it is given.
	scratch := make([]*dash.Candidate, len(candidates))
	for i, c := range candidates {
		clone := *c
		scratch[i] = &clone
	}
	paths, err := dash.FixPermissions(&dash.Verdict{BasePath: root.Name(), Candidates: scratch}, dash.FixPermissionsParams{
		Consumer: consumer, DryRun: true,
	})
	if err != nil {
		return err
	}
	for _, path := range paths {
		if err := root.Chmod(filepath.FromSlash(path), 0755); err != nil {
			return err
		}
	}
	for _, c := range candidates {
		if slices.Contains(paths, c.Path) {
			c.Mode = c.Mode&^0777 | 0755
		}
	}
	return nil
}
