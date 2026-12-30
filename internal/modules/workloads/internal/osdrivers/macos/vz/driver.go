// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin && cgo

package vz

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"reflect"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Code-Hex/vz/v4"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
)

// Driver runs VMs in this process, which needs the virtualization entitlement.
type Driver struct {
	// Console, if set, gives the guest a console and gets what it writes there,
	// from one goroutine, until Destroy returns. It must not fail. The guest's init
	// then has a terminal on its standard input, so a step there that asks a
	// question waits for good.
	Console io.Writer
}

// ErrUnavailable reports what a host lacks to run a VM.
var ErrUnavailable = errors.New("vz is unavailable")

// consoleDrain is how long the console's last output may take once the VM is off.
const consoleDrain = 100 * time.Millisecond

type machineVM struct {
	machine   *vz.VirtualMachine
	guest     net.Listener
	destroyed atomic.Bool
	ended     chan struct{}
	exited    chan workloads.VMExit
	silence   func() // ends the console, once the VM is off
	destroy   func() error
}

// Name names the VMM.
func (Driver) Name() string { return "vz" }

// CheckHost returns nil if Virtualization.framework can run VMs on this Mac.
// Otherwise its error wraps ErrUnavailable.
//
//coverage:ignore The answer depends on the Mac's hardware.
func (Driver) CheckHost(context.Context) error {
	if !vz.IsSupported() {
		return fmt.Errorf("%w: this Mac doesn't support virtualization", ErrUnavailable)
	}

	return nil
}

// Start boots machine. It returns once the VM runs, before the guest has
// connected.
//
//nolint:ireturn // Start has to match hypervisor.Driver, also on macOS.
//coverage:ignore Only a real hypervisor runs a VM.
func (d Driver) Start(
	ctx context.Context, spec workloads.Machine,
) (_ hypervisor.VM, failure error) {
	config, err := configuration(spec)
	if err != nil {
		return nil, err
	}

	silence, err := console(config, d.Console)
	if err != nil {
		return nil, err
	}
	// Once the machine runs, watch ends the console.
	defer func() {
		if failure != nil {
			silence()
		}
	}()

	machine, err := vz.NewVirtualMachine(config)
	if err != nil {
		return nil, errors.Join(err)
	}

	states := make(chan vz.VirtualMachineState, 1)

	forget, err := machine.StateChangedNotify(states)
	if err != nil {
		return nil, errors.Join(err)
	}

	if ctx.Err() != nil {
		forget()

		return nil, errors.Join(ctx.Err())
	}

	err = machine.Start()
	if err != nil {
		forget()

		return nil, errors.Join(err)
	}

	started := &machineVM{
		machine: machine, guest: nil, destroyed: atomic.Bool{}, ended: make(chan struct{}),
		exited: make(chan workloads.VMExit, 1), silence: silence, destroy: nil,
	}
	started.destroy = sync.OnceValue(started.stop)

	listener, err := machine.SocketDevices()[0].Listen(spec.GuestPort)
	if err == nil {
		started.guest = guestListener{listener}
	}

	go started.watch(states, forget)

	if err != nil {
		return nil, errors.Join(err, started.destroy())
	}

	return started, nil
}

// Guest is where the guest connects.
func (v *machineVM) Guest() net.Listener { return v.guest }

// Exited delivers one value once the VM has ended.
func (v *machineVM) Exited() <-chan workloads.VMExit { return v.exited }

// Destroy stops the VM without asking the guest.
func (v *machineVM) Destroy(ctx context.Context) error {
	done := make(chan error, 1)

	go func() { done <- v.destroy() }()

	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return errors.Join(ctx.Err())
	}
}

// stop forces the VM off and returns once watch has reported its end.
func (v *machineVM) stop() error {
	if v.guest != nil {
		_ = v.guest.Close()
	}

	var err error
	if v.machine.CanStop() {
		v.destroyed.Store(true)
		err = v.machine.Stop()
	}

	select {
	case <-v.ended: // It ended by itself, or before the stop reached it.
		return nil
	default:
	}

	if err == nil {
		<-v.ended
	}

	return errors.Join(err)
}

// watch sends the one exit. It reads the state after each notification,
// because the framework discards one that the channel has no room for.
//
//coverage:ignore Only a real hypervisor runs a VM.
func (v *machineVM) watch(states <-chan vz.VirtualMachineState, forget func()) {
	defer forget()

	state := v.machine.State()
	for state != vz.VirtualMachineStateStopped && state != vz.VirtualMachineStateError {
		<-states

		state = v.machine.State()
	}

	if v.guest != nil {
		_ = v.guest.Close()
	}

	exit := workloads.VMExit{Status: 0, Reason: workloads.VMStopped}

	switch {
	case state == vz.VirtualMachineStateError:
		exit = workloads.VMExit{Status: -1, Reason: workloads.VMFailed}
	case v.destroyed.Load():
		exit.Reason = workloads.VMDestroyed
	}

	v.exited <- exit

	v.silence()

	close(v.ended)
}

// guestListener keeps VZ's accepted connection and exposes descriptor handover.
type guestListener struct{ net.Listener }

func (l guestListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, fmt.Errorf("accept the guest's VZ connection: %w", err)
	}

	return guestSocket{conn}, nil
}

type guestSocket struct{ net.Conn }

func (s guestSocket) File() (*os.File, error) { return GuestFile(s.Conn) }

// GuestFile duplicates the accepted socket from VZ's Go connection. VZ already
// duplicated the framework's native descriptor before constructing this conn.
func GuestFile(conn net.Conn) (*os.File, error) {
	socket, ok := conn.(*vz.VirtioSocketConnection)
	if !ok || socket == nil {
		return nil, fmt.Errorf("export the guest's VZ socket: %w", os.ErrInvalid)
	}

	raw := reflect.ValueOf(socket).Elem().FieldByName("rawConn")
	if !raw.IsValid() || raw.Type() != reflect.TypeFor[net.Conn]() {
		return nil, fmt.Errorf(
			"VZ no longer exposes the accepted socket in rawConn: %w",
			os.ErrInvalid,
		)
	}

	read := reflect.NewAt(raw.Type(), raw.Addr().UnsafePointer()).Elem()
	underlying, ok := read.Interface().(interface{ File() (*os.File, error) })
	if !ok {
		return nil, fmt.Errorf("duplicate the VZ socket in rawConn: %w", os.ErrInvalid)
	}

	defer runtime.KeepAlive(socket)

	return underlying.File()
}
