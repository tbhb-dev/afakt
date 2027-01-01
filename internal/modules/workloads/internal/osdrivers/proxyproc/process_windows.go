// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package proxyproc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyinherit"
	proxysandbox "go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxysandbox/host"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/jobobject/host"
)

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

// DisableCoreDumps tells Windows Error Reporting to leave this process's heap out of a report. The proxy does the
// same for itself, with [proxyinherit.DisableCoreDumps], before it reads its handover.
func DisableCoreDumps() error { return proxyinherit.DisableCoreDumps() }

// KillWithParent keeps a program that's started without the sandbox from opening a console window. What ends it with
// its parent is the job of [LimitMemory].
func KillWithParent(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = new(syscall.SysProcAttr)
	}

	cmd.SysProcAttr.CreationFlags |= windows.CREATE_NO_WINDOW
}

// Start starts the proxy of instance in that instance's sandbox, which ctx's end kills. There's no start without the
// sandbox. It takes cmd's program, standard input, and standard error, and nothing else of cmd.
func Start(ctx context.Context, cmd *exec.Cmd, instance string) (*Proxy, error) {
	input, ok := cmd.Stdin.(*os.File)
	if !ok {
		return nil, fmt.Errorf("start the workload proxy: its input: %w", os.ErrInvalid)
	}

	// The supervisor names the program without its extension. [exec.Cmd.Start] would add it, and the sandbox's
	// start doesn't.
	program, err := exec.LookPath(cmd.Path)
	if err != nil {
		return nil, fmt.Errorf("start the workload proxy: %w", err)
	}

	read, write, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("open the workload proxy's log: %w", err)
	}

	log := cmd.Stderr
	if log == nil {
		log = io.Discard
	}

	sandbox, err := proxysandbox.New(instance, program)
	if err != nil {
		return nil, errors.Join(
			fmt.Errorf("set up the workload proxy's sandbox: %w", err),
			read.Close(),
			write.Close(),
		)
	}

	remove := func() {
		err := sandbox.Delete()
		if err != nil {
			_, _ = fmt.Fprintln(log, "delete the workload proxy's sandbox:", err)
		}
	}

	process, err := sandbox.Start(input, write)
	// Only the proxy writes to the pipe from here on, so that its end ends the copy.
	_ = write.Close()

	if err != nil {
		remove()

		return nil, errors.Join(
			fmt.Errorf("start the workload proxy in its sandbox: %w", err),
			read.Close(),
		)
	}

	copied := make(chan struct{})

	go func() {
		defer close(copied)

		_, _ = io.Copy(log, read)
	}()

	stop := context.AfterFunc(
		ctx,
		func() { _ = process.Kill() },
	) // It fails only if the proxy has ended.

	return &Proxy{Process: process, wait: func() {
		_, _ = process.Wait()

		stop()
		<-copied

		_ = read.Close()

		remove()
	}}, nil
}

// Limit is the job object of a started proxy.
type Limit struct {
	job    *host.Limited
	closed chan struct{}
}

// LimitMemory puts the started proxy into a job of its own, which holds that one process, and ends it when this
// process ends, however it ends. A proxy that asks for more than [MemoryLimit] is refused and may hang, so it's ended
// at once. Call this before the proxy gets any secret. A supervisor that ends before this call ends the proxy too: the
// proxy then gets no handover.
func LimitMemory(proxy *os.Process) (*Limit, error) {
	job, err := host.NewLimited(host.Limits{Memory: MemoryLimit, Processes: 1})
	if err != nil {
		return nil, err
	}

	err = job.Add(proxy)
	if err != nil {
		return nil, errors.Join(err, job.Close())
	}

	limit := &Limit{job: job, closed: make(chan struct{})}

	go func() {
		select {
		case <-job.Exceeded():
			_ = proxy.Kill() // It fails only if the proxy has ended already.
		case <-limit.closed:
		}
	}()

	return limit, nil
}

// Close gives the job back, which ends the proxy if it still runs, and reports whether the proxy went over its limit.
// Call it once, after the proxy has ended.
func (l *Limit) Close() (bool, error) {
	err := l.job.Close()
	close(l.closed)

	select {
	case <-l.job.Exceeded():
		return true, err
	default:
		return false, err
	}
}
