// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cloudhypervisor

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmsandbox"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	startLimit = 10 * time.Second
	startPoll  = 5 * time.Millisecond
)

var errEarlyExit = errors.New("cloud-hypervisor ended before it ran")

var _ port.VMDriver = (*Driver)(nil)

// Driver starts one VM at a time in its own folder.
type Driver struct {
	program, launcher, dir string
	host                   host
}

// New returns a driver for one VM. program is a static Cloud Hypervisor, and
// launcher is a static afakt-workload. The VM's folders and console file go in
// dir, which must exist and share a file system with the machine's files. Its
// path must be short enough for a Unix socket below it.
func New(program, launcher, dir string) *Driver {
	return &Driver{
		program: program, launcher: launcher, dir: dir,
		host: host{
			kvm:      "/dev/kvm",
			bwrap:    "/usr/bin/bwrap",
			landlock: vmsandbox.CheckLandlock,
		},
	}
}

// Name names the VMM.
func (*Driver) Name() string { return "cloud-hypervisor" }

// Start boots machine. It returns once Cloud Hypervisor runs, before the guest
// has connected. The VM ends if this process dies.
//
//nolint:ireturn // The VMDriver port returns the VM port.
func (d *Driver) Start(ctx context.Context, machine workload.Machine) (port.VM, error) {
	err := d.host.check(d.program, d.launcher)
	if err != nil {
		return nil, err
	}

	files, err := newFolder(d.dir, machine)
	if err != nil {
		return nil, err
	}

	running, err := d.launch(ctx, files, machine)
	if err != nil {
		return nil, errors.Join(err, files.remove())
	}

	err = running.awaitRunning(ctx)
	if err != nil {
		return nil, errors.Join(err, running.Destroy(context.WithoutCancel(ctx)))
	}

	return running, nil
}

// launch listens where the guest connects and then starts the launcher. A
// failure leaves no process.
func (d *Driver) launch(ctx context.Context, files folder, machine workload.Machine) (*vm, error) {
	// Cloud Hypervisor forwards the guest's connection to this socket.
	path := fmt.Sprintf("%s_%d", filepath.Join(files.run, vsockName), machine.GuestPort)

	listener, err := new(net.ListenConfig).Listen(ctx, "unix", path)
	if err != nil {
		return nil, fmt.Errorf("listen for the guest at %q (%d bytes, limit 107): %w",
			path, len(path), err)
	}

	output, err := openConsole(filepath.Join(files.root, consoleName))
	if err != nil {
		return nil, errors.Join(err, listener.Close())
	}

	args := append(
		[]string{"launch-hypervisor", d.program, files.images, files.disks, files.run},
		hypervisorArgs(machine)...,
	)

	//nolint:gosec,noctx // Trusted paths. The VM outlives the context of Start.
	cmd := exec.Command(d.launcher, args...)
	// The launcher finds bwrap here. The hypervisor gets an empty environment.
	cmd.Env = []string{"PATH=" + filepath.Dir(d.host.bwrap)}
	cmd.Stdout, cmd.Stderr = output, output
	cmd.SysProcAttr = new(syscall.SysProcAttr)
	cmd.SysProcAttr.Pdeathsig = syscall.SIGKILL

	running := newVM(files, listener, output)

	err = running.start(cmd)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("start the launcher: %w", err),
			listener.Close(), output.Close())
	}

	return running, nil
}

// awaitRunning waits for Cloud Hypervisor's API socket, which shows that every
// layer of the launcher passed.
func (v *vm) awaitRunning(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, startLimit)
	defer cancel()

	for {
		//nolint:gosec // The caller's folder for this VM.
		_, err := os.Lstat(filepath.Join(v.files.run, apiName))
		if err == nil {
			// Held from now, so that the end of the VM can wait for it.
			return v.holdChildren()
		}

		select {
		case <-v.done:
			return fmt.Errorf("%w: status %d: %s", errEarlyExit, v.status, v.output.tail())
		case <-ctx.Done():
			return fmt.Errorf("wait for cloud-hypervisor: %w: %s", ctx.Err(), v.output.tail())
		case <-time.After(startPoll):
		}
	}
}
