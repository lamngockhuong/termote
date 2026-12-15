package core

import (
	"errors"
	"time"
)

// The Microsoft Store's copy opens at login through the one StartupTask its
// package declares (desktop/build/windows/msix/AppxManifest.xml.in), off by
// default; the Run key of a zip or setup install does not work for it (the
// package's registry is its own, and its exe's path changes with each
// version). What WinRT answers is read here, apart from the calls
// themselves (startup_task_windows.go), so it is tested on every OS.

// startupTaskID is the TaskId the manifest declares.
const startupTaskID = "TermoteStartup"

// startupTaskState is Windows.ApplicationModel.StartupTaskState.
type startupTaskState int32

const (
	startupTaskDisabled         startupTaskState = 0
	startupTaskDisabledByUser   startupTaskState = 1
	startupTaskEnabled          startupTaskState = 2
	startupTaskDisabledByPolicy startupTaskState = 3
	startupTaskEnabledByPolicy  startupTaskState = 4
)

// startupTaskEntry is the registration a StartupTask's state stands for:
// enabled is on; turned off in Settings > Apps > Startup or Task Manager is
// the user's, which the app never turns on again; set by policy is the
// organization's, which the app changes neither way. A state not known is
// read as off. The target is the task's id, so Repair never writes it.
func startupTaskEntry(s startupTaskState) autostartEntry {
	switch s {
	case startupTaskEnabled:
		return autostartEntry{present: true, target: startupTaskID}
	case startupTaskDisabledByUser:
		return autostartEntry{present: true, target: startupTaskID, disabled: true}
	case startupTaskEnabledByPolicy:
		return autostartEntry{present: true, target: startupTaskID, policy: true}
	case startupTaskDisabledByPolicy:
		return autostartEntry{policy: true}
	}
	return autostartEntry{}
}

// startupTaskEnableResult is what RequestEnableAsync's answer means: on, or
// refused when the user or the policy keeps it off.
func startupTaskEnableResult(s startupTaskState) error {
	switch s {
	case startupTaskEnabled, startupTaskEnabledByPolicy:
		return nil
	case startupTaskDisabledByUser, startupTaskDisabledByPolicy:
		return ErrAutostartRefused
	}
	return errors.New("the startup task stayed off")
}

// asyncStatus is Windows.Foundation.AsyncStatus.
type asyncStatus int32

const (
	asyncStarted   asyncStatus = 0
	asyncCompleted asyncStatus = 1
	asyncCanceled  asyncStatus = 2
	asyncError     asyncStatus = 3
)

// How a WinRT operation is waited for: its status asked every
// asyncPollEvery, for at most asyncPollLimit.
const (
	asyncPollEvery = 20 * time.Millisecond
	asyncPollLimit = 5 * time.Second
)

// errAsyncFailed is an operation WinRT ended without a result.
var errAsyncFailed = errors.New("the operation failed")

// waitAsync asks status until the operation ends, sleeping every between
// two asks: nil once completed, errAsyncFailed when canceled or failed, the
// error of status as is, and errAutostartTimeout once limit passed without
// an end (the caller cancels the operation then).
func waitAsync(status func() (asyncStatus, error), sleep func(time.Duration), every, limit time.Duration) error {
	for waited := time.Duration(0); ; waited += every {
		s, err := status()
		switch {
		case err != nil:
			return err
		case s == asyncCompleted:
			return nil
		case s == asyncCanceled || s == asyncError:
			return errAsyncFailed
		case waited >= limit:
			return errAutostartTimeout
		}
		sleep(every)
	}
}
