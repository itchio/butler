package launch

import (
	goerrors "errors"
	"fmt"

	"github.com/itchio/butler/butlerd"
	"github.com/itchio/butler/butlerd/messages"
	"github.com/itchio/butler/cmd/operate"
	"github.com/itchio/butler/manager"
	"github.com/itchio/dash"
	itchio "github.com/itchio/go-itchio"
	"github.com/itchio/httpkit/neterr"
	"github.com/itchio/hush/manifest"
	"github.com/pkg/errors"
)

var ErrCandidateDisappeared = goerrors.New("candidate disappeared from disk!")

func Register(router *butlerd.Router) {
	messages.Launch.Register(router, Launch)
	messages.LaunchGetTargets.Register(router, GetTargets)
	messages.LaunchInspect.Register(router, Inspect)
	messages.LaunchExternal.Register(router, LaunchExternal)
}

func Launch(rc *butlerd.RequestContext, params butlerd.LaunchParams) (*butlerd.LaunchResult, error) {
	consumer := rc.Consumer

	err := withLaunch(withLaunchParams{
		rc:        rc,
		caveID:    params.CaveID,
		profileID: params.ProfileID,
		reason:    "Launch",
	}, func(info withInstallFolderInfo) error {
		settings := caveSettings(rc, info.cave)

		var runtimes []dash.Flavor
		for _, r := range params.Runtimes {
			runtimes = append(runtimes, dash.Flavor(r))
		}
		runners := manager.FindRunners(rc.Consumer)
		targetRes, err := getTargets(rc, getTargetsParams{
			info:              info,
			runners:           runners,
			runtimes:          runtimes,
			unpackedAppImages: params.UnpackedAppImages,
		})
		if err != nil {
			return err
		}
		targets := targetRes.targets

		var target *butlerd.LaunchTarget
		if len(targets) == 0 {
			return errors.WithStack(butlerd.CodeNoLaunchCandidates)
		}

		if params.Target != "" {
			// an explicit per-launch target is an API contract: fail rather
			// than surprising a non-interactive caller with a picker callback.
			// Matched against the unfiltered list so a disallowed strategy is
			// reported as such rather than as "not found".
			target = findTarget(targets, params.Target)
			if target == nil {
				consumer.Errorf("Requested target (%s) matched none of the (%d) targets", params.Target, len(targets))
				return errors.WithStack(butlerd.CodeLaunchTargetNotFound)
			}
			if !strategyAllowed(params.AllowedStrategies, target.Strategy.Strategy) {
				consumer.Errorf("Requested target (%s) uses strategy (%s), which the client declared it cannot serve %v",
					params.Target, target.Strategy.Strategy, params.AllowedStrategies)
				return errors.WithStack(butlerd.CodeLaunchStrategyNotAllowed)
			}
			consumer.Infof("Using requested target (%s):", params.Target)
			consumer.Logf("%s", target.Strategy.String())
		} else {
			// filter before selection so a game with both servable and
			// unservable targets launches without a needless rejection
			allowedTargets := targets
			if len(params.AllowedStrategies) > 0 {
				var filtered []*butlerd.LaunchTarget
				for _, t := range targets {
					if strategyAllowed(params.AllowedStrategies, t.Strategy.Strategy) {
						filtered = append(filtered, t)
					}
				}
				if len(filtered) == 0 {
					consumer.Warnf("None of the (%d) targets use a strategy the client can serve %v",
						len(targets), params.AllowedStrategies)
					return errors.WithStack(butlerd.CodeLaunchStrategyNotAllowed)
				}
				allowedTargets = filtered
			}

			if preferred := settings.LaunchTarget; preferred != "" {
				// a preference matching nothing is stale and falls through to
				// normal selection, but one matching a target this client
				// can't serve is a live user choice: refuse instead of
				// silently launching something else. Matched against the
				// unfiltered list to tell the two apart.
				target = findTarget(targets, preferred)
				if target != nil && !strategyAllowed(params.AllowedStrategies, target.Strategy.Strategy) {
					consumer.Warnf("Preferred target (%s) uses strategy (%s), which the client declared it cannot serve %v",
						preferred, target.Strategy.Strategy, params.AllowedStrategies)
					return errors.WithStack(butlerd.CodeLaunchStrategyNotAllowed)
				}
				if target != nil {
					consumer.Infof("Using preferred target (%s):", preferred)
					consumer.Logf("%s", target.Strategy.String())
				} else {
					consumer.Warnf("Preferred target (%s) matched none of the (%d) targets, using normal selection", preferred, len(allowedTargets))
				}
			}

			targets = allowedTargets
		}

		if target != nil {
			// preferred target found above
		} else if len(targets) == 1 {
			consumer.Infof("Single target, picking it:")
			target = targets[0]
			consumer.Logf("%s", target.Strategy.String())
		} else {
			consumer.Infof("Found (%d) targets, asking client to pick via PickManifestAction", len(targets))
			var actions []*manifest.Action
			for _, t := range targets {
				actions = append(actions, t.Action)
			}

			r, err := messages.PickManifestAction.Call(rc, butlerd.PickManifestActionParams{
				Actions: actions,
			})
			if err != nil {
				consumer.Warnf("PickManifestAction call failed")
				return errors.WithStack(err)
			}

			if r.Index < 0 {
				consumer.Warnf("PickManifestAction call aborted (Index < 0)")
				return errors.WithStack(butlerd.CodeOperationAborted)
			}

			if r.Index >= len(targets) {
				return errors.Errorf("PickManifestAction picked index %d, but only %d targets were offered", r.Index, len(targets))
			}

			target = targets[r.Index]
			consumer.Infof("Target picked:")
			consumer.Logf("%s", target.Strategy.String())
		}

		consumer.Infof("→ Using strategy (%s)", target.Strategy.Strategy)
		consumer.Infof("  target (%s)", target.Strategy.FullTargetPath)
		consumer.Infof("  as (%s)", target.Host.Runtime)

		launcher := launchers[target.Strategy.Strategy]
		if launcher == nil {
			err := fmt.Errorf("no launcher for strategy (%s)", target.Strategy.Strategy)
			return errors.WithStack(err)
		}

		// per-game settings apply when the client leaves a knob unset, so
		// clients that don't resolve settings themselves (headless) match
		// the app's behavior
		commandTemplate := params.CommandTemplate
		if commandTemplate == "" {
			commandTemplate = settings.CommandTemplate
		}
		if commandTemplate != "" && target.Strategy.Strategy != butlerd.LaunchStrategyNative {
			consumer.Warnf("Custom command template does not apply to %s launches", target.Strategy.Strategy)
		}

		args, env, err := prepareLaunch(rc, info, target.Action)
		if err != nil {
			return err
		}

		sandboxPref := params.Sandbox
		if sandboxPref == nil {
			sandboxPref = settings.Sandbox
		}
		if sandboxPref == nil && params.Defaults != nil {
			sandboxPref = params.Defaults.Sandbox
		}
		sandbox := resolveSandbox(sandboxPref, target.Action.Sandbox)
		if target.Action.Sandbox {
			if sandbox {
				consumer.Infof("Enabling sandbox because of manifest opt-in")
			} else {
				consumer.Infof("Ignoring manifest sandbox opt-in: sandbox explicitly disabled for this game")
			}
		}

		runner, err := runnerForTarget(target, runners, params.Runner, settings.Runner, sandbox)
		if err != nil {
			return err
		}
		if runner != nil {
			consumer.Infof("Launching through (%s)", runner.Wrapper.WrapperBinary)
		}

		launcherParams := LauncherParams{
			RequestContext: rc,
			Ctx:            rc.Ctx,

			FullTargetPath:  target.Strategy.FullTargetPath,
			Candidate:       target.Strategy.Candidate,
			AppManifest:     targetRes.appManifest,
			Action:          target.Action,
			Sandbox:         sandbox,
			SandboxOptions:  resolveSandboxOptions(params.SandboxOptions, settings, params.Defaults),
			Args:            args,
			Env:             env,
			CommandTemplate: commandTemplate,

			PrereqsDir:    params.PrereqsDir,
			ForcePrereqs:  params.ForcePrereqs,
			Access:        info.access.OnlyAPIKey(),
			InstallFolder: info.installFolder,
			Runner:        runner,
			PrefixFolder:  info.prefixFolder,

			SessionStarted: func() {},
		}

		if !launcherTracksSession(launcher) {
			return launcher.Do(launcherParams)
		}
		return withLaunchSession(rc, info, func(started func()) (bool, error) {
			launcherParams.SessionStarted = started
			err := launcher.Do(launcherParams)
			return err != nil, err
		})
	})
	if err != nil {
		return nil, err
	}
	return &butlerd.LaunchResult{}, nil
}

func strategyAllowed(allowed []butlerd.LaunchStrategy, s butlerd.LaunchStrategy) bool {
	if len(allowed) == 0 {
		return true
	}
	for _, a := range allowed {
		if a == s {
			return true
		}
	}
	return false
}

// prepareLaunch builds the arguments and itch environment for the chosen
// action. A client launching its own executable may have no manifest action.
func prepareLaunch(rc *butlerd.RequestContext, info withInstallFolderInfo, action *manifest.Action) ([]string, map[string]string, error) {
	env := map[string]string{"ITCHIO_APP": "1"}
	args := []string{}
	if action == nil {
		return args, env, nil
	}
	args = append(args, action.Args...)
	if action.Scope != "" {
		if err := requestAPIKey(rc, action, info.cave.Game, info.access, env); err != nil {
			return nil, nil, errors.WithMessage(err, "While requesting API key")
		}
	}
	return args, env, nil
}

func requestAPIKey(rc *butlerd.RequestContext, manifestAction *manifest.Action, game *itchio.Game, access *operate.GameAccess, env map[string]string) error {
	consumer := rc.Consumer

	const onlyPermittedScope = "profile:me"
	if manifestAction.Scope != onlyPermittedScope {
		err := fmt.Errorf("Game asked for scope (%s), asking for permission is unimplemented for now", manifestAction.Scope)
		return errors.WithStack(err)
	}

	client := rc.Client(access.APIKey)

	res, err := client.Subkey(rc.Ctx, itchio.SubkeyParams{
		GameID: game.ID,
		Scope:  manifestAction.Scope,
	})
	if err != nil {
		if neterr.IsNetworkError(err) {
			consumer.Infof("No Internet connection, integration API won't be available")
			env["ITCHIO_OFFLINE_MODE"] = "1"
			return nil
		}
		return errors.WithStack(err)
	}

	consumer.Infof("Got subkey (%d chars, expires %s)", len(res.Key), res.ExpiresAt)
	env["ITCHIO_API_KEY"] = res.Key
	env["ITCHIO_API_KEY_EXPIRES_AT"] = res.ExpiresAt
	return nil
}
