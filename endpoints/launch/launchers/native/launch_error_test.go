package native

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/itchio/butler/butlerd"
	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const target = `C:\games\sample\sample.exe`

func forkExecError(errno syscall.Errno) error {
	return &os.PathError{Op: "fork/exec", Path: target, Err: errno}
}

func TestStartError(t *testing.T) {
	cases := []struct {
		goos   string
		errno  syscall.Errno
		code   butlerd.Code
		reason string
	}{
		{"windows", 4551, butlerd.CodeLaunchBlocked, "policy"},
		{"windows", 4550, butlerd.CodeLaunchBlocked, "policy"},
		{"windows", 4559, butlerd.CodeLaunchBlocked, "policy"},
		{"windows", 4580, butlerd.CodeLaunchBlocked, "policy"},
		{"windows", 4583, butlerd.CodeLaunchBlocked, "policy"},
		{"windows", 1260, butlerd.CodeLaunchBlocked, "policy"},
		{"windows", 786, butlerd.CodeLaunchBlocked, "policy"},
		{"windows", 225, butlerd.CodeLaunchBlocked, "antivirus"},
		{"windows", 226, butlerd.CodeLaunchBlocked, "antivirus"},
		{"windows", 5, butlerd.CodeLaunchBlocked, "access"},
		{"windows", 740, butlerd.CodeLaunchElevationRequired, ""},
		{"windows", 193, butlerd.CodeLaunchBadExecutable, ""},
		{"windows", 216, butlerd.CodeLaunchBadExecutable, ""},
		{"linux", syscall.EACCES, butlerd.CodeLaunchBlocked, "access"},
		{"linux", syscall.ENOEXEC, butlerd.CodeLaunchBadExecutable, ""},
		{"darwin", syscall.EACCES, butlerd.CodeLaunchBlocked, "access"},
		{"darwin", 86, butlerd.CodeLaunchBadExecutable, ""},
	}

	for _, c := range cases {
		original := forkExecError(c.errno)
		// the client gets its error through wrapped errors
		err := errors.WithStack(startError(original, c.goos, target, false))

		be, ok := butlerd.AsButlerdError(err)
		require.True(t, ok, "%s %d", c.goos, c.errno)
		assert.EqualValues(t, c.code, be.RpcErrorCode())
		assert.NotEmpty(t, be.RpcErrorMessage())
		assert.Equal(t, original.Error(), be.Error())

		data := be.RpcErrorData()
		assert.EqualValues(t, c.errno, data["errno"])
		assert.Equal(t, target, data["path"])
		assert.ErrorIs(t, err, original)
		if c.reason == "" {
			assert.NotContains(t, data, "reason")
		} else {
			assert.Equal(t, c.reason, data["reason"])
		}
	}
}

func TestStartErrorLeavesOtherErrorsAlone(t *testing.T) {
	for _, err := range []error{
		errors.New("Cannot set up itch.io sandbox"),
		// the same number means something else outside of windows
		forkExecError(5),
		forkExecError(86),
		&os.PathError{Op: "open", Path: target, Err: syscall.EACCES},
		// a wrapper failed to start, not the game
		&os.PathError{Op: "fork/exec", Path: "/usr/bin/bwrap", Err: syscall.EACCES},
		forkExecError(syscall.ENOENT),
	} {
		assert.Equal(t, err, startError(err, "linux", target, false))
	}

	for _, errno := range []syscall.Errno{syscall.ENOENT, 4549, 4560, 4570, 4579, 4584} {
		err := forkExecError(errno)
		assert.Equal(t, err, startError(err, "windows", target, false))
	}

	// in the sandbox only access denied is left alone
	err := forkExecError(5)
	assert.Equal(t, err, startError(err, "windows", target, true))
	_, ok := butlerd.AsButlerdError(startError(forkExecError(4551), "windows", target, true))
	assert.True(t, ok)
}

func TestExitError(t *testing.T) {
	err := errors.WithStack(exitError("Exit code 0x1 (1) for (sample)", 1, 0, "linux", ""))
	be, ok := butlerd.AsButlerdError(err)
	require.True(t, ok)
	assert.EqualValues(t, butlerd.CodeLaunchExitedWithError, be.RpcErrorCode())
	assert.Equal(t, "Exit code 0x1 (1) for (sample)", be.Error())
	assert.Contains(t, be.RpcErrorMessage(), "exit code 1")
	assert.EqualValues(t, 1, be.RpcErrorData()["exitCode"])
	assert.NotContains(t, be.RpcErrorData(), "signal")

	be, _ = butlerd.AsButlerdError(exitError("Exit code 0xc0000135 (-1073741515) for (sample.exe)", -1073741515, 0, "windows", ""))
	assert.Contains(t, be.RpcErrorMessage(), "exit code 0xc0000135")
	assert.EqualValues(t, -1073741515, be.RpcErrorData()["exitCode"])

	be, _ = butlerd.AsButlerdError(exitError("Killed by segmentation fault (sample)", -1, syscall.SIGSEGV, "linux", ""))
	assert.Contains(t, be.RpcErrorMessage(), "was stopped right away (segmentation fault)")
	assert.Equal(t, "segmentation fault", be.RpcErrorData()["signal"])
	assert.NotContains(t, be.RpcErrorData(), "exitCode")
}

func TestExitErrorThroughWrapper(t *testing.T) {
	err := exitError("Exit code 0x1 (1) for (sample)", 1, 0, "linux", "the sandbox")
	_, ok := butlerd.AsButlerdError(err)
	assert.False(t, ok)
	assert.Equal(t, "Exit code 0x1 (1) for (sample), started through the sandbox", err.Error())
}

func TestLaunchWrapper(t *testing.T) {
	install := filepath.FromSlash("/games/sample")
	exe := filepath.Join(install, "sample")

	assert.Equal(t, "", launchWrapper("linux", false, "", false, exe, install))
	assert.Equal(t, "the sandbox", launchWrapper("linux", true, "", false, exe, install))
	assert.Equal(t, "wine", launchWrapper("linux", false, "wine", false, exe+".exe", install))
	assert.Equal(t, "the launch options", launchWrapper("linux", false, "", true, exe, install))
	// the outermost one is named
	assert.Equal(t, "the launch options", launchWrapper("linux", false, "wine", true, exe+".exe", install))
	assert.Equal(t, "the sandbox", launchWrapper("linux", true, "wine", true, exe+".exe", install))
	// the windows sandbox runs the game directly
	assert.Equal(t, "", launchWrapper("windows", true, "", false, exe+".exe", install))
	assert.Equal(t, "", launchWrapper("darwin", false, "", false, exe, install))
}

func TestInAppBundle(t *testing.T) {
	install := t.TempDir()
	app := filepath.Join(install, "Sample.app")
	inner := filepath.Join(app, "Contents", "MacOS", "Sample")
	require.NoError(t, os.MkdirAll(filepath.Dir(inner), 0o755))
	require.NoError(t, os.WriteFile(inner, nil, 0o755))
	script := filepath.Join(install, "run.app")
	require.NoError(t, os.WriteFile(script, nil, 0o755))

	assert.True(t, inAppBundle(app, install))
	assert.True(t, inAppBundle(inner, install))
	// a file named like a bundle is run as is
	assert.False(t, inAppBundle(script, install))

	// smaug doesn't look above the install folder
	outer := filepath.Join(t.TempDir(), "Outer.app")
	games := filepath.Join(outer, "games")
	require.NoError(t, os.MkdirAll(games, 0o755))
	assert.False(t, inAppBundle(filepath.Join(games, "sample"), games))
}
