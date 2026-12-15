//go:build windows

package core

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The Store's StartupTask through WinRT, without cgo: combase.dll's
// activation and string functions, and each interface's methods called by
// their place in its vtable. Every call runs on one thread of its own in
// WinRT's multithreaded apartment (winrt), never on the main thread, which
// Wails keeps for its UI in a single-threaded one.

var (
	combase                    = windows.NewLazySystemDLL("combase.dll")
	procRoInitialize           = combase.NewProc("RoInitialize")
	procRoGetActivationFactory = combase.NewProc("RoGetActivationFactory")
	procWindowsCreateString    = combase.NewProc("WindowsCreateString")
	procWindowsDeleteString    = combase.NewProc("WindowsDeleteString")
)

const (
	// roInitMultithreaded is RO_INIT_MULTITHREADED.
	roInitMultithreaded = 1
	// rpcEChangedMode is RPC_E_CHANGED_MODE: the thread is already in a
	// single-threaded apartment.
	rpcEChangedMode = 0x80010106
)

// The interfaces' IIDs, from the Windows SDK's windows.applicationmodel.h
// and asyncinfo.h; a test keeps them.
var (
	iidStartupTaskStatics = windows.GUID{Data1: 0xee5b60bd, Data2: 0xa148, Data3: 0x41a7,
		Data4: [8]byte{0xb2, 0x6e, 0xe8, 0xb8, 0x8a, 0x1e, 0x62, 0xf8}}
	iidAppInstanceStatics = windows.GUID{Data1: 0x9d11e77f, Data2: 0x9ea6, Data3: 0x47af,
		Data4: [8]byte{0xa6, 0xec, 0x46, 0x78, 0x4c, 0x5b, 0xa2, 0x54}}
	iidAsyncInfo = windows.GUID{Data1: 0x00000036, Data2: 0x0000, Data3: 0x0000,
		Data4: [8]byte{0xc0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
)

// The runtime classes whose factories are asked.
const (
	classStartupTask = "Windows.ApplicationModel.StartupTask"
	classAppInstance = "Windows.ApplicationModel.AppInstance"
)

// The methods' places in their vtables: IUnknown's three, then
// IInspectable's three, then the interface's own in the SDK's order.
const (
	slotQueryInterface = 0
	slotRelease        = 2
	// IStartupTaskStatics: GetForCurrentPackageAsync, GetAsync.
	slotStartupTaskGetAsync = 7
	// IStartupTask: RequestEnableAsync, Disable, get_State, get_TaskId.
	slotStartupTaskRequestEnable = 6
	slotStartupTaskDisable       = 7
	slotStartupTaskState         = 8
	// IAsyncOperation<T>: put_Completed, get_Completed, GetResults.
	slotAsyncOperationGetResults = 8
	// IAsyncInfo: get_Id, get_Status, get_ErrorCode, Cancel, Close.
	slotAsyncInfoStatus = 7
	slotAsyncInfoCancel = 9
	// IAppInstanceStatics: get_RecommendedInstance, GetActivatedEventArgs.
	slotAppInstanceActivatedArgs = 7
	// IActivatedEventArgs: get_Kind, get_PreviousExecutionState, ...
	slotActivatedKind = 6
)

// comObj is a WinRT object as its pointer reaches Go: its first word is its
// vtable.
type comObj struct{ vtbl *[16]uintptr }

func (o *comObj) release() {
	if o != nil {
		syscall.SyscallN(o.vtbl[slotRelease], uintptr(unsafe.Pointer(o)))
	}
}

// hresultError is a failed HRESULT.
type hresultError uint32

func (e hresultError) Error() string { return fmt.Sprintf("HRESULT 0x%08X", uint32(e)) }

// hresult is the error of a method's answer: nil for S_OK and S_FALSE.
func hresult(r uintptr) error {
	if int32(uint32(r)) < 0 {
		return hresultError(uint32(r))
	}
	return nil
}

// errNoObject is a method that answered success without its object.
var errNoObject = errors.New("WinRT answered no object")

// winrt runs fn on the one WinRT thread of the process, in the
// multithreaded apartment, and waits for it. The thread enters the apartment
// once and never leaves it: leaving it after each call (the last thread of
// the apartment) tore the apartment down between calls, and the next
// StartupTask call then read a stale state or failed with
// CO_E_SERVER_STOPPING (measured with the Store's package layout). A thread
// found in a single-threaded apartment already (left so by other code) is
// given up, never unlocked so that it ends, and another tried.
func winrt(fn func() error) error {
	calls, err := winrtThread()
	if err != nil {
		return err
	}
	done := make(chan error, 1)
	calls <- func() { done <- fn() }
	return <-done
}

var (
	winrtMu    sync.Mutex
	winrtCalls chan func()
)

// winrtThread starts the WinRT thread the first time, and is its queue.
func winrtThread() (chan func(), error) {
	winrtMu.Lock()
	defer winrtMu.Unlock()
	if winrtCalls != nil {
		return winrtCalls, nil
	}
	for _, p := range []*windows.LazyProc{procRoInitialize, procRoGetActivationFactory,
		procWindowsCreateString, procWindowsDeleteString} {
		if err := p.Find(); err != nil {
			return nil, err
		}
	}
	var err error
	for range 3 {
		calls, ready := make(chan func()), make(chan error, 1)
		go func() {
			runtime.LockOSThread()
			r, _, _ := procRoInitialize.Call(roInitMultithreaded)
			if err := hresult(r); err != nil {
				ready <- err
				return
			}
			ready <- nil
			for call := range calls {
				call()
			}
		}()
		if err = <-ready; err == nil {
			winrtCalls = calls
			return calls, nil
		}
		if err != hresultError(rpcEChangedMode) {
			return nil, err
		}
	}
	return nil, err
}

// hstring is a WinRT string made by WindowsCreateString.
type hstring uintptr

func newHString(s string) (hstring, error) {
	u, err := windows.UTF16FromString(s)
	if err != nil {
		return 0, err
	}
	var h hstring
	r, _, _ := procWindowsCreateString.Call(uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&h)))
	if err := hresult(r); err != nil {
		return 0, err
	}
	return h, nil
}

func (h hstring) delete() { procWindowsDeleteString.Call(uintptr(h)) }

// activationFactory is class's factory as iid: released by the caller.
func activationFactory(class string, iid *windows.GUID) (*comObj, error) {
	h, err := newHString(class)
	if err != nil {
		return nil, err
	}
	defer h.delete()
	var f *comObj
	r, _, _ := procRoGetActivationFactory.Call(uintptr(h), uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&f)))
	if err := hresult(r); err != nil {
		return nil, err
	}
	if f == nil {
		return nil, errNoObject
	}
	return f, nil
}

// awaitOperation waits for the IAsyncOperation op to end (waitAsync, its
// IAsyncInfo asked); one that has not ended in time is canceled.
func awaitOperation(op *comObj) error {
	var info *comObj
	r, _, _ := syscall.SyscallN(op.vtbl[slotQueryInterface], uintptr(unsafe.Pointer(op)),
		uintptr(unsafe.Pointer(&iidAsyncInfo)), uintptr(unsafe.Pointer(&info)))
	if err := hresult(r); err != nil {
		return err
	}
	if info == nil {
		return errNoObject
	}
	defer info.release()
	err := waitAsync(func() (asyncStatus, error) {
		var s asyncStatus
		r, _, _ := syscall.SyscallN(info.vtbl[slotAsyncInfoStatus], uintptr(unsafe.Pointer(info)), uintptr(unsafe.Pointer(&s)))
		return s, hresult(r)
	}, time.Sleep, asyncPollEvery, asyncPollLimit)
	if errors.Is(err, errAutostartTimeout) {
		syscall.SyscallN(info.vtbl[slotAsyncInfoCancel], uintptr(unsafe.Pointer(info)))
	}
	return err
}

// withStartupTask runs fn with the package's StartupTask TermoteStartup,
// on a WinRT thread (winrt). Without package identity GetAsync fails.
func withStartupTask(fn func(task *comObj) error) error {
	return winrt(func() error {
		factory, err := activationFactory(classStartupTask, &iidStartupTaskStatics)
		if err != nil {
			return err
		}
		defer factory.release()
		id, err := newHString(startupTaskID)
		if err != nil {
			return err
		}
		defer id.delete()
		var op *comObj
		r, _, _ := syscall.SyscallN(factory.vtbl[slotStartupTaskGetAsync], uintptr(unsafe.Pointer(factory)),
			uintptr(id), uintptr(unsafe.Pointer(&op)))
		if err := hresult(r); err != nil {
			return err
		}
		if op == nil {
			return errNoObject
		}
		defer op.release()
		if err := awaitOperation(op); err != nil {
			return err
		}
		var task *comObj
		r, _, _ = syscall.SyscallN(op.vtbl[slotAsyncOperationGetResults], uintptr(unsafe.Pointer(op)), uintptr(unsafe.Pointer(&task)))
		if err := hresult(r); err != nil {
			return err
		}
		if task == nil {
			// GetAsync of a TaskId the manifest does not declare.
			return errNoObject
		}
		defer task.release()
		return fn(task)
	})
}

// readStartupTask reads the task's state now.
func readStartupTask() (startupTaskState, error) {
	var s startupTaskState
	err := withStartupTask(func(task *comObj) error {
		r, _, _ := syscall.SyscallN(task.vtbl[slotStartupTaskState], uintptr(unsafe.Pointer(task)), uintptr(unsafe.Pointer(&s)))
		return hresult(r)
	})
	return s, err
}

// enableStartupTask asks Windows to turn the task on: its answer is the
// state after (the user's and the policy's off stay off).
func enableStartupTask() (startupTaskState, error) {
	var s startupTaskState
	err := withStartupTask(func(task *comObj) error {
		var op *comObj
		r, _, _ := syscall.SyscallN(task.vtbl[slotStartupTaskRequestEnable], uintptr(unsafe.Pointer(task)), uintptr(unsafe.Pointer(&op)))
		if err := hresult(r); err != nil {
			return err
		}
		if op == nil {
			return errNoObject
		}
		defer op.release()
		if err := awaitOperation(op); err != nil {
			return err
		}
		r, _, _ = syscall.SyscallN(op.vtbl[slotAsyncOperationGetResults], uintptr(unsafe.Pointer(op)), uintptr(unsafe.Pointer(&s)))
		return hresult(r)
	})
	return s, err
}

// disableStartupTask turns the task off.
func disableStartupTask() error {
	return withStartupTask(func(task *comObj) error {
		r, _, _ := syscall.SyscallN(task.vtbl[slotStartupTaskDisable], uintptr(unsafe.Pointer(task)))
		return hresult(r)
	})
}

// storeAutostart is the Store's copy's StartupTask: no registry value, no
// file, no path of the app's.
type storeAutostart struct {
	version string
	// Tests replace the three WinRT calls.
	readState func() (startupTaskState, error)
	enable    func() (startupTaskState, error)
	disable   func() error
}

func newStoreAutostart(version string) *storeAutostart {
	return &storeAutostart{version: version, readState: readStartupTask,
		enable: enableStartupTask, disable: disableStartupTask}
}

func (s *storeAutostart) location() (string, string) {
	if s.version == DevVersion {
		return "", AutostartReasonDev
	}
	return startupTaskID, ""
}

func (s *storeAutostart) read() (autostartEntry, error) {
	st, err := s.readState()
	if err != nil {
		return autostartEntry{}, err
	}
	return startupTaskEntry(st), nil
}

func (s *storeAutostart) write(string) error {
	st, err := s.enable()
	if err != nil {
		return err
	}
	return startupTaskEnableResult(st)
}

func (s *storeAutostart) remove() error             { return s.disable() }
func (s *storeAutostart) unverified() bool          { return false }
func (s *storeAutostart) oldPath(p string) string   { return p }
func (s *storeAutostart) samePath(a, b string) bool { return a == b }
