package busyStatus

import (
	"context"
	rtkGlobal "rtk-cross-share/client/global"
	rtkPlatform "rtk-cross-share/client/platform"
	rtkMisc "rtk-cross-share/misc"
	"sync"
	"time"
)

var (
	busyStatus bool
	mutex      sync.Mutex
	cancelFn   context.CancelFunc
)

func init() {
	busyStatus = true
	cancelFn = nil
	startTiming()
	rtkPlatform.GoUpdateBusyStatus(busyStatus)
}

func StartIdleTiming() {
	mutex.Lock()
	defer mutex.Unlock()

	startTiming()
	if !busyStatus {
		busyStatus = true
		rtkPlatform.GoUpdateBusyStatus(busyStatus)
	}
}

func StopIdleTiming() {
	mutex.Lock()
	stopTiming()
	mutex.Unlock()
}

func SetBusyStatus() {
	mutex.Lock()
	defer mutex.Unlock()
	stopTiming()
	if !busyStatus {
		busyStatus = true
		rtkPlatform.GoUpdateBusyStatus(busyStatus)
	}
}

func startTiming() {
	rtkMisc.GoSafe(func() {
		timer := time.NewTimer(rtkGlobal.IdleInterval)
		defer timer.Stop()

		ctx, cancel := context.WithCancel(context.Background())
		mutex.Lock()
		stopTiming()
		cancelFn = cancel
		mutex.Unlock()

		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			mutex.Lock()
			if busyStatus {
				busyStatus = false
				rtkPlatform.GoUpdateBusyStatus(busyStatus)
			}
			mutex.Unlock()
			return
		}
	})
}

func stopTiming() {
	if cancelFn != nil {
		cancelFn()
		cancelFn = nil
	}
}
