package manager

import (
	"os/exec"
	"path/filepath"

	"github.com/itchio/headway/state"
	"github.com/itchio/ox"
)

// A Runner lets this machine run executables built for another platform,
// the way wine runs windows ones.
type Runner struct {
	// identifies it to clients, like "wine"
	Name string
	// the platform whose executables it runs
	Platform ox.Platform
	// whether it runs 64-bit executables, it runs 32-bit ones either way
	Is64    bool
	Wrapper Wrapper

	// Environment it needs set
	Env map[string]string
	// The environment variable naming the folder it keeps a game's
	// windows files in (a wine prefix), when each game gets its own.
	// Empty when it only has its one default.
	PrefixVar string
	// It brings the runtimes windows games usually need, so our own
	// prereqs are not installed through it.
	ProvidesPrereqs bool
	// It runs games in a container of its own, which our sandbox can't
	// be wrapped around.
	OwnContainer bool
}

// Wrapper is the command line of a runner.
type Wrapper struct {
	// full path to the wrapper, like "wine"
	WrapperBinary string

	// When this is true, the wrapper can't function like this:
	//
	//   $ wine /path/to/game.exe
	//
	// It needs to function like this:
	//
	//   $ cd /path/to
	//   $ wine game.exe
	//
	// This is at least true for wine, which cannot find required DLLs
	// otherwise. This might be true for other wrappers, so it's an option here.
	NeedRelativeTarget bool
}

// Runtime is what an executable is run as through the runner.
func (r Runner) Runtime() ox.Runtime {
	return ox.Runtime{
		Platform: r.Platform,
		Is64:     r.Is64,
	}
}

// RunsAs is what an executable is run as: the runner's runtime when it
// goes through one, this machine's otherwise.
func RunsAs(runner *Runner) ox.Runtime {
	if runner == nil {
		return ox.CurrentRuntime()
	}
	return runner.Runtime()
}

// Command returns how to run target with args through the runner: the
// program to start, its arguments, and the directory it has to be started
// from, empty when any will do.
func (r Runner) Command(target string, args []string) (name string, runArgs []string, dir string) {
	wr := r.Wrapper

	if wr.NeedRelativeTarget {
		dir = filepath.Dir(target)
		runArgs = append(runArgs, filepath.Base(target))
	} else {
		runArgs = append(runArgs, target)
	}
	runArgs = append(runArgs, args...)
	return wr.WrapperBinary, runArgs, dir
}

// FindRunners looks for the runners installed on this machine, preferred
// first.
func FindRunners(consumer *state.Consumer) []Runner {
	machine := ox.CurrentRuntime()
	if machine.Platform == ox.PlatformWindows {
		return nil
	}

	var runners []Runner

	// umu runs games with proton in the steam runtime, linux only
	if machine.Platform == ox.PlatformLinux {
		if umuPath, err := exec.LookPath("umu-run"); err == nil {
			consumer.Debugf("Found umu at: (%s)", umuPath)
			runners = append(runners, Runner{
				Name:     "umu",
				Platform: ox.PlatformWindows,
				Is64:     machine.Is64,
				Wrapper: Wrapper{
					WrapperBinary: umuPath,
				},
				// no game-specific fixes; older versions refuse to start
				// without it
				Env:             map[string]string{"GAMEID": "umu-default"},
				PrefixVar:       "WINEPREFIX",
				ProvidesPrereqs: true,
				OwnContainer:    true,
			})
		} else {
			consumer.Debugf("While looking for umu: %+v", err)
		}
	}

	if winePath, err := exec.LookPath("wine"); err == nil {
		consumer.Debugf("Found wine at: (%s)", winePath)
		runners = append(runners, Runner{
			Name:     "wine",
			Platform: ox.PlatformWindows,
			Is64:     machine.Is64,
			Wrapper: Wrapper{
				WrapperBinary:      winePath,
				NeedRelativeTarget: true,
			},
		})
	} else {
		consumer.Debugf("While looking for wine: %+v", err)
	}

	return runners
}
