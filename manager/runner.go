package manager

import (
	"os/exec"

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

// Host describes what the runner provides, as launch targets carry it.
func (r Runner) Host() Host {
	wrapper := r.Wrapper
	return Host{
		Runtime: ox.Runtime{
			Platform: r.Platform,
			Is64:     r.Is64,
		},
		Wrapper: &wrapper,
	}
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
