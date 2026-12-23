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
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vz"
	"go.tbhb.dev/afakt/internal/domain/port"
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
	probePeriod = 500 * time.Millisecond
)

var errVMFailed = errors.New("the VM failed")

// machine clones the workload's disks and describes the VM to boot.
func (plan boot) machine() (workload.Machine, error) {
	var none workload.Machine

	if plan.Spec.Egress == workload.EgressPolicy {
		return none, workload.ErrUnsupported
	}

	disks, diskArgs, err := plan.storage()
	if err != nil {
		return none, err
	}

	args, err := plan.firstBoot("panic=1" + diskArgs)
	if err != nil {
		return none, err
	}

	resources := plan.Spec.Resources
	if resources.VCPUs == 0 {
		resources.VCPUs = 4
	}

	if resources.MemoryBytes == 0 {
		resources.MemoryBytes = defaultMemory
	}

	return workload.Machine{
		Kernel:      filepath.Join(plan.Assets, "kernel"),
		Initrd:      filepath.Join(plan.Assets, "initrd"),
		CommandLine: args,
		VCPUs:       resources.VCPUs,
		MemoryBytes: resources.MemoryBytes,
		Disks:       disks,
		GuestPort:   controlPort,
	}, nil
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

	var attached attachment

	if plan.Client != nil {
		// The command may be gone, so the supervisor deletes the folder of a
		// --rm workload, and of one whose main process never started.
		var discard atomic.Bool

		discard.Store(plan.Client.Remove)

		if dir, err := os.Getwd(); err == nil {
			log, socket := plan.Log, plan.Socket // The boot replaces plan.

			// This runs after the socket is closed.
			defer func() {
				if discard.Load() {
					_ = removeLocal(dir, log, socket)
				}
			}()
		}

		// The first file after the owner lock.
		attached = attach(os.NewFile(4, "life"), func() {
			discard.Store(true)
			stopping.request(true, nil)
		}, func() {
			if plan.Client.Remove {
				stopping.request(true, nil)
			}
		})
	}

	ready := make(chan struct{})
	var session rpc.Session
	var fence *authority
	if plan.Managed {
		fence, err = newAuthority(plan.Spec.Labels["afakt.workload"])
		if err != nil {
			return err
		}
	}
	closeSocket, err := plan.listen(func(conn net.Conn, opcode byte) {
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

	if err != nil {
		return err
	}
	defer closeSocket()

	ended := make(chan error, 1)
	go func() { ended <- plan.run(stopping, &session, ready, attached) }()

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
func (plan *boot) run(
	stopping *halt, session *rpc.Session, ready chan<- struct{}, attached attachment,
) error {
	ctx := stopping.stopped

	var err error

	*plan, err = plan.stageImages()
	if err != nil {
		return err
	}

	spec, err := plan.machine()
	if err != nil {
		return errors.Join(err)
	}

	var driver vz.Driver

	vm, err := driver.Start(ctx, spec)
	if err != nil {
		return errors.Join(err)
	}
	defer func() { _ = vm.Destroy(context.WithoutCancel(ctx)) }()

	sockets := vm.Guest()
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

	go func() { _ = session.Serve(refuse) }()

	err = plan.prepare(*session, attached)
	if err != nil {
		return errors.Join(err)
	}

	if ctx.Err() != nil {
		return errors.Join(ctx.Err())
	}

	close(ready)

	return supervise(vm, *session, stopping)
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

func supervise(vm port.VM, session rpc.Session, stopping *halt) error {
	select {
	case <-stopping.stopped.Done():
	case <-session.CloseChan():
		stopping.force()
	}

	saved := stopping.forced.Err() == nil && save(session, stopping.forced)

	// A guest that saved gets a moment to power off.
	wait := time.Duration(0)
	if saved {
		wait = powerLimit
	}

	exit, ended := awaitEnd(vm.Exited(), wait, stopping.forced)
	if !ended {
		fmt.Fprintln(os.Stderr, "forcing vz stop")
	}

	// The hypervisor doesn't wait on the guest.
	err := vm.Destroy(context.WithoutCancel(stopping.forced))
	if !ended {
		exit, _ = awaitEnd(vm.Exited(), 0, stopping.forced)
	}

	if exit.Reason == workload.VMFailed {
		err = errors.Join(errVMFailed, err)
	}

	stopping.settle(saved)

	return errors.Join(err)
}

// awaitEnd waits for the VM to end by itself. A forced stop ends the wait.
func awaitEnd(
	exited <-chan workload.VMExit, limit time.Duration, forced context.Context,
) (workload.VMExit, bool) {
	// An end that's already there counts, even once the wait is over.
	select {
	case exit := <-exited:
		return exit, true
	default:
	}

	if limit > 0 {
		select {
		case exit := <-exited:
			return exit, true
		case <-forced.Done():
		case <-time.After(limit):
		}
	}

	var none workload.VMExit

	return none, false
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

func (plan boot) storage() ([]workload.Disk, string, error) {
	var disks []workload.Disk

	var diskArgs strings.Builder

	for _, serial := range []string{baseDisk, scratchDisk, workDisk} {
		path, err := plan.clone(serial)
		if err != nil {
			return nil, "", err
		}

		info, err := os.Stat(path)
		if err != nil {
			return nil, "", errors.Join(err)
		}

		fmt.Fprintf(&diskArgs, " afakt.%s=%d", serial, info.Size())

		disks = append(disks, workload.Disk{Name: serial, Path: path, ReadOnly: serial == baseDisk})
	}

	// The cache's own file: no VM writes to it, so workloads share it.
	disks = append(disks, workload.Disk{Name: "image", Path: plan.Image.Disk, ReadOnly: true})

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
