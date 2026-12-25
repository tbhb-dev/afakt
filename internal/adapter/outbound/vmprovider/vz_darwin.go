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
	// bootGrace is how long a stopped boot has to finish once user code may run,
	// so that there's a guest to save. The save fits behind it in resultLimit.
	bootGrace  = 2 * time.Second
	powerLimit = time.Second
	// A guest that answers no health check for this long is stuck.
	silenceLimit = 3 * time.Second
	// At most 7 checks wait at once, under the guest's 16 stream slots.
	probePeriod = 500 * time.Millisecond
	pingEvery   = 5 * time.Second       // Between checks for a silent guest.
	openLimit   = 10 * time.Second      // Longest a request waits for a guest stream.
	hangupPoll  = 50 * time.Millisecond // Between checks for a client that's gone.
	maxOpens    = 16                    // Matches rpc's stream-open backlog.
)

var (
	errGuestClosed = errors.New("the guest closed its connection")
	errUnconfirmed = fmt.Errorf("no confirmation within %v", saveLimit)
	errSilent      = fmt.Errorf("the guest answered no health check for %v", silenceLimit)
)

// session is a guest that the supervisor watches and ends.
type session interface {
	// Ended is closed once the connection to the guest is over.
	Ended() <-chan struct{}
	// Err is why, once Ended is closed.
	Err() error
	// Save has the guest end everything and save its disks.
	Save(ctx context.Context) error
	// Watch logs when the guest stops answering, and when it answers again.
	Watch(ctx context.Context, every time.Duration, log io.Writer)
}

// rpcSession is the session of a guest that speaks [rpc].
type rpcSession struct{ rpc.Session }

func (s rpcSession) Ended() <-chan struct{}         { return s.CloseChan() }
func (rpcSession) Err() error                       { return errGuestClosed }
func (s rpcSession) Save(ctx context.Context) error { return save(s.Session, ctx) }

func (s rpcSession) Watch(ctx context.Context, every time.Duration, log io.Writer) {
	watchSilence(ctx, s.Session, every, log)
}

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
// losing the guest's yamux session or its running container. The error of an end
// that nobody asked for has [errEnded] and the reason, for [endReason] to find.
//
//coverage:ignore Only a supervisor process runs Serve.
func Serve() error {
	stopping := newHalt()

	err := serve(stopping)
	if err == nil || errors.Is(err, errEnded) || stopping.stopped.Err() != nil {
		return err
	}

	return unasked(err, workload.VMExit{})
}

func serve(stopping *halt) error {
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
		var discard *atomic.Bool

		// The first file after the owner lock.
		attached, discard = attachClient(os.NewFile(4, "life"), *plan.Client, stopping)

		// The command may be gone, so the supervisor deletes the folder of a
		// --rm workload, and of one whose main process never started.
		if dir, err := os.Getwd(); err == nil {
			log, socket := plan.Log, plan.Socket // The boot replaces plan.

			// This runs after the socket is closed.
			//coverage:ignore Only a supervisor process runs Serve.
			defer func() {
				if !discard.Load() {
					return
				}

				// With the command gone, only the log can say that files stayed.
				err := removeLocal(dir, log, socket)
				if err != nil {
					slog.Error("workload files not deleted", "folder", dir, "reason", err)
				}
			}()
		}
	}

	room := newReception()
	var session rpc.Session
	var fence *authority
	if plan.Managed {
		fence, err = newAuthority(plan.Spec.Labels["afakt.workload"])
		if err != nil {
			return err
		}
	}
	opens := make(chan struct{}, maxOpens)
	closeSocket, err := plan.listen(func(conn net.Conn, opcode byte) {
		var stream rpc.Session

		// Only guest streams wait for boot. A stop is served at any step.
		if opcode == 'R' {
			select {
			case <-room.ready:
				stream = session
			case <-stopping.stopped.Done():
				return
			}
		}

		handleRequest(conn, opcode, stream, stopping.request, fence, opens)
	})
	if err != nil {
		return err
	}
	defer closeSocket()

	return stopping.see(room, func(ctx context.Context) error {
		return plan.run(ctx, stopping, room, &session, attached)
	})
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
// the client is gone, wherever it waits. Only tests use it, until a supervisor has
// a router.
func (r *reception) serve(stopped context.Context, conn net.Conn) {
	ctx, cancel := context.WithCancel(context.Background())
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
		if room.signedIn.Load() {
			select {
			case <-room.ready:
			case err = <-ended:
				ended <- err // For the select below.
			case <-h.forced.Done():
			case <-time.After(bootGrace):
			}
		}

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

// run boots the guest, opens room, and supervises the guest until a stop. ctx only
// limits the boot.
//
//coverage:ignore Only a real hypervisor runs a VM.
func (plan *boot) run(
	ctx context.Context, stopping *halt, room *reception, session *rpc.Session, attached attachment,
) error {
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
		exit, _ := awaitEnd(vm.Exited(), powerLimit, ctx)

		return unasked(err, exit)
	}

	*session, err = rpc.New(conn, false)
	if err != nil {
		return errors.Join(err)
	}

	defer func() { _ = session.Close() }()

	go func() { _ = session.Serve(refuse) }()

	room.signedIn.Store(true) // The guest starts the main process from here on.

	err = plan.prepare(*session, attached)
	if err != nil {
		var exit workload.VMExit

		if session.IsClosed() {
			err = fmt.Errorf("%w: %w", errGuestClosed, err)
			exit, _ = awaitEnd(vm.Exited(), powerLimit, ctx)
		}

		return unasked(err, exit)
	}

	if ctx.Err() != nil {
		return errors.Join(ctx.Err())
	}

	close(room.ready)

	return supervise(vm, rpcSession{*session}, stopping, pingEvery, os.Stderr)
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
	h := &halt{settled: make(chan struct{})}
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

// acceptGuest closes the boot port before handing over its one connection,
// so later guest dials never reach the supervisor.
func acceptGuest(listener net.Listener, limit time.Duration) (net.Conn, error) {
	closeListener := sync.OnceFunc(func() { _ = listener.Close() })
	timer := time.AfterFunc(limit, closeListener)
	conn, err := listener.Accept()
	expired := !timer.Stop()
	closeListener()

	if err != nil && expired {
		return nil, fmt.Errorf("%w within %v", errNoGuest, limit)
	}

	return conn, errors.Join(err)
}

// supervise ends the VM when someone asks, when the VM has ended by itself, or
// when the guest closes its end. A silent guest only gets a line in the log. An
// end that nobody asked for returns [errEnded] with the reason.
func supervise(
	vm port.VM, guest session, stopping *halt,
	every time.Duration, log io.Writer,
) error {
	watching, unwatch := context.WithCancel(context.Background())
	defer unwatch()

	go guest.Watch(watching, every, log)

	why, exit, ended := awaitReason(vm.Exited(), guest, stopping)
	if why != nil {
		_, _ = fmt.Fprintln(log, "ending the VM:", why)
		stopping.force()
	}

	saved := false

	if stopping.forced.Err() == nil {
		err := guest.Save(stopping.forced)
		saved = err == nil

		// The log says why a save failed, unless a kill ended it.
		if err != nil && !errors.Is(err, context.Canceled) {
			_, _ = fmt.Fprintln(log, "save:", err)
		}
	}

	// A guest that saved gets a moment to power off.
	if !ended {
		wait := time.Duration(0)
		if saved {
			wait = powerLimit
		}

		exit, ended = awaitEnd(vm.Exited(), wait, stopping.forced)
	}

	if !ended {
		_, _ = fmt.Fprintln(log, "forcing vz stop")
	}

	// The hypervisor doesn't wait on the guest.
	err := vm.Destroy(context.WithoutCancel(stopping.forced))
	if !ended {
		exit, _ = awaitEnd(vm.Exited(), 0, stopping.forced)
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

// awaitReason waits for a reason to end the VM. It returns nil for a request,
// and keeps the VM's exit value if the VM ended by itself.
func awaitReason(
	exited <-chan workload.VMExit, guest session, stopping *halt,
) (error, workload.VMExit, bool) {
	select {
	case <-stopping.stopped.Done():
		return nil, workload.VMExit{}, false
	case <-guest.Ended():
		return guest.Err(), workload.VMExit{}, false
	case exit := <-exited:
		return errVMEnded, exit, true
	}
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
			_, _ = fmt.Fprintln(log, "the guest doesn't answer: the workload keeps running")
		} else {
			_, _ = fmt.Fprintln(log, "the guest answers again")
		}
	}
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
// [saveLimit] to confirm it. The error says which limit ended a save.
func save(session rpc.Session, forced context.Context) error {
	acked := make(chan error, 1)
	go func() { acked <- session.Shutdown(saveLimit) }()

	ctx, cancel := context.WithCancel(forced)
	defer cancel()

	select {
	case err := <-acked:
		return errors.Join(err)
	case <-forced.Done():
		return errors.Join(forced.Err())
	case <-time.After(saveLimit):
		return errUnconfirmed
	case <-silence(ctx, session):
		select { // The confirmation may have arrived as the guest powered off.
		case err := <-acked:
			return errors.Join(err)
		default:
			return errSilent
		}
	}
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

func handleRequest(
	conn net.Conn, opcode byte, session rpc.Session, stop stopFunc, fence *authority,
	opens chan struct{},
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

		stop(opcode == 'K', conn)
	case 'R':
		bridge(conn, session, opens, openLimit)
	}
}

type openResult struct {
	stream net.Conn
	err    error
}

// bridge opens a guest stream without holding conn past hangup or limit.
// A stream that opens after the client is gone is closed unused.
func bridge(conn net.Conn, session rpc.Session, opens chan struct{}, limit time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()

	go watchHangup(ctx, conn, cancel)

	if opens != nil {
		select {
		case opens <- struct{}{}:
		case <-ctx.Done():
			return
		}
	}

	opened := make(chan openResult, 1)

	go func() {
		defer func() {
			if opens != nil {
				<-opens
			}
		}()

		remote, err := session.Open()
		opened <- openResult{stream: remote, err: err}
	}()

	select {
	case res := <-opened:
		if res.err != nil {
			return
		}

		// select picks either case when both are ready, so look again before
		// the client's buffered bytes go to the guest.
		if ctx.Err() != nil {
			_ = res.stream.Close()

			return
		}

		cancel()
		rpc.Bridge(conn, res.stream)
	case <-ctx.Done():
		go func() {
			if res := <-opened; res.err == nil {
				_ = res.stream.Close()
			}
		}()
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
		if owner.Generation < f.owner.Generation || (f.adopted && owner == f.owner) {
			return false
		}

		if f.record != "" && writeFence(f.record, owner) != nil {
			return false
		}

		f.owner, f.adopted = owner, true
		_, _ = conn.Write(opcode[:])
	case 'S', 'K':
		if f.owner != owner {
			return false
		}

		f.stopping = true
	default:
		return false
	}

	return f.stopping
}
