package manager

import (
	"os/exec"

	"github.com/itchio/headway/state"
	"github.com/itchio/ox"
)

// A Runner lets this machine run executables built for another platform,
// the way wine runs windows ones.
type Runner struct {
	// the platform whose executables it runs
	Platform ox.Platform
	Wrapper  Wrapper
}

// Host describes what the runner provides, as launch targets carry it.
func (r Runner) Host() Host {
	wrapper := r.Wrapper
	return Host{
		Runtime: ox.Runtime{
			Platform: r.Platform,
			// wine runs 32 and 64-bit windows executables alike
			Is64: false,
		},
		Wrapper: &wrapper,
	}
}

// FindRunners looks for the runners installed on this machine.
func FindRunners(consumer *state.Consumer) []Runner {
	if ox.CurrentRuntime().Platform == ox.PlatformWindows {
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
			Platform: ox.PlatformWindows,
			Wrapper: Wrapper{
				WrapperBinary:      winePath,
				NeedRelativeTarget: true,
			},
		},
	}
}
