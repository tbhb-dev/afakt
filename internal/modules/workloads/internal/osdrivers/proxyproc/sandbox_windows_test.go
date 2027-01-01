// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package proxyproc_test

import (
	"bufio"
	"context"
	"encoding/base64"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyproc"
)

// started is this program as a proxy that the supervisor's own start makes: in its sandbox, and under its limit. It
// returns the process, its input, and what it writes to its log.
func started(t *testing.T, links *proxyproc.Links) (*os.Process, io.Writer, *bufio.Reader) {
	t.Helper()

	self, err := os.Executable()
	check(t, err)

	content, err := os.ReadFile(self)
	check(t, err)

	program := filepath.Join(t.TempDir(), sandboxed)
	check(t, os.WriteFile(program, content, 0o700))

	input, write, err := os.Pipe()
	check(t, err)

	output, log, err := os.Pipe()
	check(t, err)

	ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), limited)
	t.Cleanup(cancel)

	// The supervisor names its proxy without the extension.
	cmd := exec.CommandContext(ctx, strings.TrimSuffix(program, ".exe"))
	cmd.Stdin, cmd.Stderr = input, log

	proxy, err := proxyproc.Start(ctx, cmd, "test_handover_"+strconv.Itoa(os.Getpid()))
	if err != nil || proxy == nil {
		t.Fatal(err)

		return nil, nil, nil
	}

	limit, err := proxyproc.LimitMemory(proxy.Process)
	if err != nil || limit == nil {
		t.Fatal(err)
	}

	check(t, input.Close())

	t.Cleanup(func() {
		_ = proxy.Process.Kill()
		proxy.Wait()

		_, _ = limit.Close()
		_, _, _ = write.Close(), log.Close(), output.Close()
	})

	return proxy.Process, write, bufio.NewReader(output)
}

// The proxy that the supervisor starts gets its pipes in its sandbox and its job, a connection of the guest, and a
// connected TCP socket over the pipe for the server's connections.
func TestHandoverToTheSandbox(t *testing.T) {
	t.Parallel()

	stray, _ := loopback(t, "Hyper-V")
	accepted, client := loopback(t, "Hyper-V")

	links, control, err := proxyproc.NewLinks()
	if err != nil || links == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() { _, _ = links.Close(), control.Close() })

	process, input, output := started(t, links)
	if process == nil {
		return
	}

	described, guests, servers, err := links.Describe(process)
	if err != nil || guests == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() { _ = servers.Close() })

	_, err = io.WriteString(input, base64.StdEncoding.EncodeToString(described)+"\n")
	check(t, err)
	pass(t, guests, stray)
	pass(t, guests, accepted)
	expect(t, output, "ready\n")
	passServer(t, servers, "from the server")
	check(t, guests.Close())
	check(t, control.SetDeadline(time.Now().Add(limited)))

	_, err = io.WriteString(client, "from the guest")
	check(t, err)
	expect(t, control, "from the guest")

	_, err = io.WriteString(control, "from the supervisor")
	check(t, err)
	expect(t, client, "from the supervisor")
}
