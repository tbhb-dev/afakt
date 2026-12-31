// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package proxyproc_test

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"math/rand/v2"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyinherit"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyproc"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

const (
	helperVariable = "AFAKT_TEST_PROXY_HELPER"
	sandboxed      = "sandboxed-proxy.exe"
	limited        = 30 * time.Second
)

// The helper stands in for the proxy, or for its supervisor.
func TestMain(m *testing.M) {
	role := os.Getenv(helperVariable)
	// A sandboxed program gets no variable of this process, so its name says what it is.
	if filepath.Base(os.Args[0]) == sandboxed {
		role = "copy"
	}

	run := map[string]func() error{
		"copy": copyBetween, "idle": idle, "greedy": greedy, "spawner": spawner, "supervisor": supervisor,
	}[role]
	if run == nil {
		os.Exit(m.Run())
	}

	err := run()
	if err != nil {
		_, _ = os.Stderr.WriteString(err.Error() + "\n")

		os.Exit(3)
	}

	os.Exit(0)
}

// copyBetween opens the two connections that the handover names, and passes what arrives on each to the other.
func copyBetween() error {
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		return err
	}

	described, err := base64.StdEncoding.DecodeString(strings.TrimSpace(line))
	if err != nil {
		return err
	}

	guests, control, err := proxyinherit.Inherit(described)
	if err != nil {
		return err
	}

	guest, err := guests.Accept()
	if err != nil {
		return err
	}

	_, err = os.Stdout.WriteString("ready\n")
	if err != nil {
		return err
	}

	// Both directions of both connections are in use at once.
	up := make(chan error, 1)

	go func() {
		_, err := io.Copy(control, guest)
		up <- errors.Join(err, control.Close())
	}()

	_, _ = io.Copy(guest, control) // It ends once control is closed.

	return errors.Join(<-up, guest.Close())
}

// idle takes no memory, and ends only when something ends it.
func idle() error {
	time.Sleep(limited)

	return nil
}

// greedy waits for its limit, takes memory until Windows refuses it, and then hangs.
func greedy() error {
	_, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		return err
	}

	const step = 16 << 20

	for range 2 * proxyproc.MemoryLimit / step {
		_, err = windows.VirtualAlloc(
			0,
			step,
			windows.MEM_COMMIT|windows.MEM_RESERVE,
			windows.PAGE_READWRITE,
		)
		if err != nil {
			break
		}
	}

	return idle()
}

// spawner waits for a line, then says whether it can start a program, and does so again for each line.
func spawner() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}

	lines := bufio.NewScanner(os.Stdin)
	for lines.Scan() {
		ctx, cancel := context.WithTimeout(context.Background(), limited)
		child := exec.CommandContext(ctx, self)
		child.Env = []string{helperVariable + "=none"} // It runs no test, and ends at once.
		child.Args = []string{self, "-test.run=^$"}
		answer := "started\n"

		if child.Run() != nil {
			answer = "refused\n"
		}

		cancel()

		_, err = os.Stdout.WriteString(answer)
		if err != nil {
			return err
		}
	}

	return lines.Err()
}

// supervisor starts an idle proxy under its limit, says which process that is, and waits.
func supervisor() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), limited)
	defer cancel()

	child := exec.CommandContext(ctx, self)
	child.Env = []string{helperVariable + "=idle"}
	proxyproc.KillWithParent(child)

	err = child.Start()
	if err != nil {
		return err
	}

	_, err = proxyproc.LimitMemory(child.Process)
	if err != nil {
		return err
	}

	_, err = os.Stdout.WriteString(strconv.Itoa(child.Process.Pid) + "\n")
	if err != nil {
		return err
	}

	return idle()
}

// helper is this program again in the role mode.
func helper(t *testing.T, mode string) (*exec.Cmd, io.WriteCloser, *bufio.Reader) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), limited)
	t.Cleanup(cancel)

	self, err := os.Executable()
	check(t, err)

	cmd := exec.CommandContext(ctx, self)
	cmd.Env = append(os.Environ(), helperVariable+"="+mode)
	cmd.Stderr = os.Stderr
	proxyproc.KillWithParent(cmd)

	input, err := cmd.StdinPipe()
	check(t, err)

	output, err := cmd.StdoutPipe()
	check(t, err)
	check(t, cmd.Start())
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})

	return cmd, input, bufio.NewReader(output)
}

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// loopback accepts one connection, unread, and returns it with the other end.
func loopback(t *testing.T, network string) (net.Conn, net.Conn) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), limited)
	t.Cleanup(cancel)

	var (
		listener net.Listener
		dial     func() (net.Conn, error)
		err      error
	)

	if network == "Hyper-V" {
		// The guest's own kind of socket, without a VM.
		address := &winio.HvsockAddr{
			VMID:      winio.HvsockGUIDLoopback(),
			ServiceID: winio.VsockServiceID(30000 + rand.Uint32N(30000)),
		}

		listener, err = winio.ListenHvsock(address)
		if err != nil {
			t.Skip("this computer has no Hyper-V sockets:", err)
		}

		dial = func() (net.Conn, error) { return winio.Dial(ctx, address) }
	} else {
		listener, err = new(net.ListenConfig).Listen(ctx, "tcp", "127.0.0.1:0")
		check(t, err)

		dial = func() (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, "tcp", listener.Addr().String())
		}
	}

	t.Cleanup(func() { _ = listener.Close() })

	type answer struct {
		conn net.Conn
		err  error
	}

	accepted := make(chan answer, 1)

	go func() {
		conn, err := listener.Accept()
		accepted <- answer{conn, err}
	}()

	client, err := dial()
	if err != nil {
		t.Skip("this computer connects no such socket to itself:", err)
	}

	got := <-accepted
	check(t, got.err)
	t.Cleanup(func() {
		_ = client.Close()
		_ = got.conn.Close()
	})

	return got.conn, client
}

func expect(t *testing.T, from io.Reader, want string) {
	t.Helper()

	got := make([]byte, len(want))
	_, err := io.ReadFull(from, got)

	if err != nil || string(got) != want {
		t.Fatalf("got %d bytes and %v", len(got), err)
	}
}

// The accepted socket and the pipes reach a process that inherits nothing, also once the supervisor has closed its
// own socket.
func TestHandover(t *testing.T) {
	t.Parallel()

	for _, network := range []string{"tcp", "Hyper-V"} {
		t.Run(network, func(t *testing.T) {
			t.Parallel()

			accepted, client := loopback(t, network)

			links, guests, control, err := proxyproc.NewLinks()
			check(t, err)

			t.Cleanup(func() { _ = errors.Join(guests.Close(), control.Close()) })

			// Sent before the proxy has the socket, so nobody may have read it.
			_, err = io.WriteString(client, "early ")
			check(t, err)

			cmd, input, output := helper(t, "copy")
			links.Attach(cmd) // It adds nothing, so it may come late.

			described, err := links.Describe(cmd.Process)
			check(t, err)

			_, err = io.WriteString(input, base64.StdEncoding.EncodeToString(described)+"\n")
			check(t, err)

			socket, err := proxyproc.GuestFile(accepted)
			check(t, err)
			check(t, accepted.Close())
			check(t, sockets.Pass(guests, socket))
			check(t, socket.Close())
			expect(t, output, "ready\n")
			check(t, links.Close())
			check(t, control.SetDeadline(time.Now().Add(limited)))

			_, err = io.WriteString(client, "from the guest")
			check(t, err)
			expect(t, control, "early from the guest")

			// Far more than the pipe and the socket buffer, in both directions at once.
			long := strings.Repeat("0123456789abcdef", 1<<16)
			sent := make(chan error, 2)

			go func() {
				_, err := io.WriteString(control, long)
				sent <- err
			}()
			go func() {
				_, err := io.WriteString(client, long)
				sent <- err
			}()

			back := make(chan error, 1)

			go func() {
				_, err := io.CopyN(io.Discard, client, int64(len(long)))
				back <- err
			}()

			expect(t, control, long)
			check(t, <-back)
			check(t, <-sent)
			check(t, <-sent)

			_, err = links.Describe(cmd.Process)
			if err == nil {
				t.Error("the links were handed over twice")
			}

			// The guest goes away, and the proxy closes both connections and ends.
			check(t, client.Close())

			_, err = io.Copy(io.Discard, control)
			check(t, err)
		})
	}
}

func TestGuestFileNeedsASocket(t *testing.T) {
	t.Parallel()

	one, other := net.Pipe()
	t.Cleanup(func() {
		_ = one.Close()
		_ = other.Close()
	})

	_, err := proxyproc.GuestFile(one)
	if err == nil {
		t.Error("took a connection without a socket")
	}

	err = sockets.Pass(other, os.Stdin)
	if err == nil {
		t.Error("passed over a connection that isn't a channel")
	}

	_, _, err = proxyinherit.Inherit(nil)
	if err == nil {
		t.Error("opened connections that nothing names")
	}
}

func ends(t *testing.T, cmd *exec.Cmd) int {
	t.Helper()

	ended := make(chan struct{})

	go func() {
		_ = cmd.Wait()
		close(ended)
	}()

	select {
	case <-ended:
		return cmd.ProcessState.ExitCode()
	case <-time.After(limited / 2):
		t.Fatal("the proxy didn't end")

		return 0
	}
}

// Safety: a proxy that takes more than its limit and then hangs is ended. An idle one isn't counted as over it.
func TestLimitMemory(t *testing.T) {
	t.Parallel()

	cmd, input, _ := helper(t, "greedy")
	limit, err := proxyproc.LimitMemory(cmd.Process)
	if err != nil || limit == nil {
		t.Fatal(err)

		return
	}

	_, err = io.WriteString(input, "go\n")
	check(t, err)

	code := ends(t, cmd)
	over, err := limit.Close()
	check(t, err)

	// 1 is what a kill leaves.
	if code != 1 || !over {
		t.Errorf("exit status %d, over its limit: %v", code, over)
	}

	quiet, _, _ := helper(t, "idle")
	limit, err = proxyproc.LimitMemory(quiet.Process)
	if err != nil || limit == nil {
		t.Fatal(err)

		return
	}

	over, err = limit.Close() // Closing the job ends what's still in it.
	check(t, err)
	ends(t, quiet)

	if over {
		t.Error("an idle proxy went over its limit")
	}
}

// Safety: the proxy's job holds one process, so it starts no other one. Before it's in the job, it does.
func TestLimitHoldsOneProcess(t *testing.T) {
	t.Parallel()

	cmd, input, output := helper(t, "spawner")

	_, err := io.WriteString(input, "go\n")
	check(t, err)
	expect(t, output, "started\n")

	limit, err := proxyproc.LimitMemory(cmd.Process)
	if err != nil || limit == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() { _, _ = limit.Close() })

	_, err = io.WriteString(input, "go\n")
	check(t, err)
	expect(t, output, "refused\n")
}

// Safety: a proxy that ignores its connections still ends when its supervisor is killed.
func TestProxyEndsWithItsSupervisor(t *testing.T) {
	t.Parallel()

	parent, _, output := helper(t, "supervisor")

	line, err := output.ReadString('\n')
	check(t, err)

	pid, err := strconv.Atoi(strings.TrimSpace(line))
	check(t, err)

	proxy, err := os.FindProcess(pid) // It holds the process, so the ID stays its own.
	check(t, err)

	t.Cleanup(func() { _ = proxy.Kill() })
	check(t, parent.Process.Kill())

	ended := make(chan error, 1)

	go func() {
		_, err := proxy.Wait()
		ended <- err
	}()

	select {
	case err := <-ended:
		check(t, err)
	case <-time.After(limited / 3): // The proxy would end by itself after limited.
		t.Fatal("the proxy outlived its supervisor")
	}
}

// Windows Error Reporting leaves the heap of this process out of a report.
func TestDisableCoreDumps(t *testing.T) {
	t.Parallel()

	check(t, proxyproc.DisableCoreDumps())

	var flags uint32

	result, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("WerGetFlags").Call(
		uintptr(windows.CurrentProcess()), reflect.ValueOf(&flags).Pointer(),
	)
	if result != 0 || flags&0x1 == 0 {
		t.Errorf("HRESULT %#x, flags %#x", result, flags)
	}
}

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

	proxy, err := proxyproc.Start(ctx, proxyproc.Command{
		Path: program, Instance: "test_handover_" + strconv.Itoa(os.Getpid()),
		Links: links, Input: input, Log: log,
	})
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

// The proxy that the supervisor starts gets its links and the guest's connection in its sandbox and its job.
func TestHandoverToTheSandbox(t *testing.T) {
	t.Parallel()

	accepted, client := loopback(t, "Hyper-V")

	links, guests, control, err := proxyproc.NewLinks()
	if err != nil || links == nil || guests == nil || control == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() { _ = errors.Join(links.Close(), guests.Close(), control.Close()) })

	process, input, output := started(t, links)
	if process == nil {
		return
	}

	described, err := links.Describe(process)
	check(t, err)

	_, err = io.WriteString(input, base64.StdEncoding.EncodeToString(described)+"\n")
	check(t, err)

	socket, err := proxyproc.GuestFile(accepted)
	check(t, err)
	check(t, accepted.Close())
	check(t, sockets.Pass(guests, socket))
	check(t, socket.Close())
	expect(t, output, "ready\n")
	check(t, control.SetDeadline(time.Now().Add(limited)))

	_, err = io.WriteString(client, "from the guest")
	check(t, err)
	expect(t, control, "from the guest")

	_, err = io.WriteString(control, "from the supervisor")
	check(t, err)
	expect(t, client, "from the supervisor")
}
