package launch

import (
	"fmt"
	"os"

	"crawshaw.io/sqlite"
	"github.com/itchio/butler/butlerd"
	"github.com/itchio/butler/cmd/operate"
	"github.com/itchio/butler/database/models"
	"github.com/itchio/butler/manager/runlock"
	"github.com/pkg/errors"

	"github.com/itchio/ox"

	validation "github.com/go-ozzo/ozzo-validation"
)

type withLaunchParams struct {
	rc        *butlerd.RequestContext
	caveID    string
	profileID int64
	reason    string
}

type withInstallFolderInfo struct {
	installFolder string
	prefixFolder  string
	cave          *models.Cave
	access        *operate.GameAccess
	runtime       ox.Runtime
}

func resolveCaveFolder(rc *butlerd.RequestContext, caveID string) (withInstallFolderInfo, error) {
	var info withInstallFolderInfo
	rc.WithConn(func(conn *sqlite.Conn) {
		info.cave = models.CaveByID(conn, caveID)
		if info.cave == nil {
			return
		}
		info.cave.Preload(conn)
		info.installFolder = info.cave.GetInstallFolder(conn)
		info.prefixFolder = info.cave.GetPrefixFolder(conn)
	})
	// An uninstall can remove the cave while a launch waits for the lock.
	if info.cave == nil {
		return withInstallFolderInfo{}, &butlerd.RpcError{
			Code:    int64(butlerd.CodeInstallFolderDisappeared),
			Message: fmt.Sprintf("Could not find installation for cave (%s)", caveID),
		}
	}

	_, err := os.Stat(info.installFolder)
	if err != nil && os.IsNotExist(err) {
		return withInstallFolderInfo{}, &butlerd.RpcError{
			Code:    int64(butlerd.CodeInstallFolderDisappeared),
			Message: fmt.Sprintf("Could not find install folder (%s)", info.installFolder),
		}
	}

	return info, nil
}

func resolveInstallFolderInfo(rc *butlerd.RequestContext, caveID string, profileID int64) (withInstallFolderInfo, error) {
	info, err := resolveCaveFolder(rc, caveID)
	if err != nil {
		return withInstallFolderInfo{}, err
	}

	var access *operate.GameAccess
	var accessErr error
	rc.WithConn(func(conn *sqlite.Conn) {
		if profileID != 0 {
			access, accessErr = operate.StrictAccessForGameID(conn, info.cave.GameID, profileID)
		} else {
			access = operate.AccessForGameID(conn, info.cave.GameID)
		}
	})
	if accessErr != nil {
		return withInstallFolderInfo{}, accessErr
	}

	info.runtime = ox.CurrentRuntime()
	info.access = access
	return info, nil
}

// withLaunch holds the install lock from license acceptance through the
// executor's final session update.
func withLaunch(params withLaunchParams, f func(info withInstallFolderInfo) error) error {
	err := validation.ValidateStruct(&params,
		validation.Field(&params.rc, validation.Required),
		validation.Field(&params.caveID, validation.Required),
		validation.Field(&params.reason, validation.Required),
	)
	if err != nil {
		return err
	}

	rc := params.rc
	consumer := rc.Consumer

	initial, err := resolveCaveFolder(rc, params.caveID)
	if err != nil {
		return err
	}

	rlock := runlock.New(consumer, initial.installFolder)
	err = rlock.Lock(rc.Ctx, params.reason)
	if os.IsNotExist(err) {
		return butlerd.CodeInstallFolderDisappeared
	}
	if err != nil {
		return errors.WithStack(err)
	}
	defer rlock.Unlock()

	// An update may have completed while we waited. Use the build and
	// credentials for the files we are about to launch.
	info, err := resolveInstallFolderInfo(rc, params.caveID, params.profileID)
	if err != nil {
		return err
	}
	if info.installFolder != initial.installFolder {
		return errors.WithMessage(butlerd.CodeInstallFolderDisappeared, "install folder changed while waiting for launch")
	}

	consumer.Infof("→ Launching %s", operate.GameToString(info.cave.Game))
	consumer.Infof("   (%s) is our install folder", info.installFolder)
	if err := ensureLicenseAcceptance(rc, info.installFolder); err != nil {
		return errors.WithStack(err)
	}
	return f(info)
}
