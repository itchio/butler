package manager

import (
	"fmt"

	itchio "github.com/itchio/go-itchio"
	"github.com/itchio/headway/state"
	"github.com/itchio/ox"
	"github.com/pkg/errors"
)

type Hosts []Host

type HostEnumerator interface {
	// Returns a list of supported hosts, from most preferred
	// to least preferred
	Enumerate(consumer *state.Consumer) (Hosts, error)
}

type defaultHostEnumerator struct{}

var _ HostEnumerator = (*defaultHostEnumerator)(nil)

func DefaultHostEnumerator() HostEnumerator {
	return &defaultHostEnumerator{}
}

func (h Host) Validate() error {
	if h.Runtime.Platform == "" {
		return errors.Errorf("invalid host (empty platform)")
	}
	return nil
}

func NativeHost() Host {
	return Host{
		Runtime: ox.CurrentRuntime(),
	}
}

func (dre *defaultHostEnumerator) Enumerate(consumer *state.Consumer) (Hosts, error) {
	native := NativeHost()
	consumer.Debugf("Native platform: %v", native)

	rts := Hosts{
		native,
	}
	for _, runner := range FindRunners(consumer) {
		rts = append(rts, runner.Host())
	}

	return rts, nil
}

func (h Host) String() string {
	res := h.Runtime.String()
	if h.RemoteLaunchName != "" {
		res += fmt.Sprintf(" (remoteLaunchName=%s)", h.RemoteLaunchName)
	} else if h.Wrapper != nil {
		res += fmt.Sprintf(" (wrapper=%s)", h.Wrapper.WrapperBinary)
	} else {
		res += " (native)"
	}
	return res
}

func (h Hosts) IsCompatible(p itchio.Platforms) bool {
	for _, r := range h {
		if IsCompatible(p, r.Runtime) {
			return true
		}
	}
	return false
}

type singleHostEnumerator struct {
	rt ox.Runtime
}

var _ HostEnumerator = (*singleHostEnumerator)(nil)

func SingleHostEnumerator(rt ox.Runtime) HostEnumerator {
	return &singleHostEnumerator{
		rt: rt,
	}
}

func (sre *singleHostEnumerator) Enumerate(consumer *state.Consumer) (Hosts, error) {
	res := Hosts{
		Host{Runtime: sre.rt},
	}
	return res, nil
}
