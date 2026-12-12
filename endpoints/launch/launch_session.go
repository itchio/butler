package launch

import (
	"context"
	"sync/atomic"
	"time"

	"crawshaw.io/sqlite"
	"github.com/itchio/butler/butlerd"
	"github.com/itchio/butler/butlerd/horror"
	"github.com/itchio/butler/database/models"
	itchio "github.com/itchio/go-itchio"
	"github.com/itchio/ox"
)

// withLaunchSession records the interval from the first started call until
// run returns. The executor decides whether an error represents a game crash.
// Returning before started leaves both local and remote play time untouched.
func withLaunchSession(rc *butlerd.RequestContext, info withInstallFolderInfo, run func(started func()) (crashed bool, err error)) error {
	consumer := rc.Consumer
	cave, access := info.cave, info.access
	ctx, cancel := context.WithCancel(rc.Ctx)
	defer cancel()
	started := make(chan time.Time, 1)
	ended := make(chan sessionEnd, 1)
	done := make(chan struct{})

	tracker := &sessionTracker{
		consumer:     consumer,
		client:       rc.Client(access.APIKey),
		gameID:       cave.GameID,
		uploadID:     cave.UploadID,
		buildID:      cave.BuildID,
		credentials:  access.Credentials,
		platform:     interactionPlatform(info.runtime),
		architecture: interactionArchitecture(info.runtime),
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
		defer close(done)
		defer horror.RecoverAndLog(consumer)
		tracker.run(ctx, started, ended)
	}()

	var localStartedAt atomic.Pointer[time.Time]
	crashed, err := run(func() {
		at := time.Now()
		if localStartedAt.CompareAndSwap(nil, &at) {
			started <- at
		}
	})
	end := sessionEnd{at: time.Now(), crashed: crashed}
	ended <- end

	// go-itchio's retry backoffs are not context-aware, so this is a soft bound.
	consumer.Debugf("Waiting on session watcher...")
	select {
	case <-done:
		consumer.Debugf("Session watcher completed")
	case <-time.After(finalSessionUpdateTimeout + sessionWatcherJoinGrace):
		consumer.Warnf("Timed out waiting on session watcher")
	}
	cancel()

	// Reload because the session watcher may have updated the cave.
	// Detached: play time must be recorded even when rc.Ctx was
	// cancelled by a force close.
	if startedAt := localStartedAt.Load(); startedAt != nil {
		dbErr := rc.WithConnDetached(func(conn *sqlite.Conn) {
			if fresh := models.CaveByID(conn, cave.ID); fresh != nil {
				fresh.RecordLocalPlayTime(end.at.Sub(*startedAt), end.at)
				fresh.Save(conn)
			}
		})
		if dbErr != nil {
			consumer.Warnf("Could not record local play time: %+v", dbErr)
		}
	}
	return err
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
