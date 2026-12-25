// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hosttest_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/pkg/cio"
	"github.com/opencontainers/runtime-spec/specs-go"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	"go.tbhb.dev/afakt/internal/guest/agent"
	"go.tbhb.dev/afakt/internal/guest/capture"
	"go.tbhb.dev/afakt/internal/guest/runtime"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

// machine is a guest that has signed in, and its host. It's also a made-up
// containerd with real processes, and the one container there.
type machine struct {
	*guestconn.Control
	client.Container

	workload *runtime.Workload
	folder   string     // everything of the guest
	script   string     // what the next process runs, in a shell
	created  func()     // runs when containerd makes the container
	started  func()     // runs before containerd answers that a process has started
	asked    func()     // runs when the guest then asks for its number
	exits    chan int   // the exit code of process 1
	ran      chan error // what Run returned
	hangUp   func() error
	dials    int    // The first two fail.
	seen     string // the clock, and the grace period of the save
	failure  error  // of the clock and of the save

	hangs chan struct{} // If it's there, the save waits for it.
}

// shell is one of its processes.
type shell struct {
	client.Task
	*exec.Cmd

	machine *machine
	pipes   cio.IO
	exited  chan client.ExitStatus // for each of its two waiters
}

//nolint:ireturn // The client's interface.
func (m *machine) NewContainer(
	context.Context, string, ...client.NewContainerOpts,
) (client.Container, error) {
	m.created()

	return m, nil
}

func (m *machine) Spec(context.Context) (*specs.Spec, error) {
	//nolint:exhaustruct_v5 // What a command needs.
	return &specs.Spec{Process: new(specs.Process), Root: &specs.Root{Path: m.folder}}, nil
}

//nolint:ireturn // The client's interface.
func (m *machine) NewTask(
	ctx context.Context, create cio.Creator, _ ...client.NewTaskOpts,
) (client.Task, error) {
	pipes, err := create("")
	//nolint:gosec // The test's own script. Its arguments follow at the start.
	child := exec.CommandContext(ctx, "/bin/sh", "-c", "exec >$0 2>$1 <${2:-/dev/null}; "+m.script)
	child.Dir = m.folder
	// As runc does. A signal to its process group then never reaches the test.
	child.SysProcAttr = &syscall.SysProcAttr{Setsid: true} //nolint:exhaustruct_v5 // Only this.

	return &shell{nil, child, m, pipes, make(chan client.ExitStatus, 2)}, err
}

//nolint:ireturn // The client's interface.
func (s *shell) Exec(
	ctx context.Context, _ string, _ *specs.Process, create cio.Creator,
) (client.Process, error) {
	return s.machine.NewTask(ctx, create)
}

func (s *shell) Start(context.Context) error {
	pipes := s.pipes.Config()
	s.Args = append(s.Args, pipes.Stdout, pipes.Stderr, pipes.Stdin)
	err := s.Cmd.Start()

	go func() {
		_ = s.Cmd.Wait()

		for range cap(s.exited) { // The code is 255 after a signal.
			s.exited <- *client.NewExitStatus(uint32(s.ProcessState.ExitCode()&255), time.Time{}, nil)
		}
	}()

	s.machine.started()

	return err //nolint:wrapcheck // As it is.
}

func (s *shell) Wait(context.Context) (<-chan client.ExitStatus, error) { return s.exited, nil }

// Kill signals the process alone, so what it started runs on. If the process has
// ended already, containerd's client has an error that the guest takes for success.
func (s *shell) Kill(_ context.Context, signal syscall.Signal, _ ...client.KillOpts) error {
	_ = s.Process.Signal(signal)

	return nil
}

// Delete waits for the output, as containerd's shim does for up to 10 seconds.
func (s *shell) Delete(context.Context, ...client.ProcessDeleteOpts) (*client.ExitStatus, error) {
	s.pipes.Wait()

	return nil, s.pipes.Close() //nolint:wrapcheck // Nothing reads it.
}

func (*shell) CloseIO(context.Context, ...client.IOCloserOpts) error { return nil }

//nolint:ireturn // The client's interface.
func (s *shell) IO() cio.IO { return s.pipes }

// Pid is 0 for a process that didn't start, as in containerd's client.
func (s *shell) Pid() uint32 {
	if s.Process == nil {
		return 0
	}

	s.machine.asked()

	return uint32(s.Process.Pid) //nolint:gosec // It fits.
}

// The files where the processes list themselves that a save ends.
const members, others = "job/cgroup.procs", "others/cgroup.procs"

// credentials are the host's, and a folder with the guest's boot files.
//
//nolint:exhaustruct_v5 // Only the data counts.
func credentials(t *testing.T) (*shared.Host, string) {
	t.Helper()

	host, guest, err := shared.New()
	folder := t.TempDir()

	err = errors.Join(err, os.CopyFS(folder, fstest.MapFS{
		"guestconn/host.der": {Data: guest.HostCertificate}, members: {}, others: {},
		"guestconn/client.pem": {Data: guest.ClientCertificate},
		"guestconn/client.key": {Data: guest.ClientKey},
	}))
	if err != nil {
		t.Fatal(err)
	}

	return host, folder
}

func signIn(t *testing.T, changes ...func(*agent.Config, *guestconn.Config)) *machine {
	t.Helper()

	listener := loopback(t)

	return signInOver(t, listener, func(ctx context.Context) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", listener.Addr().String())
	}, changes...)
}

//nolint:exhaustruct_v5 // The rest starts at zero, or Run sets it.
func signInOver(
	t *testing.T, listener net.Listener, dial func(context.Context) (net.Conn, error),
	changes ...func(*agent.Config, *guestconn.Config),
) *machine {
	t.Helper()

	host, folder := credentials(t)
	ready := make(chan *guestconn.Control, 1)
	made := &machine{
		folder: folder, created: func() {}, started: func() {}, asked: func() {},
		exits: make(chan int, 1), ran: make(chan error, 1), hangUp: listener.Close,
	}
	made.workload = &runtime.Workload{
		Daemon: made, Prepare: func(string) error { return nil }, Logs: folder,
	}
	config := agent.Config{
		Folder: folder, Workload: made.workload,
		Dial: func(ctx context.Context) (net.Conn, error) {
			made.dials++
			if made.dials < 3 {
				return nil, net.ErrClosed
			}

			return dial(ctx)
		},
		// The guest's own needs root, and would change this computer's.
		Network: func(context.Context, []string, capture.DialFunc) error { return nil },
		SetClock: func(now time.Time) error {
			made.seen += now.Format(time.RFC3339Nano)

			return made.failure
		},
		Save: func(grace time.Duration) error {
			made.seen += fmt.Sprint(" ", grace)

			// The lists keep what has ended.
			_ = runtime.StopContainers(folder, grace, runtime.Held{Holder: 0, Commands: nil})

			if made.hangs != nil {
				<-made.hangs
			}

			return made.failure
		},
	}

	served := guestconn.Config{
		Ready:  func(control *guestconn.Control) { ready <- control },
		Exited: func(exit guestv1.ContainerExitedParams) { made.exits <- *exit.Code },
		Ended:  func(error) {},
	}
	for _, change := range changes {
		change(&config, &served)
	}

	go func() { made.ran <- agent.Run(t.Context(), config) }()
	go func() { _ = guestconn.Serve(t.Context(), listener, host, served) }()

	made.Control = <-ready

	return made
}

// ask makes a call, and returns its result and its error.
func (m *machine) ask(t *testing.T, method string, params any) string {
	t.Helper()

	var result any

	err := m.Call(t.Context(), method, params, &result)

	return fmt.Sprint(result, err)
}

// main is the name of process 1. The others are commands.
const main = "main"

// start starts a process with a script, and returns its streams and the answer.
//
//nolint:exhaustruct_v5 // The required fields, and the streams.
func (m *machine) start(t *testing.T, name, script string) (*guestconn.Exec, string) {
	t.Helper()

	m.script = script
	streams := m.OpenExec(name)

	if name != main {
		return streams, m.ask(t, "exec", guestv1.ExecParams{
			Id: name, Command: guestv1.Command{Args: []string{"sh"}}, Tunnel: &streams.Tunnel,
		})
	}

	_ = m.create(t, nil)

	return streams, m.ask(t, "container.start", guestv1.ContainerStartParams{
		Name: name, TaskId: &name, Tunnel: &streams.Tunnel,
	})
}

// create makes the container, with the names that its programs can look up.
//
//nolint:exhaustruct_v5 // The required fields, and the names.
func (m *machine) create(t *testing.T, names *[]string) string {
	t.Helper()

	return m.ask(t, "container.create", guestv1.ContainerCreateParams{
		Name: main, Disk: "image", Digest: "sha256:" + strings.Repeat("0", 64), User: "1000",
		Hold: true, Names: names, Security: guestv1.Security{
			Exec: guestv1.TaskSecurity{Landlock: guestv1.LandlockRulesNone},
		},
	})
}

const loop = `trap "exit 7" TERM; printf ready; while :; do sleep 0.01; done`

//nolint:exhaustruct_v5 // The required fields.
func TestAgent(t *testing.T) {
	t.Parallel()

	guest, served := signIn(t), make(chan error)
	left, _ := os.ReadDir(guest.folder + "/" + shared.BootFolder)
	first, started := guest.start(t, main, loop)
	command, ran := guest.start(t, "command", "cat; exit 3")
	_, _ = command.Write([]byte("hello"))
	_ = command.CloseWrite()

	close(served) // Run doesn't say how that ended.
	checkExec(t, command, served, []byte("hello"), nil, 0, new(3))

	ready, _ := first.ReadFrame() // Process 1 now takes the signal.
	health := guest.ask(t, "health", struct{}{})
	got := strings.Join([]string{
		started, ran, string(ready.Data), fmt.Sprint(left), health[:14],
		guest.ask(t, "syncClock", guestv1.SyncClockParams{Now: "2026-01-02T03:04:05.000000006Z"}),
		guest.ask(t, "syncClock", guestv1.SyncClockParams{Now: "soon"})[:41],
		guest.ask(t, "signal", guestv1.SignalParams{Container: new(main), Signal: "TERM"}),
	}, "|")

	checkExec(t, first, served, nil, nil, 0, new(7))

	got += guest.ask(t, "shutdown", guestv1.ShutdownParams{GraceMs: new(5)}) + guest.seen

	if got != "map[started:true] <nil>|map[exec_id:command started:true] <nil>|"+
		"ready|[]|map[uptime_ms:|map[] <nil>|<nil> guest error -32602 \"invalid_params\"|map[] <nil>"+
		"map[saved:[workspace]] <nil>2026-01-02T03:04:05.000000006Z 5ms" ||
		strings.Contains(health, ":0]") || <-guest.exits != 7 || <-guest.ran != nil {
		t.Errorf("got %s, %v", got, health)
	}
}

//nolint:exhaustruct_v5 // Only the time limit.
func TestAgentFailures(t *testing.T) {
	t.Parallel()

	guest, lost, slow := signIn(t), signIn(t), signIn(t)
	guest.failure = syscall.EIO
	_ = lost.ask(t, "health", struct{}{}) // It knows that it has signed in then.
	dials := lost.dials                   // More than three on a busy machine.
	_ = lost.hangUp()
	ended := <-lost.ran

	// Run doesn't wait for a save that hangs, so that the guest powers off.
	slow.hangs = make(chan struct{})
	defer close(slow.hangs)

	limit := &guestv1.Meta{TimeoutMs: new(1)}
	late := slow.ask(t, "shutdown", guestv1.ShutdownParams{UnderscoreMeta: limit})
	got := guest.ask(t, "syncClock", map[string]string{"now": "2026-01-02T03:04:05Z"}) + "|" +
		guest.ask(t, "shutdown", struct{}{}) + "|" + fmt.Sprint(<-guest.ran)

	if got != `<nil> guest error -32603 "settimeofday_failed": "input/output error"|`+
		`<nil> guest error -32603 "save_failed": "input/output error"|shutdown: input/output error` ||
		ended == nil || lost.dials != dials || !strings.Contains(late, "deadline_exceeded") ||
		<-slow.ran == nil {
		t.Errorf("got %s, %v after %d dials, %s", got, ended, lost.dials, late)
	}
}

// What a canceled start leaves running holds its output open, and containerd
// waits for that when it deletes the process. The save doesn't, and ends it. A
// command that never reads its input doesn't hold up the save either.
func TestAgentSave(t *testing.T) {
	t.Parallel()

	for _, name := range []string{main, "canceled"} {
		guest, filled := signIn(t), error(nil)

		if name != main {
			_, _ = guest.start(t, main, loop)
			unread, _ := guest.start(t, "unread", "echo $$ >"+others+"; exec sleep 60")
			// More than the pipe and its copier take, but not more than the stream too.
			_, filled = unread.Write(make([]byte, 160<<10))
		}

		guest.started = func() {
			for data := []byte{}; len(data) == 0; { // The child lists itself.
				data, _ = os.ReadFile(guest.folder + "/" + members)
			}

			go func() { _ = guest.ask(t, "shutdown", struct{}{}) }()

			for refusal := ""; refusal != "shutting_down"; { // It has canceled the start then.
				//nolint:exhaustruct_v5 // It's never valid.
				_, err := guest.workload.Exec(t.Context(), guestv1.ExecParams{})
				refusal = fmt.Sprint(err)
			}
		}

		// With a session of its own, it doesn't get the KILL for the command.
		child := "setsid sh -c 'echo $$ >" + members + "; exec sleep 60' &"
		_, started := guest.start(t, name, child+"wait")

		err := <-guest.ran // nil once the host has the answer
		if err != nil || filled != nil || strings.Contains(started, "true") {
			t.Error(name, "got", started, err, filled)
		}
	}
}

// Without a host, Run gives up after a minute. The boot files are gone then.
func TestAgentWithoutHost(t *testing.T) {
	t.Parallel()

	_, folder := credentials(t)
	//nolint:exhaustruct_v5 // It gets no further.
	config := agent.Config{
		Folder: folder, Dial: func(context.Context) (net.Conn, error) { return nil, net.ErrClosed },
	}

	synctest.Test(t, func(t *testing.T) {
		begun := time.Now()
		late, gone := agent.Run(t.Context(), config), agent.Run(t.Context(), config)

		if time.Since(begun) != time.Minute || !errors.Is(late, net.ErrClosed) ||
			!errors.Is(gone, os.ErrNotExist) {
			t.Error("got", time.Since(begun), late, gone)
		}

		for _, name := range []string{"host.der", "client.pem", "client.key"} {
			if !strings.Contains(fmt.Sprint(gone), name) {
				t.Error("still there:", name, gone)
			}
		}
	})

	// Only the number of the last attempt is new.
	boot, _ := os.ReadDir(folder + "/" + shared.BootFolder)

	left, _ := os.ReadDir(folder)
	if len(boot) != 0 || fmt.Sprint(left) != "[d guestconn/ d job/ d others/ - sequence]" {
		t.Error("left", boot, left)
	}
}
