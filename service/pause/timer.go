package pause

import (
	"sync"
	"time"

	"github.com/sagernet/sing/common/x/list"
)

func RegisterTicker(manager Manager, ticker *time.Ticker, duration time.Duration, resume func()) *list.Element[Callback] {
	// Subscribe before checking the state so a pause or wake cannot fall between them.
	var initialStop sync.Once
	callback := manager.RegisterCallback(func(event int) {
		switch event {
		case EventDevicePaused, EventNetworkPause:
			ticker.Stop()
		case EventDeviceWake, EventNetworkWake:
			// The other pause can still be active when the network or device wakes.
			if manager.IsPaused() {
				return
			}
			// Finish or skip the initial stop before resetting. The state check
			// below may still return a stale pause after this wake.
			initialStop.Do(func() {})
			if resume != nil {
				resume()
			}
			ticker.Reset(duration)
		}
	})
	if manager.IsPaused() {
		initialStop.Do(ticker.Stop)
	}
	return callback
}
