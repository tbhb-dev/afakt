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
	"sync/atomic"
	"syscall"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/bootfiles"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/osdrivers"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

const (
	controlPort   = 29174
	defaultMemory = 6 << 30
	abortLimit    = time.Second // Time for a stopped boot to unwind.
	// bootGrace is how long a stopped boot has to finish once user code may run,
	// so that there's a guest to save. The save fits behind it in resultLimit.
	bootGrace = 2 * time.Second
	// powerLimit is how long a saved guest has to power off. The guest first waits
	// a second, so that its answer to shutdown leaves, so this is clearly longer.
	powerLimit = 5 * time.Second
	// lastLimit is how long one of the hypervisor and the workload proxy may take to end after the other one.
	lastLimit  = time.Second
	pingEvery  = 5 * time.Second       // Between checks for a silent guest.
	hangupPoll = 50 * time.Millisecond // Between checks for a client that's gone.
	// exitWait is how long an end of the guest's connection waits for the VM's
	// exit, which would explain it.
	exitWait = time.Second
)

// machine clones the workload's disks and describes the VM to boot.
func (plan boot) machine(ctx context.Context) (workloads.Machine, error) {
	var none workloads.Machine

	resources := plan.Spec.Resources

	disks, diskArgs, err := plan.storage(ctx, resources.Disks.Scratch, resources.Disks.Workspace)
	if err != nil {
		return none, err
	}

	// The guest loads no pack of kernel modules.
	args, err := plan.firstBoot("panic=1"+diskArgs+" afakt.packs=none", workDisk)
	if err != nil {
		return none, err
	}

	if resources.VCPUs == 0 {
		resources.VCPUs = 4
	}

	if resources.MemoryBytes == 0 {
		resources.MemoryBytes = defaultMemory
	}

	return workloads.Machine{
		Kernel:      filepath.Join(plan.Assets, "kernel"),
		Initrd:      filepath.Join(plan.Assets, "initrd"),
		CommandLine: args,
		VCPUs:       resources.VCPUs,
		MemoryBytes: resources.MemoryBytes,
		Disks:       disks,
		GuestPort:   controlPort,
	}, nil
}

// Serve runs in a private workload directory for one worker. If that worker
// leaves, the life pipe ends the boot. Unexpected ends carry [errEnded] and
// their reason.
func Serve(superviseFn Supervise, driver func(dir string) hypervisor.Driver) error {
	stopping := newHalt()

	// A polite signal is a forced stop, so boot children don't outlive us.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM)

	go func() { <-signals; stopping.request(true, nil) }()

	err := serve(stopping, superviseFn, driver)
	if err == nil || errors.Is(err, errEnded) || stopping.stopped.Err() != nil {
		return err
	}

	var exit workloads.VMExit

	return unasked(err, exit)
}

func serve(stopping *halt, superviseFn Supervise, driver func(dir string) hypervisor.Driver) error {
	// Recorded here, so a worker that dies right after the instance leaves it behind.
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
		attached = attachClient(osdrivers.Life(), *plan.Client, stopping)
	}

	err = openRecords(&plan, ".")
	if err != nil {
		return err
	}

	plan.records.orphanedBy(attached.gone)

	room := newReception()

	closeSocket, err := plan.listen(func(conn net.Conn, opcode byte) {
		if !otherKind(opcode, plan.Managed) {
			take(conn, opcode, room, attached, stopping)
		}
	})
	if err != nil {
		return err
	}
	defer closeSocket()

	finish := plan.finish(room, attached, stopping)

	return stopping.see(room, func(ctx context.Context) error {
		return plan.run(ctx, room, attached, superviseFn, driver, finish)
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

		select {
		case <-room.ready:
			// A ready guest retains its session while the provider saves it.
			return <-ended
		default:
		}

		cancel()
		// Some boot steps can't be canceled. Exiting ends the VM whichever is running.
		select {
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

// run boots the guest and keeps the VM until the guest's work ends.
//
//coverage:ignore Only a real hypervisor runs a VM.
func (plan boot) run(
	ctx context.Context, room *reception, attached attachment, superviseFn Supervise,
	driver func(dir string) hypervisor.Driver, finish finishGuest,
) error {
	plan, err := plan.stageImages()
	if err != nil {
		return err
	}

	spec, err := plan.machine(context.WithoutCancel(ctx))
	if err != nil {
		return errors.Join(err)
	}

	defer discardSigned()

	identity, err := sign(&spec)
	if err != nil {
		return err
	}

	machine, err := driver(bootDir).Start(ctx, spec)
	if err != nil {
		return errors.Join(err)
	}
	defer func() { _ = machine.Destroy(context.WithoutCancel(ctx)) }()

	return recordMain(plan.records, func(exit mainExit, over <-chan struct{}) error {
		return plan.runGuest(
			ctx, machine, identity, room, attached, superviseFn, exit, over, finish,
		)
	})
}

//coverage:ignore Only a signed supervisor opens a live guest session.
func (plan boot) runGuest(
	ctx context.Context, machine hypervisor.VM, identity bootfiles.Identity,
	room *reception, attached attachment, superviseFn Supervise,
	exit mainExit, over <-chan struct{}, finish finishGuest,
) error {
	create, err := containerCreate(plan.Image, plan.Spec)
	if err != nil {
		return err
	}

	claim, receipt, err := plan.records.claim()
	if err != nil {
		return fmt.Errorf("open the claimed instance: %w", err)
	}

	input, err := plan.records.input(receipt.StdinContent)
	if err != nil {
		return err
	}

	bootCfg := Boot{
		ID:           plan.Spec.Labels[idLabel],
		Claim:        claim,
		Receipt:      receipt,
		ServerSocket: plan.Link,
		Guest:        machine.Guest(),
		Identity:     identity,
		Create:       create,
		Input:        input,
		AllowPrivate: plan.Spec.AllowPrivate,
		Model:        plan.Model,
		SignedIn:     func() { room.signedIn.Store(true); discardSigned() },
		OnAttach:     nil,
		Created:      nil,
		Ran:          nil,
		Exited:       exit.report,
	}

	plan.records.watch(&bootCfg)

	if plan.Client != nil {
		bootCfg.OnAttach = attached.start
	}

	guest, err := superviseFn(ctx, bootCfg)
	if err != nil {
		ended, _ := awaitEnd(ctx, machine.Exited(), powerLimit)
		if ended.Reason != workloads.VMFailed {
			// A guest powers itself off after its session, so that's no reason.
			ended.Reason = ""
		}

		return unasked(err, ended)
	}
	defer guest.Close()

	return finish(machine, guest, exit, over, guest.MainOutputDone(), ctx.Err)
}

// sign gives the machine an initramfs with new certificates for this boot, and
// returns the host's identity for them.
func sign(spec *workloads.Machine) (bootfiles.Identity, error) {
	identity, credentials, err := bootfiles.New()
	if err != nil {
		return bootfiles.Identity{}, errors.Join(err)
	}

	// An offline workload has no folder yet.
	target := filepath.Join(bootDir, signedInitrd)

	err = os.MkdirAll(bootDir, privateDir)
	if err == nil {
		err = errors.Join(credentials.WriteInitrd(spec.Initrd, target))
	}

	spec.Initrd = target

	return identity, errors.Join(err)
}

// discardSigned empties and deletes the initramfs that has the guest's key.
func discardSigned() {
	err := bootfiles.DiscardInitrd(filepath.Join(bootDir, signedInitrd))
	// ast-grep-ignore: fault-handling-002 -- The key works for one sign-in only, and later cleanup tries again.
	if err != nil {
		slog.Error("the guest's key wasn't deleted", "reason", err)
	}
}

// supervise ends the VM when someone asks, when the VM has ended by itself, or
// when the guest closes its end. A silent guest only gets a line in the log. An
// end that nobody asked for returns [errEnded] with the reason.
func supervise(machine hypervisor.VM, guest Session, stopping *halt, log io.Writer) error {
	watching, unwatch := context.WithCancel(context.WithoutCancel(stopping.forced))
	defer unwatch()

	go guest.Watch(watching, pingEvery, log)

	exit, ended, why := decide(machine.Exited(), guest, stopping)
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
		_, _ = fmt.Fprintln(log, "forcing the VM to stop")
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

	if exit.Reason == workloads.VMFailed {
		err = errors.Join(errVMFailed, err)
	}

	return errors.Join(err)
}

func saveGuest(ctx context.Context, guest Session, log io.Writer) bool {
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

// decide waits for a reason to end the VM, as [awaitReason] does, and then finds out what the end of a session was.
func decide(
	exited <-chan workloads.VMExit, guest Session, stopping *halt,
) (workloads.VMExit, bool, error) {
	exit, ended, why := awaitReason(exited, guest, stopping)

	switch {
	case ended:
		// The proxy gets a moment to send the last that it has.
		awaitLast(stopping.forced, guest.Ended())
	case errors.Is(why, ErrDisconnected):
		// The proxy can see the end of the hypervisor before the supervisor does.
		exit, ended = awaitEnd(stopping.forced, exited, lastLimit)

		switch {
		case ended:
			why = errVMEnded
		case stopping.stopped.Err() != nil:
			why = nil // The stop ends the connection.
		}
	}

	return exit, ended, why
}

// awaitLast waits for the end of the session of a VM that has ended. A forced stop ends the wait.
func awaitLast(forced context.Context, ended <-chan struct{}) {
	select {
	case <-ended:
	case <-forced.Done():
	case <-time.After(lastLimit):
	}
}

// awaitReason waits for a reason to end the VM. It returns nil for a request,
// and keeps the VM's exit value if the VM ended by itself. A VM that ends takes
// its guest's connection along, so a lost connection first waits for the exit.
func awaitReason(
	exited <-chan workloads.VMExit, guest Session, stopping *halt,
) (workloads.VMExit, bool, error) {
	var none workloads.VMExit

	select {
	case <-stopping.stopped.Done():
		return none, false, nil
	case exit := <-exited:
		return exit, true, errVMEnded
	case <-guest.Ended():
	}

	why := errors.Join(guest.Err())
	// The supervisor ended the proxy itself, so that needs no other explanation. A lost connection that the proxy
	// reported gets its wait in [decide].
	if why == nil || errors.Is(why, ErrProxyMemory) || errors.Is(why, ErrDisconnected) {
		return none, false, why
	}

	select {
	case exit := <-exited:
		return exit, true, errVMEnded
	case <-stopping.stopped.Done():
	case <-time.After(exitWait):
	}

	return none, false, why
}

// awaitEnd waits for the VM to end by itself. A forced stop ends the wait.
func awaitEnd(
	forced context.Context, exited <-chan workloads.VMExit, limit time.Duration,
) (workloads.VMExit, bool) {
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

	var none workloads.VMExit

	return none, false
}

func handleRequest(conn net.Conn, opcode byte, stop stopFunc) {
	if opcode == 'K' || opcode == 'S' {
		stop(opcode == 'K', conn)
	}
}

// watchHangup calls cancel once a Unix client closes its end.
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
			if sockets.HungUp(raw) {
				cancel()

				return
			}
		}
	}
}
