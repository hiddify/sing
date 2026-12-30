package pause_test

import (
	"testing"
	"testing/synctest"
	"time"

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
