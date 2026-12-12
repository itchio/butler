package operate

import (
	"context"
	"os"

	"crawshaw.io/sqlite"
	"github.com/itchio/butler/butlerd"
	"github.com/itchio/butler/butlerd/messages"
	"github.com/itchio/butler/cmd/wipe"
	"github.com/itchio/butler/database/models"
	"github.com/itchio/butler/manager/runlock"
	"github.com/itchio/hush"
	"github.com/itchio/hush/bfs"
	"github.com/itchio/hush/installers"
	"github.com/pkg/errors"
)

func UninstallPerform(ctx context.Context, rc *butlerd.RequestContext, params butlerd.UninstallPerformParams) error {
	consumer := rc.Consumer
	// Release the connection while waiting. A running game needs a
	// connection to record its session before it releases the lock.
	installFolder := rc.WithConnString(func(conn *sqlite.Conn) string {
		cave := models.CaveByID(conn, params.CaveID)
		if cave == nil {
			return ""
		}
		return cave.GetInstallFolder(conn)
	})
	if installFolder == "" {
		return butlerd.CodeInstallFolderDisappeared
	}

	rlock := runlock.New(consumer, installFolder)
	err := rlock.Lock(ctx, "uninstall")
	missing := false
	if err == nil {
		defer rlock.Unlock()
	} else {
		// Only skip locking if the installation itself is gone. A broken
		// .itch directory can also cause a file-not-found error.
		_, statErr := os.Stat(installFolder)
		if !os.IsNotExist(err) || !os.IsNotExist(statErr) {
			return errors.WithStack(err)
		}
		missing = true
	}

	// A previous operation could have removed or moved this cave.
	var cave *models.Cave
	if !rc.WithConnBool(func(conn *sqlite.Conn) bool {
		cave = models.CaveByID(conn, params.CaveID)
		return cave != nil && cave.GetInstallFolder(conn) == installFolder
	}) {
		return butlerd.CodeInstallFolderDisappeared
	}

	if missing {
		consumer.Infof("Install folder already gone, removing cave (%s)", cave.ID)
	} else if params.Hard {
		consumer.Opf("Performing hard uninstall for (%s)", cave.ID)
	} else {
		consumer.Opf("Performing graceful uninstall for (%s)", cave.ID)

		var installerType = hush.InstallerTypeUnknown

		receipt, err := bfs.ReadReceipt(installFolder)
		if err != nil {
			consumer.Warnf("Could not read receipt: %s", err.Error())
		}

		if receipt != nil && receipt.InstallerName != "" {
			installerType = (hush.InstallerType)(receipt.InstallerName)
		}

		consumer.Infof("Will use installer (%s)", installerType)
		manager := installers.GetManager(installerType)
		if manager == nil {
			// TODO: detect common uninstallers?
			consumer.Warnf("No manager for installer (%s)", installerType)
			consumer.Infof("Falling back to archive")

			manager = installers.GetManager("archive")
			if manager == nil {
				return errors.New("archive install manager not found, can't uninstall")
			}
		}

		managerUninstallParams := hush.UninstallParams{
			InstallFolderPath: installFolder,
			Consumer:          consumer,
			Receipt:           receipt,
		}

		err = messages.TaskStarted.Notify(rc, butlerd.TaskStartedNotification{
			Reason: butlerd.TaskReasonUninstall,
			Type:   butlerd.TaskTypeUninstall,
		})
		if err != nil {
			return errors.WithStack(err)
		}

		consumer.Infof("Running uninstall manager...")
		rc.StartProgress()
		err = manager.Uninstall(managerUninstallParams)
		rc.EndProgress()

		if err != nil {
			return errors.WithStack(err)
		}

		err = messages.TaskSucceeded.Notify(rc, butlerd.TaskSucceededNotification{
			Type: butlerd.TaskTypeUninstall,
		})
		if err != nil {
			return errors.WithStack(err)
		}
	}

	prefixFolder := rc.WithConnString(func(conn *sqlite.Conn) string {
		prefix := cave.GetPrefixFolder(conn)
		consumer.Infof("Deleting cave...")
		cave.Delete(conn)

		consumer.Infof("Clearing out downloads...")
		models.DiscardDownloadsByCaveID(conn, cave.ID)
		return prefix
	})

	func() {
		defer func() {
			if r := recover(); r != nil {
				consumer.Warnf("While wiping install folder: %+v", r)
			}
		}()
		if !missing {
			consumer.Infof("Wiping install folder...")
			models.Must(wipe.Do(consumer, installFolder))
		}

		if _, err := os.Stat(prefixFolder); err == nil {
			consumer.Infof("Wiping windows files (%s)...", prefixFolder)
			models.Must(wipe.Do(consumer, prefixFolder))
		}
	}()

	return nil
}
