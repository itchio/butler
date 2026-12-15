package native

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/itchio/headway/state"
	"github.com/itchio/httpkit/neterr"
	"github.com/itchio/ox"

	"github.com/itchio/pelican"

	"github.com/itchio/dash"

	"github.com/itchio/butler/butlerd/messages"
	"github.com/itchio/butler/filtering"
	"github.com/itchio/butler/manager"
	"github.com/itchio/butler/mansion"
	"github.com/itchio/butler/shell"

	"github.com/itchio/butler/butlerd"
	"github.com/itchio/butler/cmd/elevate"
	"github.com/itchio/butler/cmd/wipe"
	"github.com/itchio/butler/endpoints/launch"
	"github.com/itchio/smaug/runner"
	"github.com/pkg/errors"
)

func Register() {
	launch.RegisterLauncher(butlerd.LaunchStrategyNative, &Launcher{})
}

type Launcher struct{}

var _ launch.Launcher = (*Launcher)(nil)

func (l *Launcher) Do(params launch.LauncherParams) error {
	consumer := params.RequestContext.Consumer
	installFolder := params.InstallFolder

	cwd := params.WorkingDirectory
	if cwd == "" {
		_, err := filepath.Rel(installFolder, params.FullTargetPath)
		if err == nil {
			// if it's relative, set the cwd to the folder the
			// target is in
			cwd = filepath.Dir(params.FullTargetPath)
		} else {
			cwd = params.InstallFolder
		}
	}

	_, err := os.Stat(params.FullTargetPath)
	if err != nil {
		return errors.WithStack(err)
	}

	err = configureTargetIfNeeded(params)
	if err != nil {
		consumer.Warnf("Could not configure launch target: %s", err.Error())
	}

	err = fillPeInfoIfNeeded(params)
	if err != nil {
		consumer.Warnf("Could not determine PE info: %s", err.Error())
	}

	err = nil
	if params.Runner != nil && params.Runner.ProvidesPrereqs {
		consumer.Infof("Skipping prereqs, (%s) brings its own", params.Runner.Name)
	} else {
		err = handlePrereqs(params)
	}
	if err != nil {
		if be, ok := butlerd.AsButlerdError(err); ok {
			switch butlerd.Code(be.RpcErrorCode()) {
			case butlerd.CodeOperationAborted, butlerd.CodeOperationCancelled:
				return be
			}
		}

		consumer.Warnf("While handling prereqs: %+v", err)

		if neterr.IsNetworkError(err) {
			err = butlerd.CodeNetworkDisconnected
		}

		r, err := messages.PrereqsFailed.Call(params.RequestContext, butlerd.PrereqsFailedParams{
			Error:      err.Error(),
			ErrorStack: fmt.Sprintf("%+v", err),
		})
		if err != nil {
			return errors.WithStack(err)
		}

		if r.Continue {
			// continue!
			consumer.Warnf("Continuing after prereqs failure because user told us to")
		} else {
			// abort
			consumer.Warnf("Giving up after prereqs failure because user asked us to")
			return errors.WithStack(butlerd.CodeOperationAborted)
		}
	}

	envMap := make(map[string]string)
	for k, v := range params.Env {
		envMap[k] = v
	}

	// give the app its own temporary directory
	tempDir := filepath.Join(params.InstallFolder, ".itch", "temp")
	err = os.MkdirAll(tempDir, 0o755)
	if err != nil {
		consumer.Warnf("Could not make temporary directory: %s", err.Error())
	} else {
		defer wipe.Do(consumer, tempDir)
		envMap["TMP"] = tempDir
		envMap["TEMP"] = tempDir
		consumer.Infof("Giving app temp dir (%s)", tempDir)
	}

	if params.Sandbox {
		envMap["ITCHIO_SANDBOX"] = "1"
	}

	const maxLines = 40
	stdout := newOutputCollector(maxLines)
	stderr := newOutputCollector(maxLines)

	fullTargetPath := params.FullTargetPath
	args := params.Args

	var runnerName string
	if params.Runner != nil {
		runnerName = params.Runner.Name
		var dir string
		fullTargetPath, args, dir = params.Runner.Command(fullTargetPath, args)
		if dir != "" {
			cwd = dir
		}

		if prefixVar := params.Runner.PrefixVar; prefixVar != "" {
			err := os.MkdirAll(params.PrefixFolder, 0o755)
			if err != nil {
				return errors.WithStack(err)
			}
			consumer.Infof("Keeping windows files in (%s)", params.PrefixFolder)
			envMap[prefixVar] = params.PrefixFolder
		}
		for k, v := range params.Runner.Env {
			envMap[k] = v
		}
	}
	name := params.FullTargetPath

	if params.Candidate != nil {
		switch params.Candidate.Flavor {
		case dash.FlavorLove:
			// TODO: add prereqs when that happens
			args = append([]string{name}, args...)
			name = "love"
			fullTargetPath = "love"
			runnerName = ""
			consumer.Infof("We're launching a .love bundle, trying to execute with love runtime")
		case dash.FlavorJar:
			javaPath, err := exec.LookPath("java")
			if err != nil {
				return butlerd.CodeJavaRuntimeNeeded
			}

			args = append([]string{"-jar", name}, args...)
			name = "java"
			fullTargetPath = javaPath
			runnerName = ""
			consumer.Infof("We're launching a .jar, trying to execute with Java runtime")
		}
	}

	runtimePath := fullTargetPath

	var commandEnvironmentOverrides []string
	fullTargetPath, args, envMap, commandEnvironmentOverrides, err = butlerd.ApplyCommandTemplate(
		params.CommandTemplate,
		fullTargetPath,
		args,
		envMap,
	)
	if err != nil {
		return errors.WithStack(err)
	}

	var envKeys []string
	for k := range envMap {
		envKeys = append(envKeys, k)
	}
	consumer.Infof("Environment variables passed: %s", strings.Join(envKeys, ", "))

	// TODO: sanitize environment somewhat?
	envBlock := buildEnvBlock(os.Environ(), envMap)

	console := false
	if params.Action != nil && params.Action.Console {
		console = true
		consumer.Infof("Console launch requested")
	}

	var sandboxOptions *butlerd.SandboxOptions
	if params.SandboxOptions != nil {
		optionsCopy := *params.SandboxOptions
		optionsCopy.AllowEnv = append([]string{}, params.SandboxOptions.AllowEnv...)
		sandboxOptions = &optionsCopy
	} else if len(commandEnvironmentOverrides) > 0 {
		sandboxOptions = &butlerd.SandboxOptions{}
	}

	var sandboxConfig runner.SandboxConfig
	if sandboxOptions != nil {
		for _, envName := range commandEnvironmentOverrides {
			if !slices.Contains(sandboxOptions.AllowEnv, envName) {
				sandboxOptions.AllowEnv = append(sandboxOptions.AllowEnv, envName)
			}
		}

		sandboxType := runner.SandboxType(string(sandboxOptions.Type))
		if sandboxOptions.Type == butlerd.SandboxTypeAuto || sandboxOptions.Type == "" {
			sandboxType = runner.SandboxTypeAuto
		}
		sandboxConfig = runner.SandboxConfig{
			Type:      sandboxType,
			NoNetwork: sandboxOptions.NoNetwork,
			AllowEnv:  sandboxOptions.AllowEnv,
		}
	}

	var startTime time.Time
	markRunning := func() {
		startTime = time.Now()
		params.SessionStarted()
	}

	runParams := runner.RunnerParams{
		Consumer: consumer,
		Ctx:      params.Ctx,

		Sandbox:       params.Sandbox,
		SandboxConfig: sandboxConfig,
		Console:       console,

		FullTargetPath: fullTargetPath,

		Name:   name,
		Dir:    cwd,
		Args:   args,
		Env:    envBlock,
		Stdout: stdout,
		Stderr: stderr,

		TempDir:       tempDir,
		InstallFolder: params.InstallFolder,
		Runtime:       manager.RunsAs(params.Runner),

		AttachParams:     l.AttachParams(params),
		FirejailParams:   l.FirejailParams(params),
		BubblewrapParams: l.BubblewrapParams(params),
		FujiParams:       l.FujiParams(params),

		OnStart: func(pid int) {
			markRunning()
			messages.LaunchRunning.Notify(params.RequestContext, butlerd.LaunchRunningNotification{
				Pid: int64(pid),
			})
		},
	}

	if params.Sandbox && runParams.SandboxConfig.Type == runner.SandboxTypeBubblewrap && runParams.BubblewrapParams.BinaryPath == "" {
		return sandboxNotAvailableError("bubblewrap")
	}
	if params.Sandbox && runParams.SandboxConfig.Type == runner.SandboxTypeFirejail && runParams.FirejailParams.BinaryPath == "" {
		return sandboxNotAvailableError("firejail")
	}

	wrapper := launchWrapper(runtime.GOOS, params.Sandbox, runnerName, fullTargetPath != runtimePath, fullTargetPath, params.InstallFolder)

	var setup *umuSetup
	if runnerName == "umu" {
		setup = newUmuSetup(params.RequestContext, markRunning)
		runParams.OnStart = setup.onStart
		stderr.onLine = setup.onLine
	}

	run, err := runner.GetRunner(runParams)
	if err != nil {
		return errors.WithStack(err)
	}

	err = run.Prepare()
	if err != nil {
		return errors.WithStack(err)
	}

	err = func() error {
		if setup != nil {
			go setup.notify()
		}
		exitCode, signal, err := interpretRunError(run.Run())
		exitedAt := time.Now()
		if setup != nil {
			setup.wait()
		}
		stdout.Close()
		stderr.Close()
		messages.LaunchExited.Notify(params.RequestContext, butlerd.LaunchExitedNotification{})
		if err != nil {
			return errors.WithStack(startError(err, runtime.GOOS, params.FullTargetPath, params.Sandbox))
		}

		if exitCode != 0 {
			var signedExitCode = int64(exitCode)
			if runtime.GOOS == "windows" {
				// Windows uses 32-bit unsigned integers as exit codes, although the
				// command interpreter treats them as signed. If a process fails
				// initialization, a Windows system error code may be returned.
				signedExitCode = int64(int32(signedExitCode))

				// The line above turns `4294967295` into -1
			}

			exeName := filepath.Base(params.FullTargetPath)
			var msg string
			if signal != 0 {
				// A kill hotkey or a memory kill; there is no telling which.
				msg = fmt.Sprintf("Killed by %s (%s)", signal, exeName)
			} else {
				msg = fmt.Sprintf("Exit code 0x%x (%d) for (%s)", uint32(exitCode), signedExitCode, exeName)
			}
			consumer.Warnf("%s", msg)

			if runDuration := exitedAt.Sub(startTime); !startTime.IsZero() && runDuration > 10*time.Second {
				consumer.Warnf("That's after running for %s, ignoring non-zero exit code", runDuration)
			} else {
				return errors.WithStack(exitError(msg, signedExitCode, signal, runtime.GOOS, wrapper))
			}
		}

		return nil
	}()

	if err != nil {
		consumer.Errorf("Had error: %s", err.Error())
		if lines := stderr.Lines(); len(lines) == 0 {
			consumer.Errorf("No messages for standard error")
			consumer.Errorf("→ Standard error: empty")
		} else {
			consumer.Errorf("→ Standard error ================")
			for _, l := range lines {
				consumer.Errorf("  %s", l)
			}
			consumer.Errorf("=================================")
		}

		if lines := stdout.Lines(); len(lines) == 0 {
			consumer.Errorf("→ Standard output: empty")
		} else {
			consumer.Errorf("→ Standard output ===============")
			for _, l := range lines {
				consumer.Errorf("  %s", l)
			}
			consumer.Errorf("=================================")
		}
		consumer.Errorf("Relaying launch failure.")
		return err
	}

	return nil
}

func (l *Launcher) FirejailParams(params launch.LauncherParams) runner.FirejailParams {
	// Prefer system-installed firejail
	if systemPath, err := exec.LookPath("firejail"); err == nil {
		return runner.FirejailParams{BinaryPath: systemPath}
	}

	// Fall back to prereqs-installed firejail
	name := fmt.Sprintf("firejail-%s", ox.CurrentRuntime().Arch())
	binaryPath := filepath.Join(params.PrereqsDir, name, "firejail")
	return runner.FirejailParams{BinaryPath: binaryPath}
}

func (l *Launcher) BubblewrapParams(params launch.LauncherParams) runner.BubblewrapParams {
	if bwrapPath, err := exec.LookPath("bwrap"); err == nil {
		return runner.BubblewrapParams{BinaryPath: bwrapPath}
	}
	return runner.BubblewrapParams{}
}

func sandboxNotAvailableError(sandboxType string) *butlerd.RpcError {
	return &butlerd.RpcError{
		Code:    int64(butlerd.CodeSandboxNotAvailable),
		Message: fmt.Sprintf("The %s sandbox was selected but could not be found on this system.", sandboxType),
	}
}

func (l *Launcher) FujiParams(params launch.LauncherParams) runner.FujiParams {
	consumer := params.RequestContext.Consumer

	return runner.FujiParams{
		Settings: mansion.GetFujiSettings(),
		PerformElevatedSetup: func() error {
			r, err := messages.AllowSandboxSetup.Call(params.RequestContext, butlerd.AllowSandboxSetupParams{})
			if err != nil {
				return errors.WithStack(err)
			}

			if !r.Allow {
				return errors.WithStack(butlerd.CodeOperationAborted)
			}
			consumer.Infof("Proceeding with sandbox setup...")

			res, err := shell.RunSelf(params.Ctx, shell.RunSelfParams{
				Runner:     params.Runner,
				Consumer:   consumer,
				PrereqsDir: params.PrereqsDir,
				Args: []string{
					"--elevate",
					"fuji",
					"setup",
				},
			})
			if err != nil {
				return errors.WithStack(err)
			}

			if res.ExitCode != 0 {
				if res.ExitCode == elevate.ExitCodeAccessDenied {
					return errors.WithStack(butlerd.CodeOperationAborted)
				}
			}

			err = shell.CheckExitCode(res.ExitCode, err)
			if err != nil {
				return errors.WithStack(err)
			}
			return nil
		},
	}
}

func (l *Launcher) AttachParams(params launch.LauncherParams) runner.AttachParams {
	return runner.AttachParams{
		BringWindowToForeground: func(hwnd int64) {
			setWindowForeground(hwnd)
		},
	}
}

func configureTargetIfNeeded(params launch.LauncherParams) error {
	if params.Candidate != nil {
		// already configured
		return nil
	}

	v, err := dash.Configure(params.Ctx, params.FullTargetPath, dash.ConfigureParams{
		Consumer: params.RequestContext.Consumer,
		Filter:   filtering.FilterPaths,
	})
	if err != nil {
		return errors.WithStack(err)
	}

	if len(v.Candidates) == 0 {
		return errors.Errorf("0 candidates after configure")
	}

	params.Candidate = v.Candidates[0]
	return nil
}

func fillPeInfoIfNeeded(params launch.LauncherParams) error {
	c := params.Candidate
	if c == nil {
		// no candidate for some reason?
		return nil
	}

	if c.Flavor != dash.FlavorNativeWindows {
		// not an .exe, ignore
		return nil
	}

	var err error
	f, err := os.Open(params.FullTargetPath)
	if err != nil {
		return errors.WithStack(err)
	}
	defer f.Close()

	consumer := params.RequestContext.Consumer

	var peLines []string
	memConsumer := &state.Consumer{
		OnMessage: func(lvl string, msg string) {
			peLines = append(peLines, fmt.Sprintf("[%s] %s", lvl, msg))
		},
	}

	params.PeInfo, err = pelican.Probe(f, pelican.ProbeParams{
		Consumer: memConsumer,
	})
	if err != nil {
		consumer.Warnf("pelican failed on (%s), full log:\n%s", params.FullTargetPath, strings.Join(peLines, "\n"))
		return errors.WithStack(err)
	}

	return nil
}

// The exit code, and the signal that ended the process when one did.
func interpretRunError(err error) (int, syscall.Signal, error) {
	if err != nil {
		if exitError, ok := AsExitError(err); ok {
			if status, ok := exitError.Sys().(syscall.WaitStatus); ok {
				var signal syscall.Signal
				if status.Signaled() {
					signal = status.Signal()
				}
				return status.ExitStatus(), signal, nil
			}
		}

		return 127, 0, err
	}

	return 0, 0, nil
}

func AsExitError(err error) (*exec.ExitError, bool) {
	var exitError *exec.ExitError
	if errors.As(err, &exitError) {
		return exitError, true
	}
	return nil, false
}
