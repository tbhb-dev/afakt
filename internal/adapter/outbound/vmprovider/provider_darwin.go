// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	workDisk    = "work"
	baseDisk    = "base"
	doneFrame   = "done"
	privateFile = 0o600
	privateDir  = 0o700
	retryDelay  = 20 * time.Millisecond
	launchLimit = 90 * time.Second
	stopLimit   = 4 * time.Second
)

var _ error = syscall.Errno(0)

type boot struct {
	Assets string
	Spec   workload.WorkloadSpec
	NAT    bool
}

// Provider keeps one private control socket per workload generation.
type Provider struct {
	Binary, Assets, State string
	NAT                   bool
}
type guest struct {
	stopping atomic.Bool
	child    *os.Process
	dir      string
	done     chan struct{}
}

// Launch adopts a matching live supervisor or boots a new guest.
//
//nolint:ireturn // VMProvider returns the Guest port.
func (p Provider) Launch(ctx context.Context, spec workload.WorkloadSpec) (port.Guest, error) {
	err := os.MkdirAll(p.State, privateDir)
	if err != nil {
		return nil, errors.Join(err)
	}

	id := spec.Labels["afakt.workload"]
	if id == "" {
		id = randomID()
	}

	dir := filepath.Join(p.State, fmt.Sprintf("%x", sha256.Sum256([]byte(id)))[:24])

	handle := new(guest)
	handle.dir = dir
	handle.done = make(chan struct{})

	err = os.Mkdir(dir, privateDir)
	if err != nil && !errors.Is(err, os.ErrExist) {
		return nil, errors.Join(err)
	}

	err = p.start(ctx, handle, spec)
	if err != nil {
		return nil, err
	}

	err = handle.ready(ctx)
	if err != nil {
		return nil, err
	}

	return handle, nil
}

// Running reads the launch records held by live supervisors after a worker restart.
func (p Provider) Running() ([]workload.WorkloadSpec, error) {
	paths, err := filepath.Glob(filepath.Join(p.State, "*", "spec"))
	if err != nil {
		return nil, errors.Join(err)
	}

	var specs []workload.WorkloadSpec

	for _, path := range paths {
		//nolint:gosec // Private workload records below the operator-selected state directory.
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, errors.Join(err)
		}

		var record boot
		//nolint:musttag // Private launch schema shared with the supervisor.
		err = json.Unmarshal(data, &record)
		if err != nil {
			return nil, errors.Join(err)
		}

		dir := filepath.Dir(path)
		//nolint:gosec // The owner lock lives beside its launch record.
		lock, err := os.Open(filepath.Join(dir, "owner"))
		if err != nil {
			return nil, errors.Join(err)
		}

		err = unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB)
		_ = lock.Close()

		if errors.Is(err, unix.EWOULDBLOCK) {
			specs = append(specs, record.Spec)
		} else if err != nil {
			return nil, errors.Join(err)
		}
	}

	return specs, nil
}

func (handle *guest) Done() <-chan struct{} { return handle.done }

func (handle *guest) Shutdown(ctx context.Context) error { return handle.stop(ctx, 'S') }
func (handle *guest) Kill(ctx context.Context) error     { return handle.stop(ctx, 'K') }

func (handle *guest) ready(ctx context.Context) error {
	timeout := time.NewTimer(launchLimit)
	defer timeout.Stop()

	for {
		if handle.Health(ctx) == nil {
			return nil
		}

		select {
		case <-handle.done:
			return workload.ErrStopped
		case <-ctx.Done():
			_ = handle.Kill(context.WithoutCancel(ctx))

			return errors.Join(ctx.Err())
		case <-timeout.C:
			_ = handle.Kill(context.WithoutCancel(ctx))

			return context.DeadlineExceeded
		case <-time.After(retryDelay):
		}
	}
}

func (handle *guest) connect(ctx context.Context, operation byte) (net.Conn, error) {
	select {
	case <-handle.done:
		return nil, workload.ErrStopped
	default:
	}

	conn, err := new(net.Dialer).DialContext(ctx, "unix", filepath.Join(handle.dir, "control"))
	if err != nil {
		return nil, workload.ErrStopped
	}

	_, err = conn.Write([]byte{operation})
	if err != nil {
		_ = conn.Close()

		return nil, errors.Join(err)
	}

	return conn, nil
}

func (handle *guest) stop(ctx context.Context, operation byte) error {
	handle.stopping.Store(true)

	conn, err := handle.connect(ctx, operation)
	if err == nil {
		_ = conn.Close()
	}

	select {
	case <-handle.done:
		return nil
	case <-ctx.Done():
		return errors.Join(ctx.Err())
	case <-time.After(stopLimit):
		if handle.child == nil {
			return context.DeadlineExceeded
		}

		e := handle.child.Kill()
		if e != nil && !errors.Is(e, os.ErrProcessDone) {
			return errors.Join(e)
		}

		<-handle.done

		return nil
	}
}

func (p Provider) start(ctx context.Context, handle *guest, spec workload.WorkloadSpec) error {
	dir := handle.dir
	//nolint:gosec // Directory names are hashes under the operator state root.
	lock, err := os.OpenFile(filepath.Join(dir, "owner"), os.O_CREATE|os.O_RDWR, privateFile)
	if err != nil {
		return errors.Join(err)
	}

	defer func() {
		if lock != nil {
			_ = lock.Close()
		}
	}()

	//nolint:musttag // Private supervisor schema uses shared workload types.
	data, err := json.Marshal(
		boot{p.Assets, spec, p.NAT},
	)
	if err != nil {
		return errors.Join(err)
	}

	err = unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	switch {
	case errors.Is(err, unix.EWOULDBLOCK):
		//nolint:gosec // Same private directory as the owner lock.
		existing, e := os.ReadFile(filepath.Join(dir, "spec"))
		if e != nil || !bytes.Equal(existing, data) {
			return os.ErrExist
		}

		go func(lock *os.File) {
			if unix.Flock(int(lock.Fd()), unix.LOCK_EX) == nil {
				_ = os.RemoveAll(dir)
			}

			close(handle.done)

			_ = lock.Close()
		}(lock)
		// Keep the monitor descriptor alive after Launch.
		lock = nil
	case err != nil:
		return errors.Join(err)
	default:
		return p.spawn(ctx, handle, lock, data)
	}

	return nil
}

func (p Provider) spawn(ctx context.Context, handle *guest, lock *os.File, data []byte) error {
	dir := handle.dir
	for _, name := range []string{workDisk, "scratch", "control"} {
		_ = os.Remove(filepath.Join(dir, name))
	}

	err := os.WriteFile(filepath.Join(dir, "spec"), data, privateFile)
	if err != nil {
		return errors.Join(err)
	}

	//nolint:gosec // Operator-selected sibling executable.
	cmd := exec.CommandContext(
		context.WithoutCancel(ctx),
		p.Binary,
	)
	cmd.Dir = dir
	cmd.Stdin = bytes.NewReader(data)
	cmd.Stderr = os.Stderr
	cmd.ExtraFiles = []*os.File{lock}

	cmd.SysProcAttr = new(syscall.SysProcAttr)
	cmd.SysProcAttr.Setsid = true

	err = cmd.Start()
	if err != nil {
		_ = os.RemoveAll(dir)

		return errors.Join(err)
	}

	handle.child = cmd.Process
	go func() { _ = cmd.Wait(); _ = os.RemoveAll(dir); close(handle.done) }()

	return nil
}
