package operate

import (
	"context"
	"os"

	"github.com/itchio/butler/butlerd"
	"github.com/itchio/butler/butlerd/messages"
	"github.com/itchio/butler/cmd/wipe"
	"github.com/itchio/butler/database/models"
	"github.com/itchio/hush"
	"github.com/itchio/hush/bfs"
	"github.com/itchio/hush/installers"
	"github.com/pkg/errors"
)

func UninstallPerform(ctx context.Context, rc *butlerd.RequestContext, params butlerd.UninstallPerformParams) error {
	consumer := rc.Consumer
	conn := rc.GetConn()
	defer rc.PutConn(conn)

	cave := ValidateCave(rc, params.CaveID)

	if params.Hard {
		consumer.Opf("Performing hard uninstall for (%s)", cave.ID)
	} else {
		consumer.Opf("Performing graceful uninstall for (%s)", cave.ID)
		installFolder := cave.GetInstallFolder(conn)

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

	// read before the cave is gone
	prefixFolder := cave.GetPrefixFolder(conn)

	consumer.Infof("Deleting cave...")
	cave.Delete(conn)

	consumer.Infof("Clearing out downloads...")
	models.DiscardDownloadsByCaveID(conn, cave.ID)

	func() {
		defer func() {
			if r := recover(); r != nil {
				consumer.Warnf("While wiping install folder: %+v", r)
			}
		}()
		consumer.Infof("Wiping install folder...")

		installFolder := cave.GetInstallFolder(conn)
		models.Must(wipe.Do(consumer, installFolder))

		if _, err := os.Stat(prefixFolder); err == nil {
			consumer.Infof("Wiping windows files (%s)...", prefixFolder)
			models.Must(wipe.Do(consumer, prefixFolder))
		}
	}()

	return nil
}
