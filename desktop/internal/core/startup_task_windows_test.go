//go:build windows

package core

import (
	"errors"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The IIDs are the Windows SDK's (windows.applicationmodel.h, asyncinfo.h):
// a wrong one makes every call fail, a wrong vtable place calls another
// method.
func TestStartupTaskIIDs(t *testing.T) {
	for want, got := range map[string]windows.GUID{
		"{EE5B60BD-A148-41A7-B26E-E8B88A1E62F8}": iidStartupTaskStatics,
		"{9D11E77F-9EA6-47AF-A6EC-46784C5BA254}": iidAppInstanceStatics,
		"{00000036-0000-0000-C000-000000000046}": iidAsyncInfo,
	} {
		if got.String() != want {
			t.Errorf("%s: %s", want, got.String())
		}
	}
	for name, got := range map[string][2]int{
		"GetAsync":              {slotStartupTaskGetAsync, 7},
		"RequestEnableAsync":    {slotStartupTaskRequestEnable, 6},
		"Disable":               {slotStartupTaskDisable, 7},
		"get_State":             {slotStartupTaskState, 8},
		"GetResults":            {slotAsyncOperationGetResults, 8},
		"get_Status":            {slotAsyncInfoStatus, 7},
		"Cancel":                {slotAsyncInfoCancel, 9},
		"GetActivatedEventArgs": {slotAppInstanceActivatedArgs, 7},
		"get_Kind":              {slotActivatedKind, 6},
	} {
		if got[0] != got[1] {
			t.Errorf("%s: slot %d", name, got[0])
		}
	}
}

var procCoGetApartmentType = windows.NewLazySystemDLL("ole32.dll").NewProc("CoGetApartmentType")

// winrt runs its call in the multithreaded apartment, on a thread that is
// not the caller's, and gives back its error.
func TestWinRTApartment(t *testing.T) {
	var apt, qualifier int32
	err := winrt(func() error {
		r, _, _ := procCoGetApartmentType.Call(uintptr(unsafe.Pointer(&apt)), uintptr(unsafe.Pointer(&qualifier)))
		return hresult(r)
	})
	// APTTYPE_MTA is 1.
	if err != nil || apt != 1 {
		t.Fatalf("apartment %d: %v", apt, err)
	}
	want := errors.New("fn")
	if err := winrt(func() error { return want }); err != want {
		t.Fatalf("error lost: %v", err)
	}
}

// Without package identity (a test, the zip) the calls fail cleanly: the
// factory is found, GetAsync refuses, and the launch is never a
// StartupTask's.
func TestStartupTaskUnpackaged(t *testing.T) {
	if Packaged() {
		t.Skip("runs with package identity")
	}
	if _, err := readStartupTask(); err == nil {
		t.Fatal("a StartupTask without a package")
	}
	if StartupTaskLaunch() {
		t.Fatal("a StartupTask launch without a package")
	}
	// Whatever Windows answers for an unpackaged process, it is not 1020.
	if kind, err := activationKind(); err == nil && kind == activationKindStartupTask {
		t.Fatal("kind 1020 without a package")
	}
	if hresultError(rpcEChangedMode).Error() != "HRESULT 0x80010106" || hresult(1) != nil || hresult(0x80004005) == nil {
		t.Fatal("HRESULTs")
	}
}

// The Store's registration is its StartupTask: on through RequestEnableAsync
// (the user's and the policy's off refused), off through Disable, and
// nothing written for a development build.
func TestStoreAutostart(t *testing.T) {
	state := startupTaskDisabled
	var enables, disables int
	s := &storeAutostart{
		version:   "1.2.3",
		readState: func() (startupTaskState, error) { return state, nil },
		enable: func() (startupTaskState, error) {
			enables++
			if state == startupTaskDisabled {
				state = startupTaskEnabled
			}
			return state, nil
		},
		disable: func() error { disables++; state = startupTaskDisabled; return nil },
	}
	a := &Autostart{plat: s}
	if st := a.State(); st.State != AutostartOff {
		t.Fatalf("before: %+v", st)
	}
	if err := a.Set(true); err != nil || enables != 1 || a.State().State != AutostartOn {
		t.Fatalf("on: %v %d", err, enables)
	}
	if a.Repair() {
		t.Fatal("repaired a StartupTask")
	}
	if err := a.Set(false); err != nil || disables != 1 || a.State().State != AutostartOff {
		t.Fatalf("off: %v %d", err, disables)
	}
	state = startupTaskDisabledByUser
	if err := a.Set(true); !errors.Is(err, ErrAutostartRefused) || enables != 1 {
		t.Fatalf("on after the user: %v", err)
	}
	// Turned off by the user between the read and the request.
	state = startupTaskDisabled
	s.enable = func() (startupTaskState, error) { return startupTaskDisabledByUser, nil }
	if err := a.Set(true); !errors.Is(err, ErrAutostartRefused) {
		t.Fatalf("refused by Windows: %v", err)
	}
	s.enable = func() (startupTaskState, error) { return 0, errAutostartTimeout }
	if err := a.Set(true); !errors.Is(err, errAutostartTimeout) {
		t.Fatalf("timeout: %v", err)
	}
	s.readState = func() (startupTaskState, error) { return 0, errors.New("no package") }
	if st := a.State(); st.State != AutostartOff {
		t.Fatalf("unreadable: %+v", st)
	}
	s.version = DevVersion
	if st := a.State(); st.State != AutostartUnavailable || st.Reason != AutostartReasonDev {
		t.Fatalf("dev: %+v", st)
	}
	if s.oldPath("x") != "x" || !s.samePath("a", "a") || s.unverified() {
		t.Fatal("helpers")
	}
	if p := newStoreAutostart("1.0.0"); p.readState == nil || p.enable == nil || p.disable == nil {
		t.Fatal("WinRT calls missing")
	}
}
