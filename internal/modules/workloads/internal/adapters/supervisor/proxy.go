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

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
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
func (p *proxyProcess) run(cmd *exec.Cmd, started chan<- error) {
	// Linux ties the parent-death signal to this thread.
	runtime.LockOSThread()

	defer runtime.UnlockOSThread()
	defer close(p.done)

	err := cmd.Start()
	if err != nil {
		started <- fmt.Errorf("start the workload proxy: %w", err)

		return
	}

	p.process = cmd.Process

	limit, err := proxyproc.LimitMemory(cmd.Process)
	//coverage:ignore Only Windows limits memory, so this never fails on Linux.
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()

		started <- fmt.Errorf("limit the workload proxy: %w", err)

		return
	}

	started <- nil

	_ = cmd.Wait()
	p.overMemory, _ = limit.Close()
}

// startProxy starts the proxy, hands it its document, and waits for it to say that it's shut in. It returns where the
// guest's connections go to it, and where connections to the server go (nil on Windows, which passes none yet).
func startProxy(
	ctx context.Context, path string, log io.Writer, document handover.Document,
) (*proxyProcess, *proxyproc.Guests, net.Conn, error) {
	links, control, err := proxyproc.NewLinks()
	if err != nil {
		return nil, nil, nil, fmt.Errorf("open the workload proxy's connections: %w", err)
	}

	defer func() { _ = links.Close() }()

	cmd := exec.CommandContext(ctx, path)
	cmd.Env = []string{} // In particular, inherit no server or harness credentials.

	if log != nil {
		cmd.Stderr = &cappedLog{log: log, left: keptLog}
	}

	links.Attach(cmd)
	proxyproc.KillWithParent(cmd)

	proxy, guests, servers, err := launchProxy(cmd, links, control, document)
	if err != nil {
		_ = control.Close()

		return nil, nil, nil, err
	}

	return proxy, guests, servers, nil
}

func launchProxy(
	cmd *exec.Cmd,
	links *proxyproc.Links,
	control net.Conn,
	document handover.Document,
) (*proxyProcess, *proxyproc.Guests, net.Conn, error) {
	toChild, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, nil, fmt.Errorf("open the workload proxy's input: %w", err)
	}

	said, says, err := os.Pipe()
	if err != nil {
		_ = toChild.Close()

		return nil, nil, nil, fmt.Errorf("open the workload proxy's output: %w", err)
	}

	defer func() { _ = said.Close() }()
	defer func() { _ = says.Close() }()

	cmd.Stdout = says

	proxy := &proxyProcess{
		control:    control,
		done:       make(chan struct{}),
		process:    nil,
		input:      toChild,
		overMemory: false,
	}
	started := make(chan error, 1)

	go proxy.run(cmd, started)

	err = <-started
	if err != nil {
		_ = toChild.Close()

		return nil, nil, nil, err
	}

	// Only the proxy has its output now, so the wait for it ends with the proxy.
	_ = says.Close()

	guests, servers, err := proxy.connect(links, said, document)
	if err != nil {
		_ = toChild.Close()
		_ = proxy.process.Kill()

		return nil, nil, nil, proxy.why(err)
	}

	return proxy, guests, servers, nil
}

// connect says in the document where the links of the started proxy are, hands it that, and waits for it to say on said
// that it's shut in. It returns where the guest's connections go to it, and those to the server.
func (p *proxyProcess) connect(
	links *proxyproc.Links, said io.Reader, document handover.Document,
) (*proxyproc.Guests, net.Conn, error) {
	described, guests, servers, err := links.Describe(p.process)
	if err != nil {
		return nil, nil, err
	}

	document.Inherited = described

	err = greet(p.input, said, document)
	if err != nil {
		_ = guests.Close()

		if servers != nil {
			_ = servers.Close()
		}

		return nil, nil, err
	}

	return guests, servers, nil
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
