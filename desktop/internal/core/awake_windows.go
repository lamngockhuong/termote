//go:build windows

package core

import (
	"fmt"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// On Windows the hold is a power request (PowerCreateRequest with the
// reason as a simple string, PowerSetRequest(PowerRequestSystemRequired)):
// the system does not sleep while idle, the display may still turn off. The
// request's handle is kept for the app's life and cleared on release; it is
// held by the process, not a thread (SetThreadExecutionState is), and ends
// with it. powercfg /requests shows it.

var (
	kernel32               = windows.NewLazySystemDLL("kernel32.dll")
	procPowerCreateRequest = kernel32.NewProc("PowerCreateRequest")
	procPowerSetRequest    = kernel32.NewProc("PowerSetRequest")
	procPowerClearRequest  = kernel32.NewProc("PowerClearRequest")
	procGetSystemPowerStat = kernel32.NewProc("GetSystemPowerStatus")
)

const (
	powerRequestContextVersion      = 0
	powerRequestContextSimpleString = 0x1
	powerRequestSystemRequired      = 1
)

// reasonContext is REASON_CONTEXT with its SimpleReasonString; the padding
// covers the union's larger member.
type reasonContext struct {
	Version uint32
	Flags   uint32
	Reason  *uint16
	_       [2]uintptr
}

// systemPowerStatus is SYSTEM_POWER_STATUS.
type systemPowerStatus struct {
	ACLineStatus        byte
	BatteryFlag         byte
	BatteryLifePercent  byte
	SystemStatusFlag    byte
	BatteryLifeTime     uint32
	BatteryFullLifeTime uint32
}

type windowsBlocker struct {
	mu     sync.Mutex
	handle windows.Handle
	reason *uint16
	held   bool
}

func newSleepBlocker() sleepBlocker { return &windowsBlocker{} }

func (w *windowsBlocker) Hold(reason string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.held {
		return nil
	}
	if err := procPowerCreateRequest.Find(); err != nil {
		return fmt.Errorf("%w: %v", errAwakeUnsupported, err)
	}
	if w.handle == 0 {
		r, err := windows.UTF16PtrFromString(reason)
		if err != nil {
			return err
		}
		ctx := reasonContext{Version: powerRequestContextVersion, Flags: powerRequestContextSimpleString, Reason: r}
		h, _, err := procPowerCreateRequest.Call(uintptr(unsafe.Pointer(&ctx)))
		if windows.Handle(h) == windows.InvalidHandle || h == 0 {
			return fmt.Errorf("PowerCreateRequest: %w", err)
		}
		w.handle, w.reason = windows.Handle(h), r
	}
	if ok, _, err := procPowerSetRequest.Call(uintptr(w.handle), powerRequestSystemRequired); ok == 0 {
		return fmt.Errorf("PowerSetRequest: %w", err)
	}
	w.held = true
	return nil
}

func (w *windowsBlocker) Release() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.held {
		return nil
	}
	w.held = false
	if ok, _, err := procPowerClearRequest.Call(uintptr(w.handle), powerRequestSystemRequired); ok == 0 {
		return fmt.Errorf("PowerClearRequest: %w", err)
	}
	return nil
}

type windowsPower struct{}

func newPowerSource() powerSource { return windowsPower{} }

// OnBattery reads ACLineStatus: 0 on battery, 1 plugged in, 255 unknown.
func (windowsPower) OnBattery() (bool, bool) {
	var s systemPowerStatus
	if ok, _, _ := procGetSystemPowerStat.Call(uintptr(unsafe.Pointer(&s))); ok == 0 {
		return false, false
	}
	return windowsLineOnBattery(s.ACLineStatus)
}

// windowsLineOnBattery reads an ACLineStatus.
func windowsLineOnBattery(line byte) (onBattery, known bool) {
	switch line {
	case 0:
		return true, true
	case 1:
		return false, true
	}
	return false, false
}
