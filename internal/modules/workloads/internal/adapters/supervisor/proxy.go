// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"bufio"
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"runtime"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyproc"
)

var (
	errReady    = errors.New("the workload proxy did not send its ready line")
	errHandover = errors.New("send the workload proxy its handover")
)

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
	//coverage:ignore Only Windows limits the memory, so LimitMemory never fails on Linux.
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

func startProxy(
	ctx context.Context, path string, log io.Writer, guest net.Conn, document handover.Document,
) (*proxyProcess, string, error) {
	links, control, err := proxyproc.NewLinks(guest)
	if err != nil {
		return nil, "", fmt.Errorf("pass the guest's socket to the workload proxy: %w", err)
	}

	defer func() { _ = links.Close() }()

	cmd := exec.CommandContext(ctx, path)
	cmd.Env = []string{} // In particular, inherit no server or harness credentials.
	cmd.Stderr = log
	links.Attach(cmd)
	proxyproc.KillWithParent(cmd)

	proxy, certificate, err := launchProxy(cmd, links, control, document)
	if err != nil {
		_ = control.Close()

		return nil, "", err
	}

	return proxy, certificate, nil
}

func launchProxy(
	cmd *exec.Cmd,
	links *proxyproc.Links,
	control net.Conn,
	document handover.Document,
) (*proxyProcess, string, error) {
	toChild, err := cmd.StdinPipe()
	if err != nil {
		return nil, "", fmt.Errorf("open the workload proxy's input: %w", err)
	}

	defer func() { _ = toChild.Close() }()

	fromChild, writeReady, err := os.Pipe()
	if err != nil {
		return nil, "", fmt.Errorf("open the workload proxy's ready pipe: %w", err)
	}

	defer func() { _ = fromChild.Close() }()
	defer func() { _ = writeReady.Close() }()

	cmd.Stdout = writeReady

	proxy := &proxyProcess{
		control: control, done: make(chan struct{}), process: nil, overMemory: false,
	}
	started := make(chan error, 1)

	go proxy.run(cmd, started)

	err = <-started
	if err != nil {
		return nil, "", err
	}

	// Close the supervisor's copy, so that the line's end shows the proxy's death.
	_ = writeReady.Close()

	certificate := ""

	document.Inherited, err = links.Describe(proxy.process)
	if err == nil {
		certificate, err = handOver(toChild, fromChild, document)
	}

	if err != nil {
		_ = proxy.process.Kill()

		return nil, "", proxy.why(err)
	}

	return proxy, certificate, nil
}

func handOver(input io.WriteCloser, output io.Reader, document handover.Document) (string, error) {
	err := document.Encode(input)
	closeErr := input.Close()

	clear(document.Credentials)

	if err != nil || closeErr != nil {
		return "", errHandover
	}

	scanner := bufio.NewScanner(output)
	if !scanner.Scan() {
		return "", errReady
	}

	ready, err := handover.DecodeReady(scanner.Bytes())
	if err != nil || !x509.NewCertPool().AppendCertsFromPEM([]byte(ready.Certificate)) {
		return "", errReady
	}

	return ready.Certificate, nil
}
