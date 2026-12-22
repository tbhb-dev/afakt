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
	statePoll     = 10 * time.Millisecond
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

	firstBoot, err := plan.firstBoot()
	if err != nil {
		return nil, err
	}

	args += diskArgs + firstBoot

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

// firstBootScript runs as PID 1 ahead of the image's own init, and formats the
// workspace disk with the image's formatter. "guest blank" passes only for a
// disk of zeros, so a disk that contains anything is left for init to mount or
// refuse. The kernel command line allows no double quote in it.
const firstBootScript = `set -eu; b=/bin/busybox
$b mount -t devtmpfs dev /dev; $b mount -t sysfs sys /sys; $b sleep 0.2
disk() { d=$($b grep -lx afakt-$1 /sys/block/*/serial); d=${d%/serial}; echo /dev/${d##*/}; }
work=$(disk work)
if /guest blank $work; then
$b mount -t erofs -o ro $(disk base) /base
LD_LIBRARY_PATH=/base/lib:/base/usr/lib /base/sbin/mkfs.ext4 -q $work
$b umount /base
fi
$b umount /sys; $b umount /dev
exec /init`

// firstBoot returns the kernel arguments that format an empty workspace disk,
// for a disk marked new. They must end the command line.
func (plan boot) firstBoot() (string, error) {
	if plan.Spec.Workspace != nil {
		return "", nil
	}

	path, err := filepath.EvalSymlinks(filepath.Join(plan.Assets, workspaceDisk))
	if err != nil {
		return "", errors.Join(err)
	}

	_, err = os.Stat(path + newMark)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}

	return ` rdinit=/bin/busybox -- sh -c "` + firstBootScript + `"`, errors.Join(err)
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
	var session rpc.Session
	var fence *authority
	if plan.Managed {
		fence, err = newAuthority(plan.Spec.Labels["afakt.workload"])
		if err != nil {
			cancel()
			return err
		}
	}
	go acceptControl(ctx, listener, plan.Key, os.Stderr, func(conn net.Conn, opcode byte) {
		var stream rpc.Session

		// Only guest streams wait for boot. A stop is served at any step.
		if opcode == 'R' {
			select {
			case <-ready:
				stream = session
			case <-stopping.stopped.Done():
				return
			}
		}

		control(conn, opcode, stream, stopping.request, fence)
	})

	ended := make(chan error, 1)
	go func() { ended <- plan.run(stopping, &session, ready) }()

	select {
	case err = <-ended:
	case <-stopping.stopped.Done():
		// Some boot steps can't be cancelled. Exiting ends the VM whichever is running.
		select {
		case err = <-ended:
		case <-ready:
			return <-ended
		case <-time.After(abortLimit):
		}
	}

	select {
	case <-ready:
		return err
	default:
	}

	if stopping.stopped.Err() == nil {
		return err
	}

	stopping.settle(true) // No user code has run, so there's nothing to save.

	return nil
}

// run boots the guest, closes ready, and supervises it until a stop.
func (plan *boot) run(stopping *halt, session *rpc.Session, ready chan<- struct{}) error {
	ctx := stopping.stopped

	var err error

	*plan, err = plan.stageImages()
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
	defer func() {
		if machine.CanStop() {
			_ = machine.Stop()
		}
	}()

	sockets, err := machine.SocketDevices()[0].Listen(controlPort)
	if err != nil {
		return errors.Join(err)
	}
	defer func() { _ = sockets.Close() }()
	defer context.AfterFunc(ctx, func() { _ = sockets.Close() })()

	conn, err := acceptGuest(sockets, bootLimit)
	if err != nil {
		return errors.Join(err)
	}

	*session, err = rpc.New(conn, false)
	if err != nil {
		return errors.Join(err)
	}

	defer func() { _ = session.Close() }()

	go func() { _ = session.Serve(plan.incoming) }()

	err = plan.prepare(*session)
	if err != nil {
		return errors.Join(err)
	}

	if ctx.Err() != nil {
		return errors.Join(ctx.Err())
	}

	close(ready)

	return supervise(machine, *session, stopping)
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
	acked := make(chan error, 1)
	go func() { acked <- session.Shutdown(func() {}) }()

	select {
	case err := <-acked:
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
		case <-time.After(statePoll):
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
	name := serial

	if serial == workDisk {
		var err error

		name, err = plan.workTemplate()
		if err != nil {
			return "", err
		}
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

func readFence(path string) (workload.Owner, error) {
	var owner workload.Owner

	data, err := os.ReadFile(path) //nolint:gosec // Private workload directory.
	if err == nil {
		err = json.Unmarshal(data, &owner)
	}

	return owner, errors.Join(err)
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
