// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"runtime"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyproc"
)

var errHandover = errors.New("send the workload proxy its handover")

// keptLog is the most bytes of the proxy's own lines in the supervisor's log. The guest can make the proxy write them.
const (
	logMiB  = 8
	keptLog = logMiB << 20
)

// cappedLog passes on what the proxy writes, up to keptLog. It takes all of it, so that the proxy never waits.
type cappedLog struct {
	log  io.Writer
	left int
}

func (c *cappedLog) Write(data []byte) (int, error) {
	if c.left < 0 {
		return len(data), nil
	}

	_, _ = c.log.Write(data[:min(len(data), c.left)])
	c.left -= len(data)

	if c.left < 0 {
		logLine(
			c.log, "\nthe workload proxy's log is over", logMiB, "MiB: the rest is dropped",
		)
	}

	return len(data), nil
}

type proxyProcess struct {
	control net.Conn
	done    chan struct{}
	process *os.Process
	// overMemory says that the proxy ended for taking more memory than it may. It's set before done closes.
	overMemory bool
}

// why waits for the proxy's end, and returns the reason of a session that ended with err: the proxy's memory if it
// went over its limit, and err otherwise.
func (p *proxyProcess) why(err error) error {
	<-p.done

	if p.overMemory {
		return errors.Join(vmprovider.ErrProxyMemory, err)
	}

	return err
}

// run starts the proxy, limits it, and waits for its end.
func (p *proxyProcess) run(ctx context.Context, command proxyproc.Command, started chan<- error) {
	// Linux ties the parent-death signal to this thread.
	runtime.LockOSThread()

	defer runtime.UnlockOSThread()
	defer close(p.done)

	proxy, err := proxyproc.Start(ctx, command)
	if err != nil {
		started <- err

		return
	}

	p.process = proxy.Process

	limit, err := proxyproc.LimitMemory(proxy.Process)
	if err != nil {
		_ = proxy.Process.Kill()

		proxy.Wait()

		started <- fmt.Errorf("limit the workload proxy: %w", err)

		return
	}

	started <- nil

	proxy.Wait()

	p.overMemory, _ = limit.Close()
}

// startProxy starts the proxy of the boot that document describes, and hands it document. It returns the proxy, and
// what the guest's connections go over.
func startProxy(
	ctx context.Context, path string, log io.Writer, document handover.Document,
) (*proxyProcess, net.Conn, error) {
	links, guests, control, err := proxyproc.NewLinks()
	if err != nil {
		return nil, nil, err
	}

	defer func() { _ = links.Close() }()

	proxy, err := launchProxy(ctx, path, log, links, document)
	if err != nil {
		_ = guests.Close()
		_ = control.Close()

		return nil, nil, err
	}

	proxy.control = control

	return proxy, guests, nil
}

func launchProxy(
	ctx context.Context,
	path string,
	log io.Writer,
	links *proxyproc.Links,
	document handover.Document,
) (*proxyProcess, error) {
	fromSupervisor, toChild, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("open the workload proxy's input: %w", err)
	}

	defer func() { _ = fromSupervisor.Close() }()
	defer func() { _ = toChild.Close() }()

	command := proxyproc.Command{
		Path: path, Instance: document.WorkloadID, Links: links, Input: fromSupervisor, Log: nil,
	}
	if log != nil {
		command.Log = &cappedLog{log: log, left: keptLog}
	}

	proxy := &proxyProcess{control: nil, done: make(chan struct{}), process: nil, overMemory: false}
	started := make(chan error, 1)

	go proxy.run(ctx, command, started)

	err = <-started
	if err != nil {
		return nil, err
	}

	// Close the supervisor's copy, so that a write fails once the proxy is gone.
	_ = fromSupervisor.Close()

	document.Inherited, err = links.Describe(proxy.process)
	if err == nil {
		err = handOver(toChild, document)
	}

	if err != nil {
		_ = proxy.process.Kill()

		return nil, proxy.why(err)
	}

	return proxy, nil
}

func handOver(input io.WriteCloser, document handover.Document) error {
	err := document.Encode(input)
	closeErr := input.Close()

	clear(document.Credentials)

	if err != nil || closeErr != nil {
		return errHandover
	}

	return nil
}
