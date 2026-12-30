// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hcs

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"sync/atomic"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"

	workloads "go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
)

// Driver starts VMs. Each VM gets the right to change its files, so they must be
// its own copies, the kernel and the initrd too. Each disk must be a fixed VHD,
// which [AddFooter] makes from a raw disk, in a file whose name ends in .vhd.
type Driver struct {
	Console io.Writer // Gets the guest's console. It must limit what it keeps.
}

type machineVM struct {
	name      string
	guest     net.Listener
	console   io.Closer
	files     []string // Those that the VM's account may open.
	destroyed atomic.Bool
	done      chan struct{} // Closed once nothing of the VM is left.
	exited    chan workloads.VMExit
	cleanup   error // Set before done closes.

	lock   sync.Mutex // Keeps system open while a call uses it.
	system system     // Zero once closed.
}

// Name names the VMM.
func (Driver) Name() string { return "hcs" }

// CheckHost returns nil if this computer has the functions that a VM needs.
// Otherwise its error wraps ErrUnavailable and names what is missing. It doesn't
// ask whether this account may start a VM.
func (Driver) CheckHost(context.Context) error { return checkHost() }

// Start checks what CheckHost does, and boots machine. Start returns once the VM
// runs, before the guest has connected. The VM ends if this process dies.
//
//nolint:ireturn // Start has to match hypervisor.Driver, also on Windows.
func (d Driver) Start(ctx context.Context, machine workloads.Machine) (hypervisor.VM, error) {
	err := d.CheckHost(ctx)
	if err != nil {
		return nil, err
	}

	err = checkDisks(machine.Disks)
	if err != nil {
		return nil, err
	}

	machine, err = absolute(machine)
	if err != nil {
		return nil, fmt.Errorf("find the VM's files: %w", err)
	}

	made := new(machineVM)
	made.name = "afakt-" + rand.Text()
	made.done, made.exited = make(chan struct{}), make(chan workloads.VMExit, 1)

	err = made.start(ctx, machine, d.Console)
	if err != nil {
		// Closing the handle ends a VM that was created.
		return nil, errors.Join(err, made.release())
	}

	go made.watch()

	return made, nil
}

// hvsock is the guest's listener. Once closed, it fails as the other drivers'
// listeners do, with net.ErrClosed.
type hvsock struct{ net.Listener }

func (l hvsock) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if errors.Is(err, os.ErrClosed) {
		err = fmt.Errorf("%w: %w", net.ErrClosed, err)
	}

	return conn, err
}

// Guest is where the guest connects.
func (vm *machineVM) Guest() net.Listener { return vm.guest }

// Exited delivers one value once the VM has ended.
func (vm *machineVM) Exited() <-chan workloads.VMExit { return vm.exited }

// Destroy stops the VM without asking the guest, and returns once nothing of it
// is left.
func (vm *machineVM) Destroy(ctx context.Context) error {
	var failed error

	vm.lock.Lock()

	if vm.system != 0 {
		vm.destroyed.Store(true)
		// It fails if the VM ended just now, so what counts is the end itself.
		_, failed = vm.system.do(ctx, terminateSystem)
	}

	vm.lock.Unlock()

	select {
	case <-vm.done:
		return vm.cleanup
	case <-ctx.Done():
		return errors.Join(fmt.Errorf("destroy the VM: %w", ctx.Err()), failed)
	}
}

func (vm *machineVM) start(
	ctx context.Context, machine workloads.Machine, console io.Writer,
) error {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return fmt.Errorf("find this account: %w", err)
	}

	owner := user.User.Sid.String()

	err = vm.grant(machine)
	if err != nil {
		return err
	}

	pipe := `\\.\pipe\` + vm.name

	configuration, err := document(machine, pipe, owner)
	if err != nil {
		return fmt.Errorf("describe the VM: %w", err)
	}

	vm.system, err = create(ctx, vm.name, configuration)
	if err != nil {
		return fmt.Errorf("create the VM: %w", err)
	}

	address, err := vm.system.address(ctx)
	if err != nil {
		return fmt.Errorf("find the VM's address: %w", err)
	}

	vm.console, err = dialConsole(ctx, pipe, console)
	if err != nil {
		return err
	}

	// The guest dials as soon as it's up, so the listener comes first.
	guest, err := winio.ListenHvsock(&winio.HvsockAddr{
		VMID: address, ServiceID: winio.VsockServiceID(machine.GuestPort),
	})
	if err != nil {
		return fmt.Errorf("listen for the guest: %w", err)
	}

	vm.guest = hvsock{guest}

	_, err = vm.system.do(ctx, startSystem)
	if err != nil {
		return fmt.Errorf("start the VM: %w", err)
	}

	return nil
}

func (vm *machineVM) grant(machine workloads.Machine) error {
	files := append(make([]string, 0, len(machine.Disks)+bootFiles), machine.Kernel, machine.Initrd)
	for _, disk := range machine.Disks {
		files = append(files, disk.Path)
	}

	for _, file := range files {
		err := access(grantAccess, vm.name, file)
		if err != nil {
			return fmt.Errorf("let the VM open %s: %w", file, err)
		}

		vm.files = append(vm.files, file)
	}

	return nil
}

// watch waits for the VM's end, gives back what it held, and reports it.
func (vm *machineVM) watch() {
	// If the wait itself fails, release still ends the VM, by closing its handle.
	report, err := vm.system.await()
	ended := exit(report, err, vm.destroyed.Load())

	vm.cleanup = errors.Join(err, vm.release())
	vm.exited <- ended

	close(vm.done)
}

// release gives back what the VM held.
func (vm *machineVM) release() error {
	vm.lock.Lock()

	if vm.system != 0 {
		vm.system.close()
		vm.system = 0
	}

	vm.lock.Unlock()

	for _, end := range []io.Closer{vm.guest, vm.console} {
		if end != nil {
			_ = end.Close() // Its owner may have closed it.
		}
	}

	failed := make([]error, 0, len(vm.files))
	for _, file := range vm.files {
		failed = append(failed, unlessGone(access(revokeAccess, vm.name, file)))
	}

	return errors.Join(failed...)
}

// unlessGone drops the error of a file that isn't there. The initrd's owner may
// have deleted it during the boot, because it has a key.
func unlessGone(err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	return err
}
