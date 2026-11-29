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

// FindRunners looks for the runners installed on this machine.
func FindRunners(consumer *state.Consumer) []Runner {
	machine := ox.CurrentRuntime()
	if machine.Platform == ox.PlatformWindows {
		return nil
	}

	consumer.Debugf("Looking for wine...")
	winePath, err := exec.LookPath("wine")
	if err != nil {
		consumer.Debugf("While looking for wine: %+v", err)
		return nil
	}

	consumer.Debugf("Found wine at: (%s)", winePath)
	return []Runner{
		{
			Name:     "wine",
			Platform: ox.PlatformWindows,
			Is64:     machine.Is64,
			Wrapper: Wrapper{
				WrapperBinary:      winePath,
				NeedRelativeTarget: true,
			},
		},
	}
}
