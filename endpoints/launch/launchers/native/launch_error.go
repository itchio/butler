package native

import (
	"errors"
	"fmt"
	"os"
	"syscall"

	"github.com/itchio/butler/butlerd"
)

// launchError is a launch failure the user can act on. Error() keeps the
// original text for the log, the client gets code, message and data
type launchError struct {
	code    butlerd.Code
	message string
	data    map[string]interface{}
	err     error
}

var _ butlerd.Error = (*launchError)(nil)

func (le *launchError) Error() string {
	return le.err.Error()
}

func (le *launchError) Unwrap() error {
	return le.err
}

func (le *launchError) RpcErrorCode() int64 {
	return int64(le.code)
}

func (le *launchError) RpcErrorMessage() string {
	if le.message == "" {
		return le.code.RpcErrorMessage()
	}
	return le.message
}

func (le *launchError) RpcErrorData() map[string]interface{} {
	return le.data
}

// windows error numbers CreateProcess fails with
const (
	winAccessDenied           syscall.Errno = 5
	winBadExeFormat           syscall.Errno = 193
	winExeMachineTypeMismatch syscall.Errno = 216
	winVirusInfected          syscall.Errno = 225
	winVirusDeleted           syscall.Errno = 226
	winElevationRequired      syscall.Errno = 740
	// AppLocker and software restriction policies
	winDisabledNoSaferUIByPolicy syscall.Errno = 786
	winDisabledByPolicy          syscall.Errno = 1260
)

// ERROR_SYSTEM_INTEGRITY_*, from Smart App Control and WDAC
func isWinIntegrityError(errno syscall.Errno) bool {
	return (errno >= 4550 && errno <= 4559) || (errno >= 4580 && errno <= 4583)
}

// bad CPU type in executable
const darwinBadArch syscall.Errno = 86

// startError gives a code to the errors the OS refuses to start target
// with. Anything else is returned as is. goos is runtime.GOOS
func startError(err error, goos string, target string, sandbox bool) error {
	var pathErr *os.PathError
	if !errors.As(err, &pathErr) || pathErr.Op != "fork/exec" || pathErr.Path != target {
		return err
	}
	errno, ok := pathErr.Err.(syscall.Errno)
	if !ok {
		return err
	}

	var code butlerd.Code
	var message, reason string

	switch {
	case goos == "windows":
		switch {
		case isWinIntegrityError(errno) || errno == winDisabledByPolicy || errno == winDisabledNoSaferUIByPolicy:
			code = butlerd.CodeLaunchBlocked
			reason = "policy"
			message = "Windows blocked this game from running because Smart App Control or a similar policy doesn't trust it."
		case errno == winVirusInfected || errno == winVirusDeleted:
			code = butlerd.CodeLaunchBlocked
			reason = "antivirus"
			message = "Your antivirus blocked this game from running."
		case errno == winAccessDenied:
			if sandbox {
				// could be the sandbox user lacking access to the install folder
				return err
			}
			code = butlerd.CodeLaunchBlocked
			reason = "access"
			message = "Access to this game's executable was denied. An antivirus may be blocking it."
		case errno == winElevationRequired:
			code = butlerd.CodeLaunchElevationRequired
		case errno == winBadExeFormat || errno == winExeMachineTypeMismatch:
			code = butlerd.CodeLaunchBadExecutable
		}
	case errno == syscall.EACCES:
		code = butlerd.CodeLaunchBlocked
		reason = "access"
		message = "This game could not be started (permission denied)."
	case errno == syscall.ENOEXEC:
		code = butlerd.CodeLaunchBadExecutable
	case goos == "darwin" && errno == darwinBadArch:
		code = butlerd.CodeLaunchBadExecutable
	}

	if code == 0 {
		return err
	}

	data := map[string]interface{}{
		"path":  pathErr.Path,
		"errno": int64(errno),
	}
	if reason != "" {
		data["reason"] = reason
	}

	return &launchError{code: code, message: message, data: data, err: err}
}

// exitError is for a launch that ended with a non-zero code or a signal
// right after starting. The process can be the game or what runs it (wine,
// open, a sandbox). logMessage is what goes in the log
func exitError(logMessage string, exitCode int64, signal syscall.Signal, goos string) error {
	data := map[string]interface{}{}

	var message string
	switch {
	case signal != 0:
		data["signal"] = signal.String()
		message = fmt.Sprintf("The game failed to start or was stopped right away (%s).", signal)
	case goos == "windows":
		data["exitCode"] = exitCode
		message = fmt.Sprintf("The game failed to start or stopped right away (exit code 0x%x).", uint32(exitCode))
	default:
		data["exitCode"] = exitCode
		message = fmt.Sprintf("The game failed to start or stopped right away (exit code %d).", exitCode)
	}

	return &launchError{
		code:    butlerd.CodeLaunchExitedWithError,
		message: message,
		data:    data,
		err:     errors.New(logMessage),
	}
}
