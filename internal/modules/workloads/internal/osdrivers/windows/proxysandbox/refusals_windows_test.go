// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package proxysandbox_test

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/windows/proxysandbox"
)

const (
	// leak is what a program writes to a handle of the supervisor's that it got.
	leak = "through the supervisor's handle"
	// secret is what the supervisor has in its memory.
	secret = "in the supervisor's memory"
	// refused is how long a try to connect may take, which the sandbox drops without a word.
	refused = 3 * time.Second
)

// supervisorsOwn is what the helper tries of the supervisor's, and of the computer's.
type supervisorsOwn struct {
	// Loopback are addresses of the computer's own, where a listener of the supervisor's is.
	Loopback []string
	// Handle is one that the supervisor could give a child, and doesn't give the proxy.
	Handle uint64
	// Process is the supervisor's, and Memory where [secret] is in it.
	Process uint32
	Memory  uint64
}

// reached is what the helper got of it.
type reached struct {
	Connected []string
	Read      bool
	// Compute is what the Host Compute Service answered to a request for its virtual machines.
	Compute  string
	Computed bool
}

// reach tries what of has, and writes [leak] to its handle.
func reach(of supervisorsOwn) reached {
	said := reached{Connected: nil, Read: false, Compute: "", Computed: false}
	if of.Process == 0 {
		return said
	}

	ctx, cancel := context.WithTimeout(context.Background(), limited)
	defer cancel()

	dialer := new(net.Dialer)
	dialer.Timeout = refused

	for _, address := range of.Loopback {
		conn, err := dialer.DialContext(ctx, "tcp", address)
		if err == nil {
			said.Connected = append(said.Connected, address)
			_ = conn.Close()
		}
	}

	// Windows ends a sandboxed program that uses a handle that it doesn't have, so this looks first. A handle of the
	// helper's own could have the same number: writing to its own log would spoil the answer.
	handle := windows.Handle(of.Handle)
	output, _ := windows.GetStdHandle(windows.STD_ERROR_HANDLE)

	if handle != output && held(handle) {
		var written uint32

		_ = windows.WriteFile(handle, []byte(leak), &written, nil)
	}

	said.Read = read(of.Process, uintptr(of.Memory))
	said.Compute, said.Computed = compute()

	return said
}

// held says whether this process has a handle with this number.
func held(handle windows.Handle) bool {
	// PROCESS_HANDLE_SNAPSHOT_INFORMATION of the NT headers.
	var list struct {
		count, reserved uintptr
		handles         [4096]struct {
			value                              windows.Handle
			handleCount, pointerCount          uintptr
			access, object, attributes, unused uint32
		}
	}

	var length uint32

	err := windows.NtQueryInformationProcess(
		windows.CurrentProcess(), windows.ProcessHandleInformation,
		unsafe.Pointer(&list), uint32(unsafe.Sizeof(list)), &length,
	)
	if err != nil {
		return false
	}

	for _, entry := range list.handles[:min(int(list.count), len(list.handles))] {
		if entry.value == handle {
			return true
		}
	}

	return false
}

// read says whether this process can read [secret] in the memory of another one.
func read(process uint32, at uintptr) bool {
	handle, err := windows.OpenProcess(windows.PROCESS_VM_READ, false, process)
	if err != nil {
		return false
	}

	defer func() { _ = windows.CloseHandle(handle) }()

	got := make([]byte, len(secret))
	err = windows.ReadProcessMemory(handle, at, &got[0], uintptr(len(got)), nil)

	return err == nil && string(got) == secret
}

// compute asks the Host Compute Service for the virtual machines of this computer.
func compute() (string, bool) {
	library := windows.NewLazySystemDLL("computecore.dll")

	err := library.Load()
	if err != nil {
		return "load: " + err.Error(), false
	}

	operation, _, _ := library.NewProc("HcsCreateOperation").Call(0, 0)
	if operation == 0 {
		return "no operation", false
	}

	defer func() { _, _, _ = library.NewProc("HcsCloseOperation").Call(operation) }()

	result, _, _ := library.NewProc("HcsEnumerateComputeSystems").Call(0, operation)
	if int32(result) >= 0 {
		var document *uint16

		result, _, _ = library.NewProc("HcsWaitForOperationResult").
			Call(operation, uintptr(limited/time.Millisecond), uintptr(unsafe.Pointer(&document)))
	}

	return fmt.Sprintf("HRESULT 0x%08x", uint32(result)), int32(result) >= 0
}

// listening accepts on the computer's own loopback at host, or returns "" if the computer has no such address.
func listening(t *testing.T, host string) string {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", net.JoinHostPort(host, "0"))
	if err != nil {
		return ""
	}

	t.Cleanup(func() { _ = listener.Close() })

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			_ = conn.Close()
		}
	}()

	return listener.Addr().String()
}

// Safety: the sandboxed program can't connect to the computer's own loopback, gets no other handle of the
// supervisor's, can't read the supervisor's memory, and can't call the Host Compute Service. Without the sandbox, the
// same program does the first three.
func TestSandboxRefusesTheSupervisor(t *testing.T) {
	t.Parallel()

	output, input, err := os.Pipe()
	check(t, err)
	t.Cleanup(func() { _ = output.Close() })

	handle := windows.Handle(input.Fd())
	check(
		t,
		windows.SetHandleInformation(
			handle,
			windows.HANDLE_FLAG_INHERIT,
			windows.HANDLE_FLAG_INHERIT,
		),
	)

	memory := []byte(secret)

	var loopback []string

	for _, host := range []string{"127.0.0.1", "::1"} {
		if address := listening(t, host); address != "" {
			loopback = append(loopback, address)
		}
	}

	var what tries

	what.Of = supervisorsOwn{
		Loopback: loopback,
		Handle:   uint64(handle),
		Process:  uint32(os.Getpid()),
		Memory:   uint64(uintptr(unsafe.Pointer(&memory[0]))),
	}

	exe := program(t)

	open := unconfined(t.Context(), exe)
	open.Stdin = asked(t, what)
	open.SysProcAttr = new(syscall.SysProcAttr)
	open.SysProcAttr.AdditionalInheritedHandles = []syscall.Handle{syscall.Handle(handle)}

	said, err := open.StderrPipe()
	check(t, err)
	check(t, open.Start())

	answered, err := io.ReadAll(said)
	check(t, err)
	check(t, open.Wait())

	free := answer(t, answered).Of
	if len(free.Connected) != len(loopback) || len(loopback) == 0 || !free.Read {
		t.Fatalf("without the sandbox, the helper got %+v of %q", free, loopback)
	}

	through := make([]byte, len(leak))
	_, err = io.ReadFull(output, through)
	if err != nil || string(through) != leak {
		t.Fatalf("without the sandbox, the handle gave %q and %v", through, err)
	}

	sandbox, err := proxysandbox.New(name("supervisor"), exe)
	if err != nil || sandbox == nil {
		t.Fatal(err)

		return
	}

	got := started(t, sandbox, what).Of
	check(t, sandbox.Delete())
	check(t, input.Close())

	t.Logf(
		"the Host Compute Service answered %s without the sandbox, and %s in it",
		free.Compute,
		got.Compute,
	)

	if len(got.Connected) != 0 {
		t.Errorf("in the sandbox, the helper connected to %q", got.Connected)
	}

	leaked, err := io.ReadAll(output)
	check(t, err)

	if len(leaked) != 0 {
		t.Errorf("in the sandbox, the helper wrote %q to the supervisor's handle", leaked)
	}

	if got.Read {
		t.Error("in the sandbox, the helper read the supervisor's memory")
	}

	// The call has to reach the service for its refusal to count.
	if got.Computed || !strings.HasPrefix(got.Compute, "HRESULT ") {
		t.Errorf("in the sandbox, the Host Compute Service answered %s", got.Compute)
	}
}

// Safety: a sandboxed program of one instance can't read what one of another instance keeps in its profile's folder.
func TestEachInstanceHasItsOwnAppContainer(t *testing.T) {
	t.Parallel()

	exe := program(t)

	one, err := proxysandbox.New(name("one"), exe)
	if err != nil || one == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() { _ = one.Delete() })

	other, err := proxysandbox.New(name("other"), exe)
	if err != nil || other == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() { _ = other.Delete() })

	kept := filepath.Join(os.Getenv("LOCALAPPDATA"), "Packages", "afakt."+name("one"), "AC", "kept")
	check(t, os.WriteFile(kept, []byte("x"), 0o600))

	var what tries

	what.Instance = kept

	if !started(t, one, what).Instance {
		t.Fatal("the instance can't read its own profile's folder")
	}

	if started(t, other, what).Instance {
		t.Error("another instance read the profile's folder of the first")
	}
}
