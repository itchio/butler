package operate

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"syscall"

	"github.com/itchio/arkive/zip"
	"github.com/itchio/butler/butlerd"
	"github.com/itchio/dmcunrar-go/dmcunrar"
	"github.com/itchio/httpkit/htfs"
	"github.com/itchio/httpkit/neterr"
	"github.com/itchio/sevenzip-go/sz"
)

// windows error numbers file operations fail with
const (
	winAccessDenied   syscall.Errno = 5
	winHandleDiskFull syscall.Errno = 39
	winDiskFull       syscall.Errno = 112
	winVirusInfected  syscall.Errno = 225
	winVirusDeleted   syscall.Errno = 226
)

// InstallError gives a code to the install failures that come from the
// user's machine or from the upload itself. Anything else is returned as is
func InstallError(err error) error {
	return installError(err, runtime.GOOS)
}

func installError(err error, goos string) error {
	if _, coded := butlerd.AsButlerdError(err); coded {
		return err
	}
	if neterr.IsNetworkError(err) {
		return err
	}

	// a failed write can be wrapped in an archive error, so this goes first
	if errno, path, ok := fileErrno(err); ok {
		var code butlerd.Code
		if goos == "windows" {
			switch errno {
			case winDiskFull, winHandleDiskFull:
				code = butlerd.CodeInstallDiskFull
			case winAccessDenied:
				code = butlerd.CodeInstallAccessDenied
			case winVirusInfected, winVirusDeleted:
				code = butlerd.CodeInstallBlockedByAntivirus
			}
		} else {
			switch errno {
			case syscall.ENOSPC, syscall.EDQUOT:
				code = butlerd.CodeInstallDiskFull
			case syscall.EACCES, syscall.EPERM:
				code = butlerd.CodeInstallAccessDenied
			}
		}

		var message string
		switch {
		case code == butlerd.CodeInstallAccessDenied && goos == "windows":
			message = fmt.Sprintf("Access was denied to (%s). An antivirus or another program may be blocking it.", path)
		case code == butlerd.CodeInstallAccessDenied:
			message = fmt.Sprintf("Permission was denied to (%s).", path)
		case code == butlerd.CodeInstallBlockedByAntivirus:
			message = fmt.Sprintf("Your antivirus blocked (%s).", path)
		}

		if code != 0 {
			return &butlerd.CodedError{Code: code, Message: message, Err: err}
		}
	}

	if isUploadGone(err) {
		return &butlerd.CodedError{Code: butlerd.CodeInstallUploadGone, Err: err}
	}

	if message, ok := badArchiveMessage(err); ok {
		return &butlerd.CodedError{Code: butlerd.CodeInstallBadArchive, Message: message, Err: err}
	}

	return err
}

// fileErrno returns the error number and path of a failed file operation
func fileErrno(err error) (syscall.Errno, string, bool) {
	var pathErr *os.PathError
	if errors.As(err, &pathErr) {
		errno, ok := pathErr.Err.(syscall.Errno)
		return errno, pathErr.Path, ok
	}
	var linkErr *os.LinkError
	if errors.As(err, &linkErr) {
		errno, ok := linkErr.Err.(syscall.Errno)
		return errno, linkErr.New, ok
	}
	return 0, "", false
}

// the API's answer for an upload that was deleted
func isUploadGone(err error) bool {
	var se *htfs.ServerError
	if !errors.As(err, &se) || se.StatusCode != 400 {
		return false
	}

	var body struct {
		Errors []string `json:"errors"`
	}
	payload := strings.TrimPrefix(se.Message, "HTTP 400: ")
	if json.Unmarshal([]byte(payload), &body) != nil {
		return false
	}
	return len(body.Errors) == 1 && body.Errors[0] == "invalid upload"
}

// badArchiveMessage returns the client message for an error that says the
// archive itself can't be extracted. An empty message means the code's own
func badArchiveMessage(err error) (string, bool) {
	isAny := func(targets ...error) bool {
		for _, target := range targets {
			if errors.Is(err, target) {
				return true
			}
		}
		return false
	}

	if isAny(zip.ErrEncrypted, dmcunrar.ErrEncrypted, sz.ErrNeedPassword) {
		return "This download is a password protected archive, which can't be installed.", true
	}

	if isAny(zip.ErrAlgorithm, sz.ErrUnsupportedMethod) {
		return "This download is an archive compressed in a way that isn't supported.", true
	}

	if isAny(zip.ErrInsecurePath) {
		return "This download is an archive with unsafe file paths, which can't be installed.", true
	}

	var rarErr *dmcunrar.Error
	if errors.As(err, &rarErr) && rarErr.Code == dmcunrar.ErrorCodeInvalidData {
		return "This download is a RAR archive that is damaged or not supported.", true
	}

	return "", false
}
