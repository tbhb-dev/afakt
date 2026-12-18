// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

package vmprovider

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Code-Hex/vz/v3"
	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/guest/rpc"
)

const (
	controlPort   = 29173
	defaultMemory = 6 << 30
	bootLimit     = time.Minute
	statePoll     = 10 * time.Millisecond
)

func attachNAT(config *vz.VirtualMachineConfiguration) error {
	a, err := vz.NewNATNetworkDeviceAttachment()
	if err != nil {
		return errors.Join(err)
	}

	nic, err := vz.NewVirtioNetworkDeviceConfiguration(a)
	if err != nil {
		return errors.Join(err)
	}

	config.SetNetworkDevicesVirtualMachineConfiguration([]*vz.VirtioNetworkDeviceConfiguration{nic})

	return nil
}

func (plan boot) machine() (*vz.VirtualMachine, error) {
	args := "console=hvc0 panic=1"

	switch plan.Spec.Egress {
	case workload.EgressOpen:
		args += " afakt.egress=open"
	case workload.EgressDenied, "":
	case workload.EgressPolicy:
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

//go:embed images.sh
var imagesScript string

func (plan *boot) fetchImages(dir string) error {
	//nolint:gosec // Embedded script, with launch data passed only as arguments.
	cmd := exec.CommandContext(context.Background(), "/bin/bash", "-c", imagesScript,
		"images", plan.Assets, runtime.GOARCH, plan.Spec.ImageRef)
	cmd.Dir = dir
	cmd.Stderr = os.Stderr

	ref, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("fetch workload images: %w", err)
	}

	plan.Assets = dir
	plan.Spec.ImageRef = strings.TrimSpace(string(ref))

	return nil
}

// Serve runs in a private workload directory. The worker can disconnect without
// losing the guest's yamux session or its running container.
func Serve() error {
	var plan boot

	//nolint:musttag // Private supervisor schema uses shared workload types.
	err := json.NewDecoder(os.Stdin).Decode(&plan)
	if err != nil {
		return errors.Join(err)
	}

	err = plan.publish()
	if err != nil {
		return err
	}

	// Keep the original launch record for adoption. Unmanaged digest fixtures
	// supply their own complete offline asset directory.
	if plan.Managed || !strings.Contains(plan.Spec.ImageRef, "@sha256:") {
		dir, err := os.MkdirTemp(plan.Assets, "boot-")
		if err != nil {
			return errors.Join(err)
		}
		defer func() { _ = os.RemoveAll(dir) }()

		err = plan.fetchImages(dir)
		if err != nil {
			return err
		}
	}

	machine, err := plan.machine()
	if err != nil {
		return errors.Join(err)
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

	timer := time.AfterFunc(bootLimit, func() { _ = sockets.Close() })
	conn, err := sockets.Accept()

	timer.Stop()

	if err != nil {
		return errors.Join(err)
	}

	session, err := rpc.New(conn, false)
	if err != nil {
		return errors.Join(err)
	}

	defer func() { _ = session.Close() }()

	go func() { _ = session.Serve(plan.incoming) }()

	err = plan.prepare(session)
	if err != nil {
		return errors.Join(err)
	}

	return supervise(machine, session, plan.Managed)
}

func supervise(machine *vz.VirtualMachine, session rpc.Session, managed bool) error {
	listener, err := new(net.ListenConfig).Listen(context.Background(), "unix", "control")
	if err != nil {
		return errors.Join(err)
	}
	defer func() { _ = listener.Close() }()

	go func() { <-session.CloseChan(); _ = listener.Close() }()

	stop := make(chan bool, 1)

	go acceptControl(listener, session, stop, managed)

	if !<-stop {
		go func() { _ = session.Shutdown(func() {}) }()

		until := time.Now().Add(time.Second)
		for time.Now().Before(until) && machine.State() != vz.VirtualMachineStateStopped {
			time.Sleep(statePoll)
		}
	}

	if machine.State() != vz.VirtualMachineStateStopped {
		fmt.Fprintln(os.Stderr, "forcing vz stop")

		return errors.Join(machine.Stop())
	}

	return nil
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

func acceptControl(listener net.Listener, session rpc.Session, stop chan<- bool, managed bool) {
	var fence *authority
	if managed {
		fence = new(authority)
	}

	for {
		conn, err := listener.Accept()
		if err != nil {
			select {
			case stop <- true:
			default:
			}

			return
		}

		go control(conn, session, stop, fence)
	}
}

func control(conn net.Conn, session rpc.Session, stop chan<- bool, fence *authority) {
	defer func() { _ = conn.Close() }()

	var opcode [1]byte

	_, err := conn.Read(opcode[:])
	if err != nil {
		return
	}

	switch opcode[0] {
	case 'F':
		if fence != nil {
			fence.command(conn, stop)
		}
	case 'K', 'S':
		if fence != nil {
			return
		}

		select {
		case stop <- opcode[0] == 'K':
		default:
		}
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

	if plan.NAT {
		return attachNAT(config)
	}

	return nil
}

// authority orders adoption and termination at the VM, even across workers.
type authority struct {
	mu       sync.Mutex
	owner    workload.Owner
	stopping bool
}

func (f *authority) command(conn net.Conn, stop chan<- bool) {
	var (
		opcode [1]byte
		owner  workload.Owner
	)

	_ = conn.SetDeadline(time.Now().Add(stopLimit))

	_, err := io.ReadFull(conn, opcode[:])
	if err != nil {
		return
	}

	if json.NewDecoder(conn).Decode(&owner) != nil || owner.LaunchID == "" ||
		owner.Generation == 0 {
		return
	}

	f.apply(conn, stop, opcode, owner)
}

func (f *authority) apply(conn net.Conn, stop chan<- bool, opcode [1]byte, owner workload.Owner) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.stopping {
		return
	}

	switch opcode[0] {
	case 'B':
		if owner.Generation <= f.owner.Generation {
			return
		}

		f.owner = owner
	case 'S', 'K':
		if f.owner != owner {
			return
		}

		f.stopping = true
	default:
		return
	}

	_, _ = conn.Write(opcode[:])

	if f.stopping {
		select {
		case stop <- opcode[0] == 'K':
		default:
		}
	}
}

func (plan boot) publish() error {
	if plan.Managed {
		err := os.WriteFile("managed", nil, privateFile)
		if err != nil {
			return errors.Join(err)
		}
	}

	return errors.Join(os.WriteFile("pid", []byte(strconv.Itoa(os.Getpid())), privateFile))
}
