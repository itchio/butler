package native

import (
	"regexp"
	"sync"

	"github.com/itchio/butler/butlerd"
	"github.com/itchio/butler/butlerd/messages"
)

var umuHandover = regexp.MustCompile("(^|[[:space:]])Running '.+' using runtime '.+'$")

type umuSetup struct {
	rc          *butlerd.RequestContext
	markRunning func()
	lines       chan string
	done        chan struct{}

	mu         sync.Mutex
	pid        int
	handedOver bool
	finished   bool
}

func newUmuSetup(rc *butlerd.RequestContext, markRunning func()) *umuSetup {
	return &umuSetup{
		rc:          rc,
		markRunning: markRunning,
		lines:       make(chan string, 16),
		done:        make(chan struct{}),
	}
}

func (s *umuSetup) onStart(pid int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.finished {
		return
	}
	s.pid = pid
	if s.handedOver {
		s.finish()
	}
}

func (s *umuSetup) onLine(line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.finished || s.handedOver {
		return
	}
	if umuHandover.MatchString(line) {
		s.handedOver = true
		if s.pid != 0 {
			s.finish()
		}
		return
	}
	select {
	case s.lines <- line:
	default:
	}
}

// Called with mu held. A zero PID tells notify that setup ended without a session.
func (s *umuSetup) finish() {
	if s.finished {
		return
	}
	s.finished = true
	if s.handedOver && s.pid != 0 && s.rc.Ctx.Err() == nil {
		s.markRunning()
	} else {
		s.pid = 0
	}
	close(s.lines)
}

func (s *umuSetup) notify() {
	defer close(s.done)
	for line := range s.lines {
		s.mu.Lock()
		finished := s.finished
		s.mu.Unlock()
		if finished {
			break
		}
		messages.LaunchCompatibilityLayerSetup.Notify(s.rc, butlerd.LaunchCompatibilityLayerSetupNotification{
			Name: "umu", Message: line,
		})
	}
	if s.pid != 0 {
		messages.LaunchRunning.Notify(s.rc, butlerd.LaunchRunningNotification{Pid: int64(s.pid)})
	}
}

func (s *umuSetup) wait() {
	s.mu.Lock()
	s.finish()
	s.mu.Unlock()
	<-s.done
}
