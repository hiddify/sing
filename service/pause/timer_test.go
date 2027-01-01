package pause_test

import (
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sagernet/sing/common/x/list"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"
)

func TestTickerWaitsForBothDeviceAndNetwork(t *testing.T) {
	t.Parallel()
	for _, first := range []string{"network", "device"} {
		t.Run(first, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ctx := pause.WithDefaultManager(t.Context())
				manager := service.FromContext[pause.Manager](ctx)
				ticker := time.NewTicker(time.Second)
				defer ticker.Stop()
				resumes := 0
				callback := pause.RegisterTicker(manager, ticker, time.Second, func() { resumes++ })
				defer manager.UnregisterCallback(callback)

				manager.DevicePause()
				manager.NetworkPause()
				wake, last := manager.NetworkWake, manager.DeviceWake
				if first == "device" {
					wake, last = last, wake
				}
				wake()
				select {
				case <-ticker.C:
					t.Error("ticker fired while still paused")
				case <-time.After(3 * time.Second):
				}
				if resumes != 0 {
					t.Errorf("got %d early resumes", resumes)
				}

				last()
				select {
				case <-ticker.C:
				case <-time.After(2 * time.Second):
					t.Fatal("ticker did not restart")
				}
				if resumes != 1 {
					t.Errorf("got %d resumes, want 1", resumes)
				}
			})
		})
	}
}

// Deliver a real state change just before the manager adds the new listener.
type changingManager struct {
	pause.Manager
	change func()
}

func (m changingManager) RegisterCallback(callback pause.Callback) *list.Element[pause.Callback] {
	m.change()
	return m.Manager.RegisterCallback(callback)
}

func TestTickerRegistrationDuringPause(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx := pause.WithDefaultManager(t.Context())
		manager := service.FromContext[pause.Manager](ctx)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		callback := pause.RegisterTicker(changingManager{manager, manager.DevicePause}, ticker, time.Second, nil)
		defer manager.UnregisterCallback(callback)

		select {
		case <-ticker.C:
			t.Fatal("ticker fired during device sleep")
		case <-time.After(2 * time.Second):
		}
		manager.DeviceWake()
		select {
		case <-ticker.C:
		case <-time.After(2 * time.Second):
			t.Fatal("ticker stayed stopped after wake")
		}
	})
}

func TestTickerRegistrationDuringWake(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx := pause.WithDefaultManager(t.Context())
		manager := service.FromContext[pause.Manager](ctx)
		manager.NetworkPause()
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		callback := pause.RegisterTicker(changingManager{manager, manager.NetworkWake}, ticker, time.Second, nil)
		defer manager.UnregisterCallback(callback)

		select {
		case <-ticker.C:
		case <-time.After(2 * time.Second):
			t.Fatal("ticker missed network recovery")
		}
	})
}

// Hold the first state snapshot until the test has delivered a wake.
type delayedSnapshot struct {
	pause.Manager
	read    atomic.Bool
	taken   chan struct{}
	release chan struct{}
}

func (m *delayedSnapshot) IsPaused() bool {
	paused := m.Manager.IsPaused()
	if !m.read.Swap(true) {
		close(m.taken)
		<-m.release
	}
	return paused
}

func TestWakeDuringTickerStateCheck(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx := pause.WithDefaultManager(t.Context())
		manager := &delayedSnapshot{
			Manager: service.FromContext[pause.Manager](ctx),
			taken:   make(chan struct{}),
			release: make(chan struct{}),
		}
		manager.DevicePause()
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		registered := make(chan *list.Element[pause.Callback])
		resumes := 0
		go func() {
			registered <- pause.RegisterTicker(manager, ticker, time.Second, func() { resumes++ })
		}()
		<-manager.taken
		woken := make(chan struct{})
		go func() {
			manager.DeviceWake() // may wait for the registration
			close(woken)
		}()
		synctest.Wait()
		close(manager.release)
		callback := <-registered
		<-woken
		defer manager.UnregisterCallback(callback)
		if resumes != 1 {
			t.Fatalf("got %d resumes, want 1", resumes)
		}
		select {
		case <-ticker.C:
		case <-time.After(2 * time.Second):
			t.Fatal("stale pause snapshot stopped the ticker after wake")
		}
	})
}
