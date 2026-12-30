// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime //nolint:testpackage // Uses the made-up containerd's types.

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/core/containers"
	"github.com/containerd/containerd/v2/pkg/cio"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/containerd/errdefs"
	"github.com/creack/pty"
	"github.com/opencontainers/runtime-spec/specs-go"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/hostconn"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/launch"
)

// first is a made-up containerd, and the process 1 of its one container, which
// ends with its program, or when a test says so.
type first struct {
	client.Task

	spec    string
	exited  chan struct{} // closes once the process has ended, and code is set
	code    uint32
	pipes   cio.IO
	input   *os.File     // for the program
	held    *os.File     // the same pipe, which containerd holds open until CloseIO or Delete
	pty     *os.File     // master of the terminal, when pipes.Config().Terminal is true
	tty     *os.File     // slave of the terminal, closed in parent once the child starts
	created bool         // NewTask spawns a sleeping process to mimic a Created task
	started bool         // Start ran, so pipes were opened by run
	begin   func() error // what Start does without a program
	program string       // for a shell. The exit code 255 gets lost

	starting  func() error                                // how Start ends once the program runs
	resize    func(context.Context, uint32, uint32) error // overrides Resize
	kill      context.CancelFunc                          // ends the program, but not what it started
	pid       int                                         // of the program
	env       []string                                    // of the program, or nil for the one of this process
	described *specs.Process                              // what the last command was made with
	records   *sync.Map                                   // the processes that aren't deleted, with their names
	// fails has what containerd answers to "kill" and "delete". With "wait", it
	// hasn't noticed the end of a process, and loses the exit status.
	fails *sync.Map
	// other makes the containers whose names start with "afakt.", if it's set.
	other func(context.Context, string, []client.NewContainerOpts) (box, error)
	// namespace ends all of the program's process group with it, as the kernel
	// does for a container with process IDs of its own.
	namespace bool
	// killed is what else happens before containerd has answered a Kill.
	killed func()
	// deletes is what else happens before a Delete.
	deletes func()
}

// errGone is containerd's answer for a process that has ended.
var errGone = errdefs.ErrNotFound.WithMessage("process already finished")

// waits is more than how often anything waits for one process.
const waits = 9

type box struct {
	client.Container

	process *first
}

//nolint:ireturn // The client's interface.
func (f *first) NewContainer(
	ctx context.Context, name string, opts ...client.NewContainerOpts,
) (client.Container, error) {
	if f.other != nil && strings.HasPrefix(name, "afakt.") {
		return f.other(ctx, name, opts)
	}

	var meta containers.Container

	for _, opt := range opts {
		err := opt(namespaces.WithNamespace(ctx, namespace), nil, &meta)
		if err != nil {
			return nil, err
		}
	}

	f.spec = string(meta.Spec.GetValue())

	return box{nil, f}, nil
}

//nolint:ireturn // The client's interface.
func (b box) NewTask(
	ctx context.Context, create cio.Creator, _ ...client.NewTaskOpts,
) (client.Task, error) {
	var err error

	b.process.pipes, err = create("main")
	if err == nil && b.process.pipes.Config().Terminal {
		b.process.pty, b.process.tty, err = pty.Open()
	}

	if err == nil && b.process.created {
		err = b.process.runCreated(context.WithoutCancel(ctx))
	}

	b.process.records = cmp.Or(b.process.records, new(sync.Map))
	b.process.records.Store(b.process, "main")

	return b.process, err
}

// Wait loses the exit code once ctx has ended, as containerd's client does. It's
// lost for a deleted process too.
func (f *first) Wait(ctx context.Context) (<-chan client.ExitStatus, error) {
	statuses := make(chan client.ExitStatus, 1)

	go func() {
		status := client.NewExitStatus(client.UnknownExitStatus, time.Time{}, io.ErrUnexpectedEOF)

		select {
		case <-ctx.Done():
		case <-f.exited:
			_, known := f.records.Load(f)
			if known && f.over() && f.code != client.UnknownExitStatus {
				status = client.NewExitStatus(f.code, time.Time{}, nil)
			}
		}

		statuses <- *status
	}()

	return statuses, nil
}

//nolint:ireturn // The client's interface.
func (f *first) Exec(
	_ context.Context, name string, described *specs.Process, create cio.Creator,
) (client.Process, error) {
	var request launch.Request

	pipes, err := create(name)
	err = errors.Join(err, json.Unmarshal([]byte(described.Args[1]), &request))
	//nolint:exhaustruct_v5 // Nothing has happened yet.
	command := &first{
		exited: make(chan struct{}), pipes: pipes, records: f.records, killed: f.killed,
		program: "cd " + request.Dir + "; " + request.Command[0], env: described.Env,
		starting: f.starting, fails: f.fails, deletes: f.deletes,
	}
	f.described = described
	f.records.Store(command, name)

	return command, err
}

func (b box) Spec(context.Context) (*oci.Spec, error) {
	spec := new(oci.Spec)

	return spec, json.Unmarshal([]byte(b.process.spec), spec) //nolint:wrapcheck // It's never one.
}

func (f *first) Start(ctx context.Context) error {
	f.started = true

	if f.begin != nil {
		return f.begin()
	}

	if path := f.pipes.Config().Stdin; path != "" {
		f.held, _ = os.OpenFile(path, os.O_RDWR, 0) //nolint:gosec // A pipe that cio made.
		f.input, _ = os.Open(path)                  //nolint:gosec // The same one.
	}

	if f.program != "" {
		err := f.run(context.WithoutCancel(ctx))
		if err != nil {
			return err
		}
	}

	if f.starting != nil {
		return f.starting()
	}

	return nil
}

func (f *first) IO() cio.IO { return f.pipes } //nolint:ireturn // The client's interface.

// Pid is 0 for a process that didn't start, as in containerd's client.
func (f *first) Pid() uint32 { return uint32(f.pid) } //nolint:gosec // It fits.

// Kill ends the program, whatever the signal.
func (f *first) Kill(_ context.Context, _ syscall.Signal, _ ...client.KillOpts) error {
	_, known := f.records.Load(f)
	if !known || f.over() {
		return errGone
	}

	err := f.fail("kill")
	if err == nil && f.kill != nil {
		f.kill()
	}

	if f.killed != nil {
		f.killed()
	}

	return err
}

// Delete refuses a process that hasn't ended.
func (f *first) Delete(context.Context, ...client.ProcessDeleteOpts) (*client.ExitStatus, error) {
	if f.deletes != nil {
		f.deletes()
	}

	if (f.kill != nil || f.pid != 0) && !f.over() {
		return nil, fmt.Errorf(
			"task must be stopped before deletion: created: %w", errdefs.ErrFailedPrecondition,
		)
	}

	err := f.fail("delete")
	if err != nil {
		return nil, err
	}

	if f.kill != nil {
		if !f.started {
			f.pipes.Cancel()
		}

		f.pipes.Wait() // As containerd's shim, but without its limit of 10 seconds.
	}

	// Like containerd's shim, it holds the input open until now. Without a reader, the
	// client's writer would wait in a system call, where a test's fake clock stops.
	for _, file := range []*os.File{f.tty, f.pty, f.held} {
		if file != nil {
			_ = file.Close()
		}
	}

	f.pipes.Cancel()
	f.records.Delete(f)

	return nil, f.pipes.Close() //nolint:wrapcheck // Nothing reads it.
}

func (f *first) CloseIO(context.Context, ...client.IOCloserOpts) error {
	return f.held.Close()
}

// Resize calls resize, sets the terminal's size, or waits for a silent runtime.
func (f *first) Resize(ctx context.Context, width, height uint32) error {
	if f.resize != nil {
		return f.resize(ctx, width, height)
	}

	if f.pty != nil {
		//nolint:gosec // The schema limits both to 65,535.
		size := &pty.Winsize{Rows: uint16(height), Cols: uint16(width), X: 0, Y: 0}

		return pty.Setsize(f.pty, size) //nolint:wrapcheck // As containerd's client does.
	}

	<-ctx.Done()

	return ctx.Err()
}

// fail is containerd's error for a call.
func (f *first) fail(name string) error {
	value, _ := f.fails.Load(name)
	err, _ := value.(error)

	return err
}

// over reports whether containerd knows that the process has ended.
func (f *first) over() bool {
	select {
	case <-f.exited:
		return f.fail("wait") == nil
	default:
		return false
	}
}

// runCreated starts a sleeping process in its own session to mimic a Created
// task with a nonzero PID before Start runs.
func (f *first) runCreated(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	child := exec.CommandContext(ctx, "/bin/sleep", "60")
	child.SysProcAttr = &syscall.SysProcAttr{Setsid: true} //nolint:exhaustruct_v5 // Only this.

	err := child.Start()
	if err != nil {
		cancel()

		return err //nolint:wrapcheck // As it is.
	}

	f.pid, f.kill = child.Process.Pid, cancel

	go func() {
		_ = child.Wait()
		f.exit(uint32(child.ProcessState.ExitCode())) //nolint:gosec // -1 after a signal.
	}()

	return nil
}

// run starts the program as runc does, in a session and a process group of its
// own. So a signal to that group never reaches the test.
func (f *first) run(ctx context.Context) error {
	ctx, f.kill = context.WithCancel(ctx)

	// As containerd's shim, it has the pipes before the program starts.
	out, _ := os.OpenFile(f.pipes.Config().Stdout, os.O_WRONLY, 0)
	errs, _ := os.OpenFile(f.pipes.Config().Stderr, os.O_WRONLY, 0)

	child := exec.CommandContext(ctx, "/bin/sh", "-c", f.program) //nolint:gosec // The test's own.
	child.Stdout, child.Stderr = out, errs
	child.Env = f.env
	child.SysProcAttr = &syscall.SysProcAttr{Setsid: true} //nolint:exhaustruct_v5 // Only this.

	if f.pty != nil {
		child.Stdin, child.Stdout, child.Stderr = f.tty, f.tty, f.tty
		child.SysProcAttr.Setctty = true
	} else if f.input != nil {
		child.Stdin = f.input
	}

	err := child.Start()
	if err != nil {
		return err //nolint:wrapcheck // As it is.
	}

	f.pid = child.Process.Pid

	copied := make(chan struct{})

	if f.pty != nil {
		_ = f.tty.Close()
		f.tty = nil

		go func() {
			defer close(copied)

			_, _ = io.Copy(out, f.pty)
		}()

		if f.input != nil {
			go func() { _, _ = io.Copy(f.pty, f.input) }()
		}
	} else {
		close(copied)
	}

	go func() {
		_ = child.Wait()

		// Setsid made the group's ID the child's. A group of 1 or less would be all
		// processes of this account.
		if f.namespace && child.Process.Pid > 1 {
			_ = syscall.Kill(-child.Process.Pid, syscall.SIGKILL)
		}

		<-copied

		_, _ = out.Close(), errs.Close()

		if f.input != nil {
			_ = f.input.Close()
		}

		f.exit(uint32(child.ProcessState.ExitCode())) //nolint:gosec // -1 after a signal.
	}()

	return nil
}

func (f *first) exit(code uint32) {
	f.code = code
	close(f.exited)
}

const (
	command = `{"name":"main","disk":"image","user":"run","hold":false,"tty":false,"stdin":false,
		"args":["make"],"working_dir":"/src","image_env":["HOME=/image"],"env":["A=spec"],
		"security":{"main":{"landlock":"launch"},"exec":{"landlock":"none"}}}`
	held = `{"name":"main","disk":"image","user":"0","hold":true,"tty":false,"stdin":false,
		"security":{"exec":{"landlock":"wide"}}}`
)

// workload is one on a made-up containerd, and where its end is reported.
func workload(t *testing.T) (*Workload, *first, chan guestv1.ContainerExitedParams) {
	t.Helper()

	//nolint:exhaustruct_v5 // Nothing has happened yet.
	daemon := &first{
		exited: make(chan struct{}), records: new(sync.Map), fails: new(sync.Map),
	}
	ended := make(chan guestv1.ContainerExitedParams, 1)

	root := t.TempDir()
	run := []byte("run:x:1000:1000::/home/run:/bin/sh\n")

	err := errors.Join(os.Mkdir(root+"/etc", 0o700), os.WriteFile(root+"/etc/passwd", run, private))
	if err != nil {
		t.Fatal(err)
	}

	//nolint:exhaustruct_v5 // The rest is the workload's own state.
	return &Workload{
		Daemon: daemon, Root: root, Prepare: func(string) error { return nil },
		Exited: func(params guestv1.ContainerExitedParams) { ended <- params },
	}, daemon, ended
}

// call makes one call, and returns its result and its error as text.
//
//nolint:ireturn // The caller's own type.
func call[P, R any](
	t *testing.T, function func(context.Context, P) (R, error), params string,
) (R, string) {
	t.Helper()

	var request P

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel() // As after the answer.

	err := json.Unmarshal([]byte(params), &request)
	result, failed := function(ctx, request)

	return result, fmt.Sprint(errors.Join(err, failed))
}

func TestContainer(t *testing.T) {
	t.Parallel()

	subject, daemon, ended := workload(t)
	_, early := call(t, subject.ContainerStart, `{"name":"main"}`)
	got := []string{early} //nolint:prealloc // It grows as the calls are made.

	for _, params := range []string{
		strings.Replace(command, `"run"`, `"nobody"`, 1),
		command, command, held,
	} {
		_, refusal := call(t, subject.ContainerCreate, params)
		got = append(got, refusal)
	}

	for _, part := range []string{
		`/.afakt/bin/afakt-launch","{\"dir\":\"/src\",\"command\":[\"make\"],\"landlock\"`,
		`\"rules\":\"launch\",\"home\":\"/home/run\"`, `"A=spec"`, `"HOME=/home/run"`,
		`"user":{"uid":1000,`, `"capabilities":{}`,
	} {
		if !strings.Contains(daemon.spec, part) {
			t.Error("the spec lacks", part, daemon.spec)
		}
	}

	_, noTerminal := call(
		t, subject.ContainerStart, `{"name":"main","tty_size":{"width":80,"height":24}}`,
	)
	started, failed := call(t, subject.ContainerStart, `{"name":"main","task_id":"one"}`)

	daemon.exit(127) // A missing program.

	exit := <-ended
	again, repeated := call(t, subject.ContainerStart, `{"name":"main","task_id":"one"}`)
	_, changed := call(t, subject.ContainerStart, `{"name":"main"}`)
	got = append(got, noTerminal, failed, repeated, changed)

	if !slices.Equal(got, []string{
		"no_such_container", "unknown_user",
		"<nil>", "<nil>", "container_exists", //nolint:goconst // What each call returned.
		"no_terminal", "<nil>", "<nil>", startedOnce,
	}) || !started.Started || again.Started || exit.Code == nil || *exit.Code != 127 {
		t.Fatal(got, started, again, exit)
	}
}

func TestContainerStreams(t *testing.T) {
	t.Parallel()

	subject, daemon, _ := workload(t)
	_, _ = call(t, subject.ContainerCreate, command)

	if strings.Contains(daemon.spec, `"terminal":true`) || strings.Contains(daemon.spec, `"TERM=`) {
		t.Errorf("unexpected terminal or TERM in %s", daemon.spec)
	}

	for _, field := range []string{`"tty":true`, `"stdin":true`} {
		subject, daemon, _ := workload(t)
		params := strings.Replace(command, field[:len(field)-5]+":false", field, 1)
		_, created := call(t, subject.ContainerCreate, params)
		_, refusal := call(t, subject.ContainerStart, `{"name":"main"}`)

		hasTerm := strings.Contains(daemon.spec, `\"terminal\":true`) &&
			strings.Contains(daemon.spec, `"terminal":true`)
		if created != worked || refusal != "tunnel_required" || (field == `"tty":true`) != hasTerm {
			t.Errorf("%s: created %s, start %s, spec %s", field, created, refusal, daemon.spec)
		}
	}
}

func TestHeldContainerStops(t *testing.T) {
	t.Parallel()

	subject, daemon, ended := workload(t)
	_, created := call(t, subject.ContainerCreate, held)
	_, started := call(t, subject.ContainerStart, `{"name":"main"}`)
	stopped := subject.Stop(t.Context()) // It doesn't end or await process 1.
	_, create := call(t, subject.ContainerCreate, held)
	_, start := call(t, subject.ContainerStart, `{"name":"main"}`)

	if !strings.Contains(daemon.spec, `["/.afakt/bin/catatonit","-P"]`) ||
		!strings.Contains(daemon.spec, `"user":{"uid":1000,"gid":1000,`) ||
		!slices.Equal([]string{created, started, create, start},
			[]string{"<nil>", "<nil>", "shutting_down", "shutting_down"}) ||
		stopped != nil || len(ended) != 0 {
		t.Fatal(daemon.spec, created, started, create, start, stopped)
	}
}

// runTwo starts a command that goes on, and returns it. The other one has ended, and
// its output keeps it among the tasks.
func runTwo(t *testing.T, subject *Workload) *running {
	t.Helper()

	const detached = `while [ -d %s ]; do sleep 0.01; done & exit 0` // It holds the output open.

	_, live := call(t, subject.Exec, fmt.Sprintf(request, "a", "exec sleep 60"))
	behind := fmt.Sprintf(detached, t.TempDir())
	_, over := call(t, subject.Exec, fmt.Sprintf(request, "b", behind))

	busy, left := subject.tasks["a"], subject.tasks["b"]
	if live+over != "<nil><nil>" || busy == nil || left == nil {
		panic(live + over) // nilaway doesn't see that t.Fatal ends the test.
	}

	<-left.ended

	return busy
}

// Held has process 1 of a running held container, and the commands whose first
// process runs, and nothing else.
func TestHeld(t *testing.T) {
	t.Parallel()

	for _, hold := range []bool{true, false} {
		subject, daemon, ended := workload(t)
		subject.Logs, daemon.program = t.TempDir(), "exec sleep 60"
		subject.Serve = func(string, guestv1.ExecTunnel, *hostconn.Task) error { return nil }
		main := strings.Replace(command, "/src", "/usr", 1)
		params := map[bool]string{true: held, false: main}[hold]

		_, _ = call(t, subject.ContainerCreate, params)
		before := subject.Held()
		_, started := call(t, subject.ContainerStart, `{"name":"main"}`)
		alone := subject.Held()

		if started != "<nil>" {
			t.Fatal(started)
		}

		busy := runTwo(t, subject)

		got := make([]Held, 0, 5)
		got = append(got, before, alone, subject.Held())
		busy.settled = make(chan struct{}) // As for a start that Stop has just waited for.
		stopped := subject.Stop(t.Context())

		// A failed start whose process containerd still deletes.
		failed := new(running)
		failed.failed, failed.ended = io.EOF, make(chan struct{})

		subject.mu.Lock()
		subject.tasks["c"] = failed
		subject.mu.Unlock()

		got = append(got, subject.Held())

		daemon.kill()
		<-ended

		got = append(got, subject.Held())
		process, _ := busy.Process.(*first)
		process.kill()

		var none, one, both Held
		if hold {
			one.Holder = daemon.pid
			both = Held{Holder: daemon.pid, Commands: []int{process.pid}}
		}

		want := []Held{none, one, both, both, none}
		if stopped != nil || daemon.pid <= 1 || process.pid <= 1 || !reflect.DeepEqual(got, want) {
			t.Error("held", hold, "got", got, "want", want, stopped)
		}
	}
}
