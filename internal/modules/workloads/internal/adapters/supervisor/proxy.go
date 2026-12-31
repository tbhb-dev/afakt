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
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyproc"
)

var (
	errHandover  = errors.New("send the workload proxy its handover")
	errNotShutIn = errors.New("the workload proxy didn't shut itself in")
	errNotReady  = errors.New("it said something else than that it's ready")
)

// shutInLimit is how long the workload proxy may take to shut itself in.
const shutInLimit = 30 * time.Second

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
	// input is the proxy's standard input, which still takes the values of the credentials.
	input io.WriteCloser
}

// startProxy starts the proxy with its two sockets for passed connections, guests and servers, which it closes. It
// hands the proxy its document, and returns once the proxy has said that it's shut in.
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

	said, says, err := os.Pipe()
	if err != nil {
		_ = toChild.Close()

		return nil, fmt.Errorf("open the workload proxy's output: %w", err)
	}

	defer func() { _ = said.Close() }()
	defer func() { _ = says.Close() }()

	cmd.Stdout = says

	proxy := &proxyProcess{
		control: control, done: make(chan struct{}), process: nil, input: toChild,
	}

	err = proxy.begin(cmd)
	if err != nil {
		_ = toChild.Close()

		return nil, fmt.Errorf("start the workload proxy: %w", err)
	}

	// Close the supervisor's copies immediately. The guest socket belongs to the
	// proxy, and the peer of the control connection must indicate proxy death.
	for _, file := range cmd.ExtraFiles {
		_ = file.Close()
	}

	// Only the proxy has its output now, so the wait for it ends with the proxy.
	_ = says.Close()

	err = greet(toChild, said, document)
	if err != nil {
		_ = proxy.process.Kill()
		<-proxy.done

		return nil, err
	}

	return proxy, nil
}

// begin starts the proxy's program, and closes done once it has ended.
func (p *proxyProcess) begin(cmd *exec.Cmd) error {
	started := make(chan error, 1)

	go func() {
		// Linux ties the parent-death signal to this thread.
		runtime.LockOSThread()

		defer runtime.UnlockOSThread()
		defer close(p.done)

		err := cmd.Start()
		p.process = cmd.Process

		started <- err

		if err == nil {
			_ = cmd.Wait()
		}
	}()

	return <-started
}

// greet hands the proxy its document, and waits for it to say that it's shut in.
func greet(input io.Writer, said io.Reader, document handover.Document) error {
	err := document.Encode(input)
	if err != nil {
		return errHandover
	}

	return awaitShutIn(said, time.After(shutInLimit))
}

// awaitShutIn waits for the line with which the proxy says that it's shut in. late ends the wait.
func awaitShutIn(said io.Reader, late <-chan time.Time) error {
	heard := make(chan error, 1)

	go func() {
		line := make([]byte, len(handover.Ready))

		_, err := io.ReadFull(said, line)
		if err == nil && string(line) != handover.Ready {
			err = errNotReady
		}

		heard <- err
	}()

	select {
	case err := <-heard:
		if err != nil {
			return fmt.Errorf("%w, and its lines in this log say why: %w", errNotShutIn, err)
		}

		return nil
	case <-late:
		return fmt.Errorf("%w: %w", errNotShutIn, errSilent)
	}
}

// give sends the proxy the values of the credentials, which it gets only once it's shut in, and closes its input.
func (p *proxyProcess) give(values handover.Values) error {
	err := values.Encode(p.input)
	closeErr := p.input.Close()

	clear(values.Credentials)

	if err != nil || closeErr != nil {
		return errHandover
	}

	return nil
}
