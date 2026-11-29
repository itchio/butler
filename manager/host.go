package manager

import (
	"fmt"

	"github.com/pkg/errors"
)

func (h Host) Validate() error {
	if h.Runtime.Platform == "" {
		return errors.Errorf("invalid host (empty platform)")
	}
	return nil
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
