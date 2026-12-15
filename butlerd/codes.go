package butlerd

import "fmt"

var _ Error = Code(0)

var codeMessages = map[Code]string{
	CodeOperationCancelled: "The operation was cancelled.",
	CodeOperationAborted:   "The operation was aborted.",

	CodeInstallFolderDisappeared: "Launch was unsuccessful because install folder disappeared",

	CodeNoCompatibleUploads: "No compatible uploads were found.",

	CodeUnsupportedHost: "This title is hosted on an incompatible third-party website",

	CodeInstallBadArchive: "This download is an archive that can't be extracted.",

	CodeInstallDiskFull: "There is not enough free disk space to install this.",

	CodeInstallAccessDenied: "Access was denied to a file during the install.",

	CodeInstallBlockedByAntivirus: "Your antivirus blocked a file from this download.",

	CodeInstallUploadGone: "This file is no longer available. Its developer may have replaced or removed it.",

	CodeNoLaunchCandidates: "Nothing that can be launched was found.",

	CodeLaunchTargetNotFound: "The requested launch target was not found.",

	CodeLaunchStrategyNotAllowed: "This title cannot be launched by this client.",

	CodeLaunchCompatibilityLayerNotAvailable: "The requested compatibility layer is not available for this launch target.",

	CodeLaunchCompatibilityLayerNoSandbox: "The selected compatibility layer cannot run with the sandbox enabled.",

	CodeLaunchBlocked: "The operating system blocked this game from running.",

	CodeLaunchElevationRequired: "This game has to be run as administrator.",

	CodeLaunchBadExecutable: "This game's executable can't run on this computer. It may be made for a different system or processor.",

	CodeLaunchExitedWithError: "The game failed to start or stopped right away.",

	CodeJavaRuntimeNeeded: "Java Runtime Environment is required to launch this title.",

	CodeNetworkDisconnected: "There is no Internet connection",

	CodeAPIError: "API error",

	CodeDatabaseBusy: "The database is busy",

	CodeCantRemoveLocationBecauseOfActiveDownloads: "An install location could not be removed because it has active downloads",

	CodeSandboxNotAvailable: "The selected sandbox is not available on this system.",

	CodeNoSuchProfile: "The requested profile does not exist.",

	CodePublishSteamSyncNotLoggedIn:         "Not logged in to Steam.",
	CodePublishSteamSyncNoPublisherKey:      "No Steam publisher key is stored.",
	CodePublishSteamSyncPublisherKeyInvalid: "Steam rejected the publisher key.",
	CodePublishSteamSyncLoginDenied:         "The Steam login was denied.",
	CodePublishSteamSyncLoginInProgress:     "A Steam login is already in progress.",
}

func (code Code) RpcErrorMessage() string {
	if msg, ok := codeMessages[code]; ok {
		return msg
	}
	return fmt.Sprintf("butlerd error %d", code)
}

func (code Code) RpcErrorCode() int64 {
	return int64(code)
}

func (code Code) RpcErrorData() map[string]interface{} {
	return nil
}

func (code Code) Error() string {
	return code.RpcErrorMessage()
}

func (code Code) String() string {
	return fmt.Sprintf("butlerd error: %s", code.Error())
}
