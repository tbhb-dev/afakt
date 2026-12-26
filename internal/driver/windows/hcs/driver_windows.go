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
	"path/filepath"
	"sync"
	"sync/atomic"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/files"
)

const (
	consoleName  = "console"
	consoleLimit = 1 << 20
	privateFile  = 0o600
)

// Driver starts VMs from raw disks. For each disk, Start makes the fixed VHD
// NAME.vhd in Dir, and gives the VM only that file: a copy of a read-only disk,
// and a hard link to a writable one, which has to be this VM's own, on Dir's
// volume. So a writable disk's file grows by the footer's sector, and keeps it.
// The VM may change its kernel and initrd, so they must be its own copies.
//
// The VM's end removes the files NAME.vhd. If this process is killed, they stay,
// and Start fails on them until Dir's owner removes them.
type Driver struct {
	Dir string // This VM's folder. It must exist.
	// Console, if set, gets the guest's console, and must limit what it keeps.
	// Without it, the file console in Dir gets the first MiB.
	Console io.Writer
}

type machineVM struct {
	name      string
	guest     net.Listener
	console   io.Closer
	log       io.Closer       // The console's file, if the caller gave no Console.
	disks     []workload.Disk // Those that makeDisks made.
	files     []string        // Those that the VM's account may open.
	destroyed atomic.Bool
	done      chan struct{} // Closed once nothing of the VM is left.
	exited    chan workload.VMExit
	cleanup   error // Set before done closes.

	lock   sync.Mutex // Keeps system open while a call uses it.
	system system     // Zero once closed.
}

// Name names the VMM.
func (Driver) Name() string { return "hcs" }

// Start checks what the host needs, and boots machine. An error that wraps
// ErrUnavailable names what is missing. Start returns once the VM runs, before
// the guest has connected. The VM ends if this process dies.
//
//nolint:ireturn // The VMDriver port returns the VM port.
func (d Driver) Start(ctx context.Context, machine workload.Machine) (port.VM, error) {
	err := checkHost()
	if err != nil {
		return nil, err
	}

	err = checkDisks(machine.Disks)
	if err != nil {
		return nil, err
	}

	made, err := d.boot(ctx, machine)
	if err != nil {
		return nil, err // Not made, which would be a port.VM that isn't nil.
	}

	return made, nil
}

// boot is Start on a host that passed its check.
func (d Driver) boot(ctx context.Context, machine workload.Machine) (*machineVM, error) {
	made := new(machineVM)
	made.name = "afakt-" + rand.Text()
	made.done, made.exited = make(chan struct{}), make(chan workload.VMExit, 1)

	var err error

	made.disks, err = makeDisks(ctx, d.Dir, machine.Disks)
	if err != nil {
		return nil, err
	}

	machine.Disks = made.disks

	machine, err = absolute(machine)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("find the VM's files: %w", err), made.release())
	}

	err = made.start(ctx, machine, d)
	if err != nil {
		// Closing the handle ends a VM that was created.
		return nil, errors.Join(err, made.release())
	}

	go made.watch()

	return made, nil
}

// consoleWriter is where the guest's console goes, and what to close with the VM.
func (d Driver) consoleWriter() (io.Writer, io.Closer, error) {
	if d.Console != nil {
		return d.Console, nil, nil
	}

	file, err := os.OpenFile(
		filepath.Join(d.Dir, consoleName), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, privateFile,
	)
	if err != nil {
		return nil, nil, fmt.Errorf("open the console's file: %w", err)
	}

	return files.Limit(file, consoleLimit), file, nil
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
func (vm *machineVM) Exited() <-chan workload.VMExit { return vm.exited }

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
	ctx context.Context, machine workload.Machine, driver Driver,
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

	console, log, err := driver.consoleWriter()
	if err != nil {
		return err
	}

	vm.log = log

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

func (vm *machineVM) grant(machine workload.Machine) error {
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

	for _, end := range []io.Closer{vm.guest, vm.console, vm.log} {
		if end != nil {
			_ = end.Close() // Its owner may have closed it.
		}
	}

	failed := make([]error, 0, len(vm.files))
	for _, file := range vm.files {
		failed = append(failed, unlessGone(access(revokeAccess, vm.name, file)))
	}

	// After the revoke: a linked disk shares its access list with its source.
	failed = append(failed, removeDisks(vm.disks))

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
