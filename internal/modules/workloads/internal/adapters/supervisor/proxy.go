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
}

func startProxy(
	ctx context.Context, path string, log io.Writer, socket *os.File, document handover.Document,
) (*proxyProcess, string, error) {
	control, child, err := proxyproc.SocketPair()
	if err != nil {
		return nil, "", err
	}

	defer func() { _ = child.Close() }()

	cmd := exec.CommandContext(ctx, path)
	cmd.Env = []string{} // In particular, inherit no server or harness credentials.
	cmd.ExtraFiles, cmd.Stderr = []*os.File{socket, child}, log
	proxyproc.KillWithParent(cmd)

	proxy, certificate, err := launchProxy(cmd, control, document)
	if err != nil {
		_ = control.Close()

		return nil, "", err
	}

	return proxy, certificate, nil
}

func launchProxy(
	cmd *exec.Cmd,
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

	proxy := &proxyProcess{control: control, done: make(chan struct{}), process: nil}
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
		return nil, "", fmt.Errorf("start the workload proxy: %w", err)
	}

	// Close the supervisor's copies immediately. The guest socket belongs to the
	// proxy, and the peer of the control connection must indicate proxy death.
	_ = writeReady.Close()
	for _, file := range cmd.ExtraFiles {
		_ = file.Close()
	}

	certificate, err := handOver(toChild, fromChild, document)
	if err != nil {
		_ = proxy.process.Kill()
		<-proxy.done

		return nil, "", err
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
