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

	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/guest/rpc"
)

const (
	controlPort   = 29173
	defaultMemory = 6 << 30
	bootLimit     = time.Minute
	abortLimit    = time.Second // Time for a stopped boot to unwind.
	powerLimit    = time.Second
	// A guest that answers no health check for this long is stuck.
	silenceLimit = 3 * time.Second
	// At most 7 checks wait at once, under the guest's 16 stream slots.
	probePeriod  = 500 * time.Millisecond
	statePoll     = 10 * time.Millisecond
	stateWatch    = 100 * time.Millisecond // How soon a VM that ended is seen.
	pingEvery     = 5 * time.Second        // Between checks for a silent guest.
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

	args, err = plan.firstBoot(args + diskArgs)
	if err != nil {
		return nil, err
	}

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

	// Recorded here, so a worker that dies right after the start leaves it behind.
	err := recordProcess(".", os.Getpid())
	if err != nil {
		return err
	}

	var plan boot

	//nolint:musttag // Private supervisor schema uses shared workload types.
	err = json.NewDecoder(os.Stdin).Decode(&plan)
	if err != nil {
		return errors.Join(err)
	}
	if len(plan.Key) != control.KeySize {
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
	go control.Accept(ctx, listener, plan.Key, os.Stderr, func(conn net.Conn, opcode byte) {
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

		handleRequest(conn, opcode, stream, stopping.request, fence)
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

	return supervise(machine, *session, stopping, pingEvery, os.Stderr)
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

	// A save can outlast the deadline that the command arrived under.
	_ = conn.SetWriteDeadline(time.Now().Add(answerLimit))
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

// virtualMachine is what supervision needs of a [vz.VirtualMachine].
type virtualMachine interface {
	State() vz.VirtualMachineState
	Stop() error
}

// supervise ends the VM when someone asks, when the VM has ended by itself, or
// when the guest closes its end. A silent guest only gets a line in the log.
func supervise(
	machine virtualMachine, session rpc.Session, stopping *halt,
	every time.Duration, log io.Writer,
) error {
	watching, unwatch := context.WithCancel(context.Background())
	defer unwatch()

	go watchSilence(watching, session, every, log)

	if why := awaitEnd(watching, machine, session, stopping); why != "" {
		fmt.Fprintln(log, "ending the VM:", why)
		stopping.force()
	}

	saved := stopping.forced.Err() == nil && pause(machine, session, stopping.forced)

	var err error
	if !over(machine.State()) {
		fmt.Fprintln(log, "forcing vz stop")

		err = machine.Stop() // The hypervisor doesn't wait on the guest.
	}

	stopping.settle(saved)

	return errors.Join(err)
}

func over(state vz.VirtualMachineState) bool {
	return state == vz.VirtualMachineStateStopped || state == vz.VirtualMachineStateError
}

// awaitEnd waits for a reason to end the VM. It returns "" for a request.
func awaitEnd(
	ctx context.Context, machine virtualMachine, session rpc.Session, stopping *halt,
) string {
	states := time.NewTicker(stateWatch)
	defer states.Stop()

	for ctx.Err() == nil {
		select {
		case <-stopping.stopped.Done():
			return ""
		case <-session.CloseChan():
			return "the guest closed its connection"
		case <-states.C:
			if over(machine.State()) {
				return "the VM ended by itself"
			}
		}
	}

	return ""
}

// watchSilence logs once when the guest stops answering pings, and once when it
// answers again. A ping takes none of the guest's 16 call slots.
func watchSilence(ctx context.Context, session rpc.Session, every time.Duration, log io.Writer) {
	for silent := false; ; {
		time.Sleep(every)

		_, err := session.Ping() // It gives up on its own.
		if ctx.Err() != nil || session.IsClosed() {
			return
		}

		if silent == (err != nil) {
			continue
		}

		silent = !silent
		if silent {
			fmt.Fprintln(log, "the guest doesn't answer: the workload keeps running")
		} else {
			fmt.Fprintln(log, "the guest answers again")
		}
	}
}

// pause asks the guest to sync and power off. It reports whether the guest
// confirmed the sync. A forced stop ends the wait.
func pause(machine virtualMachine, session rpc.Session, forced context.Context) bool {
	if !save(session, forced) {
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

// save asks the guest to sync. A guest that keeps answering health checks has
// [rpc.SaveLimit] to confirm it. It reports whether the guest did.
func save(session rpc.Session, forced context.Context) bool {
	acked := make(chan error, 1)
	go func() { acked <- session.Shutdown(rpc.SaveLimit) }()

	ctx, cancel := context.WithCancel(forced)
	defer cancel()

	// The log says which limit ended a save.
	select {
	case err := <-acked:
		return confirmed(err)
	case <-forced.Done():
	case <-time.After(rpc.SaveLimit):
		fmt.Fprintln(os.Stderr, "save: no confirmation within", rpc.SaveLimit)
	case <-silence(ctx, session):
		select { // The confirmation may have arrived as the guest powered off.
		case err := <-acked:
			return confirmed(err)
		default:
			fmt.Fprintln(os.Stderr, "save: the guest answered no health check for", silenceLimit)
		}
	}

	return false
}

func confirmed(err error) bool {
	if err != nil {
		fmt.Fprintln(os.Stderr, "save:", err)
	}

	return err == nil
}

// silence closes the channel it returns once the guest has answered no health
// check for [silenceLimit]. Checks overlap, so one slow answer doesn't count.
func silence(ctx context.Context, session rpc.Session) <-chan struct{} {
	silent, answered := make(chan struct{}), make(chan struct{}, 1)

	go func() {
		limit := time.NewTimer(silenceLimit) // Each answer restarts it.
		probes := time.NewTicker(probePeriod)

		defer probes.Stop()

		go probe(session, answered)

		for {
			select {
			case <-answered:
				limit.Reset(silenceLimit)
			case <-probes.C:
				go probe(session, answered)
			case <-limit.C:
				close(silent)

				return
			case <-ctx.Done():
				return
			}
		}
	}()

	return silent
}

// probe reports an answer to one health check. A refused check is an answer.
func probe(session rpc.Session, answered chan<- struct{}) {
	var empty rpc.Request

	conn, err := session.Call("Health", empty, time.Second)
	if err != nil {
		return
	}

	defer func() { _ = conn.Close() }()

	// An answer may take longer than the call's own 1 second deadline.
	_ = conn.SetReadDeadline(time.Now().Add(silenceLimit))

	_, err = rpc.Read(conn)
	if err == nil || errors.Is(err, io.EOF) {
		select {
		case answered <- struct{}{}:
		default:
		}
	}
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

func handleRequest(
	conn net.Conn, opcode byte, session rpc.Session, stop stopFunc, fence *authority,
) {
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
