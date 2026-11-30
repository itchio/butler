package launch

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	goerrors "errors"

	"github.com/pkg/errors"

	"crawshaw.io/sqlite"

	"github.com/itchio/butler/butlerd"
	"github.com/itchio/butler/butlerd/horror"
	"github.com/itchio/butler/butlerd/messages"
	"github.com/itchio/butler/cmd/operate"
	"github.com/itchio/butler/database/models"
	"github.com/itchio/butler/manager"
	"github.com/itchio/dash"
	"github.com/itchio/hush/manifest"

	"github.com/itchio/httpkit/neterr"
	"github.com/itchio/ox"

	itchio "github.com/itchio/go-itchio"
)

var ErrCandidateDisappeared = goerrors.New("candidate disappeared from disk!")

func Register(router *butlerd.Router) {
	messages.Launch.Register(router, Launch)
	messages.LaunchGetTargets.Register(router, GetTargets)
}

func Launch(rc *butlerd.RequestContext, params butlerd.LaunchParams) (*butlerd.LaunchResult, error) {
	consumer := rc.Consumer
	var res *butlerd.LaunchResult

	err := withInstallFolderLock(withInstallFolderLockParams{
		rc:        rc,
		caveID:    params.CaveID,
		profileID: params.ProfileID,
		reason:    "Launch",
	}, func(info withInstallFolderInfo) error {
		cave := info.cave
		installFolder := info.installFolder
		access := info.access
		runtime := info.runtime

		game := cave.Game
		settings := caveSettings(rc, cave)

		consumer.Infof("→ Launching %s", operate.GameToString(game))
		consumer.Infof("   (%s) is our install folder", installFolder)

		err := ensureLicenseAcceptance(rc, installFolder)
		if err != nil {
			return errors.WithStack(err)
		}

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

		var workingDirectory = ""
		var args = []string{}
		var env = make(map[string]string)
		env["ITCHIO_APP"] = "1"

		args = append(args, target.Action.Args...)
		fullTargetPath := target.Strategy.FullTargetPath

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

		err = requestAPIKeyIfNecessary(rc, target.Action, game, access, env)
		if err != nil {
			return errors.WithMessage(err, "While requesting API key")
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

		runner, err := runnerForTarget(target, runners, sandbox)
		if err != nil {
			return err
		}
		if runner != nil {
			consumer.Infof("Launching through (%s)", runner.Wrapper.WrapperBinary)
			if sandbox && runner.OwnContainer {
				consumer.Warnf("Not using the sandbox: (%s) runs games in a container of its own", runner.Name)
				sandbox = false
			}
		}

		tracksSession := launcherTracksSession(launcher)

		var (
			sessionWatcherDone chan struct{}
			sessionStartedChan chan time.Time
			sessionEndedChan   chan sessionEnd
			sessionCancel      context.CancelFunc
			startSessionOnce   sync.Once
			localStartedAt     atomic.Pointer[time.Time]
		)
		sessionStarted := func() {}

		if tracksSession {
			sessionWatcherDone = make(chan struct{})
			sessionStartedChan = make(chan time.Time, 1)
			sessionEndedChan = make(chan sessionEnd, 1)

			var sessionCtx context.Context
			sessionCtx, sessionCancel = context.WithCancel(rc.Ctx)
			defer sessionCancel()

			tracker := &sessionTracker{
				consumer:     consumer,
				client:       rc.Client(access.APIKey),
				gameID:       cave.GameID,
				uploadID:     cave.UploadID,
				buildID:      cave.BuildID,
				credentials:  access.Credentials,
				platform:     interactionPlatform(runtime),
				architecture: interactionArchitecture(runtime),
				persistSummary: func(summary *itchio.UserGameInteractionsSummary) {
					// detached: the final summary lands after a force close
					// has already cancelled rc.Ctx
					err := rc.WithConnDetached(func(conn *sqlite.Conn) {
						if err := models.SaveUserGameInteractionSummary(conn, access.ProfileID, cave.GameID, summary); err != nil {
							consumer.Warnf("Could not persist interaction summary: %+v", err)
						}
					})
					if err != nil {
						consumer.Warnf("Could not persist interaction summary: %+v", err)
					}
				},
			}

			go func() {
				defer close(sessionWatcherDone)
				defer horror.RecoverAndLog(consumer)
				tracker.run(sessionCtx, sessionStartedChan, sessionEndedChan)
			}()

			sessionStarted = func() {
				startSessionOnce.Do(func() {
					startedAt := time.Now()
					localStartedAt.Store(&startedAt)
					sessionStartedChan <- startedAt
				})
			}
		}

		launcherParams := LauncherParams{
			RequestContext: rc,
			Ctx:            rc.Ctx,

			FullTargetPath:   fullTargetPath,
			Candidate:        target.Strategy.Candidate,
			AppManifest:      targetRes.appManifest,
			Action:           target.Action,
			Sandbox:          sandbox,
			SandboxOptions:   resolveSandboxOptions(params.SandboxOptions, settings, params.Defaults),
			WorkingDirectory: workingDirectory,
			Args:             args,
			Env:              env,
			CommandTemplate:  commandTemplate,

			PrereqsDir:    params.PrereqsDir,
			ForcePrereqs:  params.ForcePrereqs,
			Access:        access.OnlyAPIKey(),
			InstallFolder: installFolder,
			Runner:        runner,
			PrefixFolder:  info.prefixFolder,

			SessionStarted: sessionStarted,
		}

		err = launcher.Do(launcherParams)
		launchEndedAt := time.Now()

		if tracksSession {
			sessionEndedChan <- sessionEnd{at: launchEndedAt, crashed: err != nil}

			// go-itchio's retry backoffs are not context-aware, so this is a soft bound.
			consumer.Debugf("Waiting on session watcher...")
			select {
			case <-sessionWatcherDone:
				consumer.Debugf("Session watcher completed")
			case <-time.After(finalSessionUpdateTimeout + sessionWatcherJoinGrace):
				consumer.Warnf("Timed out waiting on session watcher")
			}
			sessionCancel()

			// Reload because the session watcher may have updated the cave.
			// Detached: play time must be recorded even when rc.Ctx was
			// cancelled by a force close.
			if startedAt := localStartedAt.Load(); startedAt != nil {
				dbErr := rc.WithConnDetached(func(conn *sqlite.Conn) {
					if fresh := models.CaveByID(conn, cave.ID); fresh != nil {
						fresh.RecordLocalPlayTime(launchEndedAt.Sub(*startedAt), launchEndedAt)
						fresh.Save(conn)
					}
				})
				if dbErr != nil {
					consumer.Warnf("Could not record local play time: %+v", dbErr)
				}
			}
		}

		if err != nil {
			return err
		}

		res = &butlerd.LaunchResult{}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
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

func requestAPIKeyIfNecessary(rc *butlerd.RequestContext, manifestAction *manifest.Action, game *itchio.Game, access *operate.GameAccess, env map[string]string) error {
	consumer := rc.Consumer

	if manifestAction.Scope == "" {
		// nothing to do
		return nil
	}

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

func interactionPlatform(runtime ox.Runtime) itchio.SessionPlatform {
	switch runtime.Platform {
	case ox.PlatformLinux:
		return itchio.SessionPlatformLinux
	case ox.PlatformWindows:
		return itchio.SessionPlatformWindows
	case ox.PlatformOSX:
		return itchio.SessionPlatformMacOS
	}
	return itchio.SessionPlatform("")
}

func interactionArchitecture(runtime ox.Runtime) itchio.SessionArchitecture {
	switch runtime.Arch() {
	case "amd64":
		return itchio.SessionArchitectureAmd64
	case "arm64":
		return itchio.SessionArchitectureArm64
	case "386":
		return itchio.SessionArchitecture386
	case "arm":
		return itchio.SessionArchitectureArm
	}
	return itchio.SessionArchitecture("")
}
