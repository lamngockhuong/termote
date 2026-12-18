//go:build windows

package core

import (
	"log"
	"syscall"
	"unsafe"
)

// activationKindStartupTask is ActivationKind.StartupTask: Windows started
// the package's StartupTask at login.
const activationKindStartupTask = 1020

// StartupTaskLaunch reports whether Windows started this copy through its
// package's StartupTask at login (the Store's copy, which gets no
// --autostart): it counts as that flag. Read once, before the instance
// lock, on a WinRT thread of its own; false without package identity or
// when it cannot be read (the window then shows).
func StartupTaskLaunch() bool {
	if !Packaged() {
		return false
	}
	kind, err := activationKind()
	if err != nil {
		log.Printf("autostart: the launch's kind cannot be read: %v", ErrKind(err))
		return false
	}
	return kind == activationKindStartupTask
}

// activationKind is AppInstance.GetActivatedEventArgs().Kind; -1 when
// Windows gives no arguments.
func activationKind() (int32, error) {
	kind := int32(-1)
	err := winrt(func() error {
		factory, err := activationFactory(classAppInstance, &iidAppInstanceStatics)
		if err != nil {
			return err
		}
		defer factory.release()
		var args *comObj
		r, _, _ := syscall.SyscallN(factory.vtbl[slotAppInstanceActivatedArgs], uintptr(unsafe.Pointer(factory)), uintptr(unsafe.Pointer(&args)))
		if err := hresult(r); err != nil {
			return err
		}
		if args == nil {
			return nil
		}
		defer args.release()
		r, _, _ = syscall.SyscallN(args.vtbl[slotActivatedKind], uintptr(unsafe.Pointer(args)), uintptr(unsafe.Pointer(&kind)))
		return hresult(r)
	})
	return kind, err
}
