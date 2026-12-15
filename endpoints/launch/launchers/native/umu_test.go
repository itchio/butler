package native

import (
	"context"
	"testing"

	"github.com/itchio/butler/butlerd"
	"github.com/stretchr/testify/require"
)

const handoverLine = "INFO: Running 'UMU-Proton-11.0-2e-x86_64' using runtime 'steamrt4'"

func TestUmuHandoverBeforePID(t *testing.T) {
	rc := &butlerd.RequestContext{Ctx: t.Context()}
	var pids []int64
	rc.InterceptNotification("LaunchRunning", func(_ string, params any) error {
		pids = append(pids, params.(butlerd.LaunchRunningNotification).Pid)
		return nil
	})
	starts := 0
	setup := newUmuSetup(rc, func() { starts++ })
	go setup.notify()
	setup.onLine(handoverLine)
	setup.onLine("INFO: Running 'steamrt4' using runtime 'host'")
	require.Zero(t, starts)
	setup.onStart(42)
	setup.wait()
	require.Equal(t, 1, starts)
	require.Equal(t, []int64{42}, pids)
}

func TestUmuSlowClient(t *testing.T) {
	rc := &butlerd.RequestContext{Ctx: t.Context()}
	receiving := make(chan struct{})
	resume := make(chan struct{})
	var events []string
	rc.InterceptNotification("LaunchCompatibilityLayerSetup", func(method string, params any) error {
		events = append(events, params.(butlerd.LaunchCompatibilityLayerSetupNotification).Message)
		close(receiving)
		<-resume
		return nil
	})
	rc.InterceptNotification("LaunchRunning", func(method string, _ any) error {
		events = append(events, method)
		return nil
	})
	starts := 0
	setup := newUmuSetup(rc, func() { starts++ })
	go setup.notify()
	setup.onStart(42)
	setup.onLine("CRITICAL: steamrt4 validation failed")
	<-receiving
	for range 1000 {
		setup.onLine("downloading")
	}
	setup.onLine(handoverLine)
	setup.onLine("game output")
	require.Equal(t, 1, starts)
	close(resume)
	setup.wait()
	require.Equal(t, []string{"CRITICAL: steamrt4 validation failed", "LaunchRunning"}, events)
}

func TestUmuCancelledBeforeHandover(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	rc := &butlerd.RequestContext{Ctx: ctx}
	setup := newUmuSetup(rc, func() { t.Error("started a cancelled session") })
	go setup.notify()
	setup.onStart(42)
	cancel()
	setup.onLine(handoverLine)
	setup.wait()
}
