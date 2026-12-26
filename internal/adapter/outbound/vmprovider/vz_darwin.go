// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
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
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/guestconn"
)

const (
	controlPort   = 29173
	defaultMemory = 6 << 30
	abortLimit    = time.Second // Time for a stopped boot to unwind.
	clientLifeFD  = 4           // The first file after the owner lock.
	// bootGrace is how long a stopped boot has to finish once user code may run,
	// so that there's a guest to save. The save fits behind it in resultLimit.
	bootGrace  = 2 * time.Second
	powerLimit = time.Second
	pingEvery  = 5 * time.Second       // Between checks for a silent guest.
	hangupPoll = 50 * time.Millisecond // Between checks for a client that's gone.
)

// session is a guest that the supervisor watches and ends.
type session interface {
	control.Backend

	// Ended is closed once the connection to the guest is over.
	Ended() <-chan struct{}
	// Err is why, once Ended is closed.
	Err() error
	// Save has the guest end everything and save its disks.
	Save(ctx context.Context) error
	// Watch logs when the guest stops answering, and when it answers again.
	Watch(ctx context.Context, every time.Duration, log io.Writer)
}

// machine clones the workload's disks and describes the VM to boot.
func (plan boot) machine() (workload.Machine, error) {
	var none workload.Machine

	if plan.Spec.Egress == workload.EgressPolicy || plan.Spec.Resources.Docker {
		return none, workload.ErrUnsupported
	}

	disks, diskArgs, err := plan.storage(scratchSize, workspaceSize)
	if err != nil {
		return none, err
	}

	resources := plan.Spec.Resources

	args, err := plan.firstBoot("panic=1"+diskArgs+packArgument(resources), workDisk)
	if err != nil {
		return none, err
	}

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
// losing the guest's session or its running container. The error of an end
// that nobody asked for has [errEnded] and the reason, for [endReason] to find.
//
//coverage:ignore Only a supervisor process runs Serve.
func Serve(connect Connect, driver func(dir string) port.VMDriver) error {
	stopping := newHalt()

	// A polite signal is a forced stop, so boot children don't outlive us.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM)

	go func() { <-signals; stopping.request(true, nil) }()

	err := serve(stopping, connect, driver)
	if err == nil || errors.Is(err, errEnded) || stopping.stopped.Err() != nil {
		return err
	}

	var exit workload.VMExit

	return unasked(err, exit)
}

//coverage:ignore The supervisor process reads stdin and inherits the client pipe.
func serve(stopping *halt, connect Connect, driver func(dir string) port.VMDriver) error {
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

	defer removeBoot(".")

	var attached attachment

	if plan.Client != nil {
		var discard *atomic.Bool

		attached, discard = attachClient(os.NewFile(clientLifeFD, "life"), *plan.Client, stopping)

		// The command may be gone, so the supervisor deletes the folder of a
		// --rm workload, and of one whose main process never started.
		dir, dirErr := os.Getwd()
		if dirErr == nil {
			defer discardLocal(discard, dir, plan.Log, plan.Socket)
		}
	}

	room := newReception()

	var fence *authority

	if plan.Managed {
		fence, err = newAuthority(plan.Spec.Labels["afakt.workload"])
		if err != nil {
			return err
		}
	}

	closeSocket, err := plan.listen(func(conn net.Conn, opcode byte) {
		// Only commands wait for boot. A stop is served at any step.
		if opcode == control.CommandOp {
			room.serve(stopping.stopped, conn)
		} else {
			handleRequest(conn, opcode, stopping.request, fence)
		}
	})
	if err != nil {
		return err
	}
	defer closeSocket()

	finish := plan.finish(room, attached, stopping)

	return stopping.see(room, func(ctx context.Context) error {
		return plan.run(ctx, room, attached, connect, driver, finish)
	})
}

// discardLocal runs after the socket is closed.
//
//coverage:ignore Only a supervisor process cleans up an abandoned run.
func discardLocal(discard *atomic.Bool, dir, log, socket string) {
	if !discard.Load() {
		return
	}

	err := removeLocal(dir, log, socket)
	if err != nil {
		slog.Error("workload files not deleted", "folder", dir, "reason", err)
	}
}

// reception is where a supervisor's clients get to the guest.
type reception struct {
	ready    chan struct{} // Closes once router is there.
	router   *control.Router
	signedIn atomic.Bool // From here on, user code may run.
}

func newReception() *reception {
	room := new(reception)
	room.ready = make(chan struct{})

	return room
}

// serve runs a client's one command, once the guest is ready. It ends as soon as
// the client is gone, wherever it waits.
func (r *reception) serve(stopped context.Context, conn net.Conn) {
	ctx, cancel := context.WithCancel(context.WithoutCancel(stopped))
	defer cancel()

	go watchHangup(ctx, conn, cancel)

	select {
	case <-r.ready:
		r.router.Serve(ctx, conn)
	case <-stopped.Done():
	case <-ctx.Done():
	}
}

// see runs a boot and its workload to their end. A stop cancels a boot. Once user
// code may run, the boot first gets a moment to finish, because only a guest that's
// ready can save, and without a save the stop counts as unsaved.
func (h *halt) see(room *reception, run func(context.Context) error) error {
	ctx, cancel := context.WithCancel(h.forced)
	defer cancel()

	ended := make(chan error, 1)
	go func() { ended <- run(ctx) }()

	var err error

	select {
	case err = <-ended:
	case <-h.stopped.Done():
		h.waitForGuest(room, ended)
		cancel() // It has no effect on a guest that's ready.

		// Some boot steps can't be canceled. Exiting ends the VM whichever is running.
		select {
		case <-room.ready:
			return <-ended
		case err = <-ended:
		case <-time.After(abortLimit):
		}
	}

	select {
	case <-room.ready:
		return err
	default:
	}

	if h.stopped.Err() == nil {
		return err
	}

	h.settle(!room.signedIn.Load())

	return nil
}

func (h *halt) waitForGuest(room *reception, ended chan error) {
	if !room.signedIn.Load() {
		return
	}

	select {
	case <-room.ready:
	case err := <-ended:
		ended <- err // For the caller's select.
	case <-h.forced.Done():
	case <-time.After(bootGrace):
	}
}

// finishGuest runs the signed-in guest under its own lifetime. bootErr still
// reports whether the boot was canceled before the room opened.
type finishGuest func(machine port.VM, guest session, exit mainExit, bootErr func() error) error

// run boots the guest and keeps the VM until the guest's work ends.
//
//coverage:ignore Only a real hypervisor runs a VM.
func (plan boot) run(
	ctx context.Context,
	room *reception,
	attached attachment,
	connect Connect,
	driver func(dir string) port.VMDriver,
	finish finishGuest,
) error {
	plan, err := plan.stageImages()
	if err != nil {
		return err
	}

	spec, err := plan.machine()
	if err != nil {
		return errors.Join(err)
	}

	defer discardSigned()

	host, err := sign(&spec)
	if err != nil {
		return err
	}

	machine, err := driver(bootDir).Start(ctx, spec)
	if err != nil {
		return errors.Join(err)
	}
	defer func() { _ = machine.Destroy(context.WithoutCancel(ctx)) }()

	return plan.runGuest(ctx, machine, host, room, attached, connect, finish)
}

//coverage:ignore Only a real hypervisor runs a VM.
func (plan boot) runGuest(
	ctx context.Context, machine port.VM, host *guestconn.Host,
	room *reception, attached attachment, connect Connect, finish finishGuest,
) error {
	exit, over, kept := newMainExit(), make(chan struct{}), make(chan struct{})

	go func() { defer close(kept); exit.keep(over, ".") }()

	defer func() { close(over); <-kept }() // After the guest's last report.

	create, err := containerCreate(plan.Image, plan.Spec)
	if err != nil {
		return err
	}

	var config supervisor.Config

	config.Host, config.Create, config.Exited = host, create, exit.report
	config.SignedIn = func() { room.signedIn.Store(true); discardSigned() }

	if plan.Client != nil {
		config.OnAttach = attached.start
	}

	end, err := plan.connect(connect, &config)
	if err != nil {
		return err
	}
	defer end() // After the guest's session, and before the VM is destroyed.

	guest, err := supervisor.Start(ctx, machine.Guest(), config)
	if err != nil {
		ended, _ := awaitEnd(ctx, machine.Exited(), powerLimit)
		if ended.Reason != workload.VMFailed {
			// A guest powers itself off after its session, so that's no reason.
			ended.Reason = ""
		}

		return unasked(err, ended)
	}
	defer guest.Close()

	return finish(machine, guest, exit, ctx.Err)
}

func (plan boot) finish(room *reception, attached attachment, stopping *halt) finishGuest {
	hasClient := plan.Client != nil

	first := workload.Terminate
	if plan.Spec.Streams.Terminal != "" {
		first = workload.Hangup
	}

	return func(machine port.VM, guest session, exit mainExit, bootErr func() error) error {
		if hasClient {
			go attached.abandon(first, sender(guest), exit.ended)
		}

		router, err := control.NewRouter(guest, slog.Default())
		room.router = router

		if err == nil {
			err = bootErr()
		}

		if err != nil {
			return errors.Join(err)
		}

		close(room.ready)

		return supervise(machine, guest, stopping, pingEvery, os.Stderr)
	}
}

// sign gives the machine an initramfs with new certificates for this boot, and
// returns the host's end of them.
func sign(spec *workload.Machine) (*guestconn.Host, error) {
	host, credentials, err := guestconn.New()
	if err != nil {
		return nil, errors.Join(err)
	}

	// An offline workload has no folder yet. A crash can have left the file.
	target := filepath.Join(bootDir, signedInitrd)

	err = errors.Join(os.MkdirAll(bootDir, privateDir), guestconn.DiscardInitrd(target))
	if err == nil {
		err = errors.Join(credentials.WriteInitrd(spec.Initrd, target))
	}

	spec.Initrd = target

	return host, err
}

// discardSigned empties and deletes the initramfs that has the guest's key.
func discardSigned() {
	err := guestconn.DiscardInitrd(filepath.Join(bootDir, signedInitrd))
	// ast-grep-ignore: fault-handling-002 -- The key works for one sign-in only, and later cleanup tries again.
	if err != nil {
		slog.Error("the guest's key wasn't deleted", "reason", err)
	}
}

// stopFunc accepts a stop on conn, if there is one, and stops the guest. kill
// skips the guest's sync. Otherwise it writes the result of the sync to conn
// before it returns.
type stopFunc func(kill bool, conn net.Conn)

// halt is the supervisor's stop state. A kill overrides a shutdown in progress.
type halt struct {
	stopped, forced context.Context //nolint:containedctx // Signals one process's stop.
	stop, force     context.CancelFunc
	settled         chan struct{}
	saved           bool
	replies         sync.WaitGroup
	joining         sync.Mutex // Orders each new reply before or after settled.
}

func newHalt() *halt {
	h := new(halt)
	h.settled = make(chan struct{})
	h.stopped, h.stop = context.WithCancel(context.Background())
	h.forced, h.force = context.WithCancel(context.Background())

	return h
}

// request accepts before it stops, because stopping can end this process. A
// shutdown that comes after the end isn't accepted: nothing waits for its reply.
func (h *halt) request(kill bool, conn net.Conn) {
	if kill {
		if conn != nil {
			_, _ = conn.Write([]byte{'K'})
		}

		h.force()
		h.stop()

		return
	}

	if !h.join() {
		return
	}
	defer h.replies.Done()

	_, _ = conn.Write([]byte{'S'})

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

// join makes settle wait for one more reply. It reports whether it still can.
func (h *halt) join() bool {
	h.joining.Lock()
	defer h.joining.Unlock()

	select {
	case <-h.settled:
		return false
	default:
		h.replies.Add(1)

		return true
	}
}

// settle records whether the guest saved its disks and sends the replies.
func (h *halt) settle(saved bool) {
	h.joining.Lock()
	h.saved = saved
	close(h.settled)
	h.joining.Unlock()

	h.replies.Wait()
}

// supervise ends the VM when someone asks, when the VM has ended by itself, or
// when the guest closes its end. A silent guest only gets a line in the log. An
// end that nobody asked for returns [errEnded] with the reason.
func supervise(
	machine port.VM, guest session, stopping *halt,
	every time.Duration, log io.Writer,
) error {
	watching, unwatch := context.WithCancel(context.WithoutCancel(stopping.forced))
	defer unwatch()

	go guest.Watch(watching, every, log)

	exit, ended, why := awaitReason(machine.Exited(), guest, stopping)
	if why != nil {
		_, _ = fmt.Fprintln(log, "ending the VM:", why)

		stopping.force()
	}

	saved := saveGuest(stopping.forced, guest, log)

	// A guest that saved gets a moment to power off.
	if !ended {
		wait := time.Duration(0)
		if saved {
			wait = powerLimit
		}

		exit, ended = awaitEnd(stopping.forced, machine.Exited(), wait)
	}

	if !ended {
		_, _ = fmt.Fprintln(log, "forcing vz stop")
	}

	// The hypervisor doesn't wait on the guest.
	err := machine.Destroy(context.WithoutCancel(stopping.forced))
	if !ended {
		exit, _ = awaitEnd(stopping.forced, machine.Exited(), 0)
	}

	stopping.settle(saved)

	if why != nil {
		return errors.Join(unasked(why, exit), err)
	}

	if exit.Reason == workload.VMFailed {
		err = errors.Join(errVMFailed, err)
	}

	return errors.Join(err)
}

func saveGuest(ctx context.Context, guest session, log io.Writer) bool {
	if ctx.Err() != nil {
		return false
	}

	err := guest.Save(ctx)
	// The log says why a save failed, unless a kill ended it.
	if err != nil && !errors.Is(err, context.Canceled) {
		_, _ = fmt.Fprintln(log, "save:", err)
	}

	return err == nil
}

// awaitReason waits for a reason to end the VM. It returns nil for a request,
// and keeps the VM's exit value if the VM ended by itself.
func awaitReason(
	exited <-chan workload.VMExit, guest session, stopping *halt,
) (workload.VMExit, bool, error) {
	var none workload.VMExit

	select {
	case <-stopping.stopped.Done():
		return none, false, nil
	case <-guest.Ended():
		return none, false, errors.Join(guest.Err())
	case exit := <-exited:
		return exit, true, errVMEnded
	}
}

// awaitEnd waits for the VM to end by itself. A forced stop ends the wait.
func awaitEnd(
	forced context.Context, exited <-chan workload.VMExit, limit time.Duration,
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

func (plan boot) storage(scratchBytes, workBytes int64) ([]workload.Disk, string, error) {
	var disks []workload.Disk

	var diskArgs strings.Builder

	for _, serial := range []string{baseDisk, scratchDisk, workDisk} {
		path, err := plan.clone(serial)
		if err != nil {
			return nil, "", err
		}

		err = plan.growCopy(serial, path, scratchBytes, workBytes)
		if err != nil {
			return nil, "", err
		}

		info, err := os.Stat(path)
		if err != nil {
			return nil, "", errors.Join(err)
		}

		fmt.Fprintf(&diskArgs, " afakt.%s=%d", serial, info.Size())

		if serial == scratchDisk {
			argument, err := scratchArgument(path)
			if err != nil {
				return nil, "", err
			}

			diskArgs.WriteString(argument)
		}

		disks = append(disks, workload.Disk{Name: serial, Path: path, ReadOnly: serial == baseDisk})
	}

	// The cache's own file: no VM writes to it, so workloads share it.
	disks = append(disks, workload.Disk{Name: "image", Path: plan.Image.Disk, ReadOnly: true})

	return disks, diskArgs.String(), nil
}

func (plan boot) growCopy(serial, path string, scratchBytes, workBytes int64) error {
	switch serial {
	case scratchDisk:
		return growDisk(path, scratchBytes)
	case workDisk:
		format, err := plan.formatsWork(path)
		if err != nil || !format {
			return err
		}

		return growDisk(path, workBytes)
	default:
		return nil
	}
}

// growDisk enlarges a sparse disk file to size bytes if it is smaller. It
// never shrinks a disk.
func growDisk(path string, size int64) error {
	info, err := os.Stat(path)
	if err != nil {
		return errors.Join(err)
	}

	if info.Size() >= size {
		return nil
	}

	return errors.Join(os.Truncate(path, size))
}

func handleRequest(conn net.Conn, opcode byte, stop stopFunc, fence *authority) {
	switch opcode {
	case 'F':
		if fence != nil {
			fence.command(conn, stop)
		}
	case 'K', 'S':
		if fence != nil {
			return
		}

		stop(opcode == 'K', conn)
	}
}

// watchHangup calls cancel once a Unix client closes its end. POLLOUT
// reports a full close as POLLHUP without consuming bytes or treating a
// half-closed writer as gone.
func watchHangup(ctx context.Context, conn net.Conn, cancel context.CancelFunc) {
	rawConn, ok := conn.(interface {
		SyscallConn() (syscall.RawConn, error)
	})
	if !ok {
		return
	}

	raw, err := rawConn.SyscallConn()
	if err != nil {
		return
	}

	ticker := time.NewTicker(hangupPoll)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if hungUp(raw) {
				cancel()

				return
			}
		}
	}
}

func hungUp(raw syscall.RawConn) bool {
	var closed bool

	err := raw.Control(func(fd uintptr) {
		//nolint:gosec // File descriptors are signed 32-bit integers on Darwin.
		fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLOUT, Revents: 0}}
		ready, pollErr := unix.Poll(fds, 0)
		closed = pollErr == nil && ready > 0 &&
			fds[0].Revents&(unix.POLLHUP|unix.POLLERR|unix.POLLNVAL) != 0
	})

	return err != nil || closed
}

func (plan boot) clone(serial string) (string, error) {
	if serial == baseDisk {
		return filepath.Join(plan.Assets, serial), nil
	}

	name := serial

	if serial == workDisk {
		var err error

		name, err = plan.workTemplate()
		if err != nil {
			return "", err
		}
	}

	err := unix.Clonefile(filepath.Join(plan.Templates, name), serial, 0)
	if err != nil {
		return "", fmt.Errorf("clone %s: %w", serial, err)
	}

	return serial, nil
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

	fence := new(authority)
	fence.owner, fence.record = owner, fenceRecord

	return fence, nil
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

// apply refuses a command, accepts an adoption, or reports that stop may accept
// a command to end the guest.
func (f *authority) apply(conn net.Conn, opcode [1]byte, owner workload.Owner) bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	// A kill may still follow a shutdown that's waiting on the guest.
	if (f.stopping && opcode[0] != 'K') || owner.WorkloadID != f.owner.WorkloadID {
		return false
	}

	switch opcode[0] {
	case 'B':
		f.adopt(conn, opcode, owner)
	case 'S', 'K':
		if f.owner != owner {
			return false
		}

		f.stopping = true

		return true
	}

	return false
}

func (f *authority) adopt(conn net.Conn, opcode [1]byte, owner workload.Owner) {
	if owner.Generation < f.owner.Generation || (f.adopted && owner == f.owner) {
		return
	}

	if f.record != "" && writeFence(f.record, owner) != nil {
		return
	}

	f.owner, f.adopted = owner, true
	_, _ = conn.Write(opcode[:])
}
