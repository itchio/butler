package operate

import (
	"fmt"
	"net"
	"os"
	"syscall"
	"testing"

	"github.com/itchio/arkive/zip"
	"github.com/itchio/butler/butlerd"
	"github.com/itchio/dmcunrar-go/dmcunrar"
	"github.com/itchio/headway/state"
	"github.com/itchio/httpkit/htfs"
	"github.com/itchio/sevenzip-go/sz"
	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInstallError(t *testing.T) {
	write := func(errno syscall.Errno) error {
		return &os.PathError{Op: "write", Path: "/games/sample/data.bin", Err: errno}
	}

	cases := []struct {
		name    string
		goos    string
		err     error
		code    butlerd.Code
		message string
	}{
		{"disk full", "windows", write(112), butlerd.CodeInstallDiskFull, "not enough free disk space"},
		{"disk full", "linux", write(syscall.ENOSPC), butlerd.CodeInstallDiskFull, "not enough free disk space"},
		{"access denied", "windows", write(5), butlerd.CodeInstallAccessDenied, "(/games/sample/data.bin)"},
		{"access denied", "darwin", write(syscall.EPERM), butlerd.CodeInstallAccessDenied, "Permission was denied to (/games/sample/data.bin)"},
		{"access denied on rename", "windows", &os.LinkError{Op: "rename", Old: "a.tmp", New: "b.json", Err: syscall.Errno(5)}, butlerd.CodeInstallAccessDenied, "(b.json)"},
		{"antivirus", "windows", write(225), butlerd.CodeInstallBlockedByAntivirus, "(/games/sample/data.bin)"},
		{"disk full inside a rar error", "linux", fmt.Errorf("%w: writer: %w", &dmcunrar.Error{Operation: "extract"}, write(syscall.ENOSPC)), butlerd.CodeInstallDiskFull, "disk space"},
		{"upload gone", "linux", &htfs.ServerError{Host: "api.itch.io", StatusCode: 400, Message: `HTTP 400: {"errors":["invalid upload"]}`}, butlerd.CodeInstallUploadGone, "no longer available"},
		{"zip encrypted", "linux", zip.ErrEncrypted, butlerd.CodeInstallBadArchive, "password protected"},
		{"rar encrypted", "linux", &dmcunrar.Error{Operation: "dmc_unrar_file_is_supported", Code: dmcunrar.ErrorCodeFileUnsupportedEncrypted}, butlerd.CodeInstallBadArchive, "password protected"},
		{"7z password", "linux", sz.ErrNeedPassword, butlerd.CodeInstallBadArchive, "password protected"},
		{"zip algorithm", "windows", zip.ErrAlgorithm, butlerd.CodeInstallBadArchive, "isn't supported"},
		{"zip insecure path", "linux", zip.ErrInsecurePath, butlerd.CodeInstallBadArchive, "unsafe file paths"},
		{"rar invalid data", "linux", &dmcunrar.Error{Operation: "dmc_unrar_archive_open", Code: dmcunrar.ErrorCodeInvalidData}, butlerd.CodeInstallBadArchive, "damaged or not supported"},
	}

	for _, c := range cases {
		// install errors come wrapped
		original := errors.Wrap(errors.WithStack(c.err), "while extracting")
		classified := installError(original, c.goos)
		// the stack of the original error is still printed
		assert.Contains(t, fmt.Sprintf("%+v", classified), "install_error_test.go", c.name)
		err := errors.WithStack(classified)

		be, ok := butlerd.AsButlerdError(err)
		require.True(t, ok, c.name)
		assert.EqualValues(t, c.code, be.RpcErrorCode(), c.name)
		assert.Contains(t, be.RpcErrorMessage(), c.message, c.name)
		assert.Equal(t, original.Error(), be.Error(), c.name)
	}
}

func TestInstallErrorLeavesOtherErrorsAlone(t *testing.T) {
	for _, err := range []error{
		errors.New("Corrupted download info (missing game), refusing to continue."),
		// the same number means something else outside of windows
		&os.PathError{Op: "write", Path: "/games/sample", Err: syscall.Errno(112)},
		&os.PathError{Op: "open", Path: "/games/sample", Err: syscall.ENOENT},
		&htfs.ServerError{StatusCode: 400, Message: "HTTP 400: ExpiredRequest"},
		&htfs.ServerError{StatusCode: 500, Message: `HTTP 500: {"errors":["invalid upload"]}`},
		// a page that happens to contain the words
		&htfs.ServerError{StatusCode: 400, Message: `HTTP 400: <html>"invalid upload"</html>`},
		&htfs.ServerError{StatusCode: 400, Message: `HTTP 400: {"errors":["invalid upload","missing key"]}`},
		&dmcunrar.Error{Operation: "extract", Code: dmcunrar.ErrorCodeUserCancel},
		&dmcunrar.Error{Operation: "extract", Code: dmcunrar.ErrorCodeWriteFail},
		// a failed write looks the same as bad data to 7-zip
		sz.ErrDataError,
		// can also be a bad download of ours
		zip.ErrChecksum,
		zip.ErrFormat,
		&dmcunrar.Error{Operation: "extract", Code: dmcunrar.ErrorCodeFileCRC32Fail},
		// an error number with no file operation around it
		syscall.EACCES,
		// a firewall that refuses the connection
		&net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("connect", syscall.EPERM)},
	} {
		assert.Equal(t, err, installError(err, "linux"))
	}

	coded := errors.WithStack(butlerd.CodeUnsupportedHost)
	assert.Equal(t, coded, installError(coded, "linux"))
}

func TestExternalOpenErrorUploadGone(t *testing.T) {
	gone := &htfs.ServerError{Host: "api.itch.io", StatusCode: 400, Message: `HTTP 400: {"errors":["invalid upload"]}`}
	be, ok := butlerd.AsButlerdError(ExternalOpenError(&state.Consumer{}, "example.org", errors.WithStack(gone)))
	require.True(t, ok)
	assert.EqualValues(t, butlerd.CodeInstallUploadGone, be.RpcErrorCode())
}
