// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

package vmprovider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Code-Hex/vz/v4"
	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/guest/rpc"
)

const (
	controlPort   = 29173
	defaultMemory = 6 << 30
	bootLimit     = time.Minute
	abortLimit    = time.Second // Time for a stopped boot to unwind.
	saveLimit     = 1500 * time.Millisecond
	powerLimit    = time.Second
)

func (plan boot) machine() (*vz.VirtualMachine, error) {
	args := "console=hvc0 panic=1"

	if plan.Spec.Egress == workload.EgressPolicy {
		return nil, workload.ErrUnsupported
	}

	disks, diskArgs, err := plan.storage()
	if err != nil {
		return nil, err
	}

	args += diskArgs

	loader, err := vz.NewLinuxBootLoader(
		filepath.Join(plan.Assets, "kernel"),
		vz.WithInitrd(filepath.Join(plan.Assets, "initrd")),
		vz.WithCommandLine(args),
	)
	if err != nil {
		return nil, errors.Join(err)
	}

	config, err := plan.configuration(loader)
	if err != nil {
		return nil, err
	}

	err = plan.attachDevices(config)
	if err != nil {
		return nil, err
	}

	config.SetStorageDevicesVirtualMachineConfiguration(disks)

	_, err = config.Validate()
	if err != nil {
		return nil, errors.Join(err)
	}

	machine, err := vz.NewVirtualMachine(config)

	return machine, errors.Join(err)
}

// Serve runs in a private workload directory. The worker can disconnect without
// losing the guest's yamux session or its running container.
func Serve() error {
	stopping := newHalt()

	// A polite signal is a forced stop, so boot children don't outlive us.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM)

	go func() { <-signals; stopping.request(true, nil) }()

	var plan boot

	//nolint:musttag // Private supervisor schema uses shared workload types.
	err := json.NewDecoder(os.Stdin).Decode(&plan)
	if err != nil {
		return errors.Join(err)
	}
	if len(plan.Key) != keySize {
		return os.ErrInvalid
	}

	defer func() { _ = os.RemoveAll(bootDir) }()
	ctx, cancel := context.WithCancel(context.Background())
	listener, err := new(net.ListenConfig).Listen(ctx, "unix", "control")
	if err != nil {
		cancel()
		return errors.Join(err)
	}
	defer func() { cancel(); _ = listener.Close() }()

	ready := make(chan struct{})
	var run running
	var fence *authority
	if plan.Managed {
		fence, err = newAuthority(plan.Spec.Labels["afakt.workload"])
		if err != nil {
			cancel()
			return err
		}
	}
	go acceptControl(ctx, listener, plan.Key, os.Stderr, func(conn net.Conn, opcode byte) {
		var session rpc.Session

		// Only guest streams wait for boot. A stop is served at any step.
		if opcode == 'R' {
			select {
			case <-ready:
				session = run.session
			case <-stopping.stopped.Done():
				return
			}
		}

		control(conn, opcode, session, stopping.request, fence)
	})

	booted := make(chan error, 1)
	go func() { booted <- plan.boot(stopping.stopped, &run) }()

	select {
	case err = <-booted:
	case <-stopping.stopped.Done():
		// Some steps can't be cancelled. Exiting ends the VM whichever is running.
		select {
		case <-booted:
		case <-time.After(abortLimit):
			stopping.settle(true)

			return nil
		}
	}

	if stopping.stopped.Err() != nil {
		run.close()
		stopping.settle(true) // No user code has run, so there's nothing to save.

		return nil
	}

	if err != nil {
		run.close()
		return err
	}

	defer run.close()
	close(ready)

	return supervise(run.machine, run.session, stopping)
}

// stopFunc stops the guest. kill skips the guest's sync. Otherwise it writes
// the result of the sync to conn before it returns.
type stopFunc func(kill bool, conn net.Conn)

// halt is the supervisor's stop state. A kill overrides a shutdown in progress.
type halt struct {
	stopped, forced context.Context //nolint:containedctx // Signals one process's stop.
	stop, force     context.CancelFunc
	settled         chan struct{}
	saved           bool
	replies         sync.WaitGroup
}

func newHalt() *halt {
	h := &halt{settled: make(chan struct{})}
	h.stopped, h.stop = context.WithCancel(context.Background())
	h.forced, h.force = context.WithCancel(context.Background())

	return h
}

func (h *halt) request(kill bool, conn net.Conn) {
	if kill {
		h.force()
		h.stop()

		return
	}

	h.replies.Add(1)
	defer h.replies.Done()

	h.stop()
	<-h.settled

	result := byte('u')
	if h.saved {
		result = savedResult
	}

	_, _ = conn.Write([]byte{result})
}

// settle records whether the guest saved its disks and sends the replies.
func (h *halt) settle(saved bool) {
	h.saved = saved
	close(h.settled)
	h.replies.Wait()
}

// running holds what boot created.
type running struct {
	machine *vz.VirtualMachine
	sockets io.Closer
	conn    io.Closer
	session rpc.Session
}

func (run *running) close() {
	if run.session.Session != nil {
		_ = run.session.Close()
	}

	if run.sockets != nil {
		_ = run.sockets.Close()
	}

	if run.machine != nil && run.machine.CanStop() {
		_ = run.machine.Stop()
	}
}

func (plan *boot) boot(ctx context.Context, run *running) error {
	err := plan.stageImages(ctx, imagesScript)
	if err != nil {
		return err
	}

	machine, err := plan.machine()
	if err != nil {
		return errors.Join(err)
	}

	if ctx.Err() != nil {
		return errors.Join(ctx.Err())
	}

	err = machine.Start()
	if err != nil {
		return errors.Join(err)
	}

	run.machine = machine

	sockets, err := machine.SocketDevices()[0].Listen(controlPort)
	if err != nil {
		return errors.Join(err)
	}

	run.sockets = sockets
	defer context.AfterFunc(ctx, func() { _ = sockets.Close() })()

	conn, err := acceptGuest(sockets, bootLimit)
	if err != nil {
		return errors.Join(err)
	}

	run.conn = conn

	run.session, err = rpc.New(conn, false)
	if err != nil {
		return errors.Join(err)
	}

	go func() { _ = run.session.Serve(plan.incoming) }()

	return plan.prepare(run.session)
}

// acceptGuest closes the boot port before handing over its one connection,
// so later guest dials never reach the supervisor.
func acceptGuest(listener net.Listener, limit time.Duration) (net.Conn, error) {
	closeListener := sync.OnceFunc(func() { _ = listener.Close() })
	timer := time.AfterFunc(limit, closeListener)
	conn, err := listener.Accept()
	timer.Stop()
	closeListener()

	return conn, errors.Join(err)
}

func supervise(machine *vz.VirtualMachine, session rpc.Session, stopping *halt) error {
	select {
	case <-stopping.stopped.Done():
	case <-session.CloseChan():
		stopping.force()
	}

	saved := stopping.forced.Err() == nil && pause(machine, session, stopping.forced)

	var err error
	if machine.State() != vz.VirtualMachineStateStopped {
		fmt.Fprintln(os.Stderr, "forcing vz stop")

		err = machine.Stop() // The hypervisor doesn't wait on the guest.
	}

	stopping.settle(saved)

	return errors.Join(err)
}

// pause asks the guest to sync and power off. It reports whether the guest
// confirmed the sync. A forced stop ends the wait.
func pause(machine *vz.VirtualMachine, session rpc.Session, forced context.Context) bool {
	states := make(chan vz.VirtualMachineState, 1)

	unsubscribe, err := machine.StateChangedNotify(states)
	if err == nil {
		defer unsubscribe()
	}

	acked := make(chan error, 1)
	go func() { acked <- session.Shutdown(func() {}) }()

	select {
	case err = <-acked:
		if err != nil {
			return false
		}
	case <-forced.Done():
		return false
	case <-time.After(saveLimit):
		return false
	}

	timeout := time.After(powerLimit)

	for machine.State() != vz.VirtualMachineStateStopped {
		select {
		case <-states:
		case <-forced.Done():
			return true
		case <-timeout:
			return true
		}
	}

	return true
}

func (plan boot) storage() ([]vz.StorageDeviceConfiguration, string, error) {
	var disks []vz.StorageDeviceConfiguration

	var diskArgs strings.Builder

	for _, serial := range []string{baseDisk, "scratch", workDisk} {
		path, err := plan.clone(serial)
		if err != nil {
			return nil, "", err
		}

		info, err := os.Stat(path)
		if err != nil {
			return nil, "", errors.Join(err)
		}

		fmt.Fprintf(&diskArgs, " afakt.%s=%d", serial, info.Size())

		a, err := vz.NewDiskImageStorageDeviceAttachment(path, serial == baseDisk)
		if err != nil {
			return nil, "", errors.Join(err)
		}

		disk, err := vz.NewVirtioBlockDeviceConfiguration(a)
		if err != nil {
			return nil, "", errors.Join(err)
		}

		err = disk.SetBlockDeviceIdentifier("afakt-" + serial)
		if err != nil {
			return nil, "", errors.Join(err)
		}

		disks = append(disks, disk)
	}

	return disks, diskArgs.String(), nil
}

func (plan boot) template(serial string) (string, error) {
	name := serial
	if serial == workDisk {
		name = "workspace.ext4"

		w := plan.Spec.Workspace
		if w != nil {
			name = filepath.Join("workspaces", w.ArtifactDigest+".ext4")
			if filepath.Base(w.ArtifactDigest) != w.ArtifactDigest {
				return "", os.ErrInvalid
			}
		}
	}

	return name, nil
}

func control(conn net.Conn, opcode byte, session rpc.Session, stop stopFunc, fence *authority) {
	switch opcode {
	case 'F':
		if fence != nil {
			fence.command(conn, stop)
		}
	case 'K', 'S':
		if fence != nil {
			return
		}

		// Accept first: stopping can end this process.
		_, _ = conn.Write([]byte{opcode})
		stop(opcode == 'K', conn)
	case 'R':
		remote, err := session.Open()
		if err == nil {
			rpc.Bridge(conn, remote)
		}
	}
}

func (plan boot) configuration(
	loader *vz.LinuxBootLoader,
) (*vz.VirtualMachineConfiguration, error) {
	resources := plan.Spec.Resources
	if resources.VCPUs == 0 {
		resources.VCPUs = 4
	}

	if resources.MemoryBytes == 0 {
		resources.MemoryBytes = defaultMemory
	}

	if resources.VCPUs < 1 || resources.MemoryBytes < 1 {
		return nil, os.ErrInvalid
	}

	config, err := vz.NewVirtualMachineConfiguration(
		loader,
		uint(resources.VCPUs),
		uint64(resources.MemoryBytes),
	)
	if err != nil {
		return nil, errors.Join(err)
	}

	return config, nil
}

func (plan boot) clone(serial string) (string, error) {
	name, err := plan.template(serial)
	if err != nil {
		return "", err
	}

	path := filepath.Join(plan.Assets, name)
	if serial != baseDisk {
		err := unix.Clonefile(path, serial, 0)
		if err != nil {
			return "", fmt.Errorf("clone %s: %w", serial, err)
		}

		path = serial
	}

	return path, nil
}

func (plan boot) attachDevices(config *vz.VirtualMachineConfiguration) error {
	sock, err := vz.NewVirtioSocketDeviceConfiguration()
	if err != nil {
		return errors.Join(err)
	}

	entropy, err := vz.NewVirtioEntropyDeviceConfiguration()
	if err != nil {
		return errors.Join(err)
	}

	config.SetSocketDevicesVirtualMachineConfiguration([]vz.SocketDeviceConfiguration{sock})
	config.SetEntropyDevicesVirtualMachineConfiguration(
		[]*vz.VirtioEntropyDeviceConfiguration{entropy},
	)

	return nil
}

// authority orders adoption and termination at the VM, even across workers.
type authority struct {
	mu       sync.Mutex
	owner    workload.Owner
	adopted  bool
	stopping bool
	record   string // Where the worker's fallback reads the owner.
}

// newAuthority starts with the owner that launched this supervisor, so that
// owner can stop a boot it hasn't adopted yet.
func newAuthority(workloadID string) (*authority, error) {
	owner, err := readFence(fenceRecord)
	if err != nil || owner.WorkloadID != workloadID {
		return nil, errors.Join(os.ErrInvalid, err)
	}

	return &authority{owner: owner, record: fenceRecord}, nil
}

func (f *authority) command(conn net.Conn, stop stopFunc) {
	var (
		opcode [1]byte
		owner  workload.Owner
	)

	_ = conn.SetDeadline(time.Now().Add(stopLimit))

	_, err := io.ReadFull(conn, opcode[:])
	if err != nil {
		return
	}

	if json.NewDecoder(conn).Decode(&owner) != nil || owner.WorkloadID == "" ||
		owner.Generation == 0 {
		return
	}

	if f.apply(conn, opcode, owner) {
		stop(opcode[0] == 'K', conn)
	}
}

// apply accepts or refuses a command. It reports whether to stop the guest.
func (f *authority) apply(conn net.Conn, opcode [1]byte, owner workload.Owner) bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	// A kill may still follow a shutdown that's waiting on the guest.
	if (f.stopping && opcode[0] != 'K') || owner.WorkloadID != f.owner.WorkloadID {
		return false
	}

	switch opcode[0] {
	case 'B':
		if owner.Generation < f.owner.Generation || (f.adopted && owner == f.owner) {
			return false
		}

		if f.record != "" && writeFence(f.record, owner) != nil {
			return false
		}

		f.owner, f.adopted = owner, true
	case 'S', 'K':
		if f.owner != owner {
			return false
		}

		f.stopping = true
	default:
		return false
	}

	_, _ = conn.Write(opcode[:])

	return f.stopping
}
