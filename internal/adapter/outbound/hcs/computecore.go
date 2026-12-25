// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build windows

//nolint:gosec // The service's functions take pointers.
package hcs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"
	"unsafe"

	"github.com/Microsoft/go-winio/pkg/guid"
	"golang.org/x/sys/windows"
)

// The compute service's functions, in computecore.dll. Microsoft's Go library
// keeps its own versions in an internal package.
//
//nolint:gochecknoglobals // Handles to the library's functions.
var (
	library         = windows.NewLazySystemDLL("computecore.dll")
	createOperation = library.NewProc("HcsCreateOperation")
	closeOperation  = library.NewProc("HcsCloseOperation")
	waitOperation   = library.NewProc("HcsWaitForOperationResult")
	createSystem    = library.NewProc("HcsCreateComputeSystem")
	startSystem     = library.NewProc("HcsStartComputeSystem")
	terminateSystem = library.NewProc("HcsTerminateComputeSystem")
	readSystem      = library.NewProc("HcsGetComputeSystemProperties")
	awaitSystem     = library.NewProc("HcsWaitForComputeSystemExit")
	closeSystem     = library.NewProc("HcsCloseComputeSystem")
	grantAccess     = library.NewProc("HcsGrantVmAccess")
	revokeAccess    = library.NewProc("HcsRevokeVmAccess")
)

const (
	callLimit = 30 * time.Second
	// notMember is what the service answers to an account without the right.
	notMember = 0x8037011b
	// fromWin32 is the upper half of an HRESULT that has a Win32 error in its lower half.
	fromWin32 = 0x8007
)

// ErrUnavailable reports what a host lacks to run a VM.
var ErrUnavailable = errors.New("hcs is unavailable")

// checkHost comes before any call: one to a missing function ends the program.
func checkHost() error {
	err := awaitSystem.Find() // The newest function that this package calls.
	if err != nil {
		return fmt.Errorf(
			"%w: turn Hyper-V on, in Windows Pro or Enterprise: %w",
			ErrUnavailable,
			err,
		)
	}

	return nil
}

// system is an open handle to a VM.
type system uintptr

func text(value string) *uint16 {
	pointer, err := windows.UTF16PtrFromString(value)
	if err != nil {
		return nil // Only a text with a NUL in it. The service refuses the call.
	}

	return pointer
}

// failure reads an HRESULT, in which a set top bit means an error.
func failure(result uintptr) error {
	code := uint32(result & math.MaxUint32)
	if code>>31 == 0 {
		return nil
	}

	if code == notMember {
		return fmt.Errorf("%w: add this account to Hyper-V Administrators", ErrUnavailable)
	}

	cause := windows.Errno(code)
	if code>>16 == fromWin32 {
		cause &= math.MaxUint16
	}

	return fmt.Errorf("error 0x%08x: %w", code, cause)
}

// take copies a text that the service allocated, and frees it.
func take(document *uint16) string {
	if document == nil {
		return ""
	}

	value := windows.UTF16PtrToString(document)
	_, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(document)))

	return value
}

// operation makes one call that the service finishes later, and waits for it
// until ctx's deadline.
func operation(ctx context.Context, call func(operation uintptr) uintptr) (string, error) {
	limit := callLimit
	if deadline, ok := ctx.Deadline(); ok {
		limit = min(limit, max(0, time.Until(deadline)))
	}

	handle, _, err := createOperation.Call(0, 0)
	if handle == 0 {
		return "", fmt.Errorf("create an operation: %w", err)
	}

	defer func() { _, _, _ = closeOperation.Call(handle) }()

	err = failure(call(handle))
	if err != nil {
		return "", err
	}

	var document *uint16

	result, _, _ := waitOperation.Call(
		handle, uintptr(limit.Milliseconds()), uintptr(unsafe.Pointer(&document)),
	)
	detail := take(document)

	err = failure(result)
	if err != nil && detail != "" {
		err = fmt.Errorf("%w: %s", err, detail)
	}

	return detail, err
}

// create returns a handle even with an error, if the service made one.
func create(ctx context.Context, name, configuration string) (system, error) {
	var made system

	_, err := operation(ctx, func(operation uintptr) uintptr {
		result, _, _ := createSystem.Call(uintptr(unsafe.Pointer(text(name))),
			uintptr(unsafe.Pointer(text(configuration))), operation, 0,
			uintptr(unsafe.Pointer(&made)))

		return result
	})

	return made, err
}

// do makes one of the calls that take a VM, an operation and nothing else.
func (s system) do(ctx context.Context, call *windows.LazyProc) (string, error) {
	return operation(ctx, func(operation uintptr) uintptr {
		result, _, _ := call.Call(uintptr(s), operation, 0)

		return result
	})
}

// address is the VM's address for sockets, its runtime ID. The service chooses
// it.
func (s system) address(ctx context.Context) (guid.GUID, error) {
	var properties struct {
		Runtime string `json:"runtimeId"`
	}

	document, err := s.do(ctx, readSystem)
	if err == nil {
		err = json.Unmarshal([]byte(document), &properties)
	}

	if err != nil {
		return guid.GUID{}, errors.Join(err)
	}

	address, err := guid.FromString(properties.Runtime)

	return address, errors.Join(err)
}

// await blocks until the VM has ended, and returns the service's report.
func (s system) await() (string, error) {
	var document *uint16

	result, _, _ := awaitSystem.Call(
		uintptr(s),
		windows.INFINITE,
		uintptr(unsafe.Pointer(&document)),
	)

	return take(document), failure(result)
}

//nolint:dogsled // Nothing to do about a failure.
func (s system) close() { _, _, _ = closeSystem.Call(uintptr(s)) }

// access grants or revokes the right of the account that Windows makes for this
// VM to open a file. It changes the file's own access list.
func access(call *windows.LazyProc, name, path string) error {
	result, _, _ := call.Call(
		uintptr(unsafe.Pointer(text(name))), uintptr(unsafe.Pointer(text(path))),
	)

	return failure(result)
}
