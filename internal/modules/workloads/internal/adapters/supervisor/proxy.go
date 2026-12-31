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
	"os/exec"
	"runtime"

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
	// stop ends an in-process proxy in tests. Nil for a child process.
	stop func()
}

func (p *proxyProcess) kill() {
	if p == nil {
		return
	}

	if p.process != nil {
		_ = p.process.Kill()
	}

	if p.stop != nil {
		p.stop()
	}
}

// startProxy starts the proxy with its two sockets for passed connections, guests and servers, which it closes.
func startProxy(
	ctx context.Context,
	path string,
	log io.Writer,
	guests, servers *os.File,
	document handover.Document,
) (*proxyProcess, error) {
	// launchProxy closes them as soon as the proxy has them.
	defer func() {
		_ = guests.Close()
		_ = servers.Close()
	}()

	control, child, err := proxyproc.SocketPair()
	if err != nil {
		return nil, err
	}

	defer func() { _ = child.Close() }()

	cmd := exec.CommandContext(ctx, path)
	cmd.Env = []string{} // In particular, inherit no server or harness credentials.
	// In the order of the descriptors in package handover.
	cmd.ExtraFiles = []*os.File{guests, child, servers}

	if log != nil {
		cmd.Stderr = &cappedLog{log: log, left: keptLog}
	}

	proxyproc.KillWithParent(cmd)

	proxy, err := launchProxy(cmd, control, document)
	if err != nil {
		_ = control.Close()

		return nil, err
	}

	return proxy, nil
}

func launchProxy(
	cmd *exec.Cmd,
	control net.Conn,
	document handover.Document,
) (*proxyProcess, error) {
	toChild, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("open the workload proxy's input: %w", err)
	}

	defer func() { _ = toChild.Close() }()

	proxy := &proxyProcess{control: control, done: make(chan struct{}), process: nil, stop: nil}
	started := make(chan error, 1)

	go func() {
		// Linux ties the parent-death signal to this thread.
		runtime.LockOSThread()

		defer runtime.UnlockOSThread()
		defer close(proxy.done)

		err := cmd.Start()
		proxy.process = cmd.Process

		started <- err

		if err == nil {
			_ = cmd.Wait()
		}
	}()

	err = <-started
	if err != nil {
		return nil, fmt.Errorf("start the workload proxy: %w", err)
	}

	// Close the supervisor's copies immediately. The guest socket belongs to the
	// proxy, and the peer of the control connection must indicate proxy death.
	for _, file := range cmd.ExtraFiles {
		_ = file.Close()
	}

	err = handOver(toChild, document)
	if err != nil {
		_ = proxy.process.Kill()
		<-proxy.done

		return nil, err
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
