// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/pkg/cio"
	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/containerd/errdefs"
	"github.com/opencontainers/runtime-spec/specs-go"
	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/guest/rpc"
)

// Root is the folder that the workload's container starts on. It has to hold the
// image before [Run] runs the container.
const Root = "/var/lib/image/rootfs"

const (
	socket       = "/run/containerd/containerd.sock"
	namespace    = "default"
	job          = "job"
	startLimit   = 15 * time.Second
	eventPoll    = 10 * time.Millisecond
	startPoll    = 50 * time.Millisecond
	private      = 0o600
	user, rootID = 1000, 0
	// ownFolder holds what a container gets from afakt: its programs, and the
	// certificate of the workload's authority. The container has all of it,
	// read-only, so that nobody in it can move a part.
	ownFolder = "/usr/lib/afakt/container"
)

// Connect makes a client of the guest's containerd, for its one namespace.
func Connect() (*client.Client, error) {
	daemon, err := client.New(socket, client.WithDefaultNamespace(namespace))
	if err != nil {
		return nil, fmt.Errorf("connect to containerd: %w", err)
	}

	return daemon, nil
}

// Ready waits for containerd to listen.
func Ready() error {
	for deadline := time.Now().Add(startLimit); ; time.Sleep(startPoll) {
		_, err := os.Stat(socket)
		if err == nil || time.Now().After(deadline) {
			return errors.Join(err)
		}
	}
}

// Signal targets the main task or a single named exec.
func Signal(req rpc.Request) error {
	number := unix.SignalNum("SIG" + string(req.Signal))
	if number == 0 {
		return fmt.Errorf("signal %q: %w", req.Signal, syscall.EINVAL)
	}

	daemon, err := Connect()
	if err != nil {
		return err
	}
	defer func() { _ = daemon.Close() }()

	ctx := context.Background()

	container, err := daemon.LoadContainer(ctx, job)
	if err != nil {
		return fmt.Errorf("signal: %w", err)
	}

	task, err := container.Task(ctx, nil)
	if err != nil {
		return fmt.Errorf("signal: %w", err)
	}

	var target []client.KillOpts
	if req.ID != "" {
		target = append(target, client.WithKillExecID(req.ID))
	}

	err = task.Kill(ctx, number, target...)
	if err != nil {
		return fmt.Errorf("signal: %w", err)
	}

	return nil
}

// containerSpec is what every main container has: the image's files at root, the
// workload's folders, and the guest's network. docker adds its socket.
func containerSpec(root string, docker bool) []oci.SpecOpts {
	bind := func(source, dest string) specs.Mount {
		return specs.Mount{
			Source: source, Destination: dest, Type: "bind", Options: []string{"rbind", "rw"},
			UIDMappings: nil, GIDMappings: nil,
		}
	}

	mounts := []specs.Mount{
		bind("/work/workspace", "/workspace"),
		bind("/work/result", "/result"),
		{
			Source: ownFolder, Destination: inContainer, Type: "bind",
			Options: []string{"rbind", "ro", "nosuid", "nodev"}, UIDMappings: nil, GIDMappings: nil,
		},
	}
	if docker {
		mounts = append(mounts, bind("/run/docker.sock", "/var/run/docker.sock"))
	}

	return []oci.SpecOpts{
		oci.WithDefaultSpec(), oci.WithDefaultUnixDevices, oci.WithRootFSPath(root),
		oci.WithDefaultPathEnv, // For an image that sets no PATH.
		oci.WithHostNamespace(specs.NetworkNamespace),
		oci.WithHostHostsFile, oci.WithHostResolvconf, oci.WithMounts(mounts),
		limitMemory,
	}
}

// jobSpec describes the main container, whose process 1 is the request's command.
// The request's environment and folder are the image's.
func jobSpec(req rpc.Request) []oci.SpecOpts {
	account := uint32(user)
	if req.Root {
		account = rootID
	}

	host, _ := os.Hostname()

	return append(
		containerSpec(Root, req.Docker),
		oci.WithEnv(append([]string{"HOSTNAME=" + host}, req.Command.Env...)),
		oci.WithProcessArgs(req.Command.Args...),
		oci.WithProcessCwd(cmp.Or(req.Command.Dir, "/")),
		oci.WithUIDGID(account, account),
		oci.WithAdditionalGIDs(fmt.Sprintf("%d:%d", account, account)),
	)
}

// startTask creates process 1 of a container and starts it. The channel gets its
// exit status, also after ctx has ended. After an error, the process has ended,
// and at most the pipes are left.
//
//nolint:ireturn,wrapcheck // The client's interface. The callers say what failed.
func startTask(
	ctx context.Context, container client.Container, creator cio.Creator,
) (client.Task, <-chan client.ExitStatus, error) {
	lasting := context.WithoutCancel(ctx) // containerd would clean up beside the caller.

	task, err := container.NewTask(lasting, creator)
	if err != nil {
		return nil, nil, err
	}

	exited, err := begin(ctx, task)
	if err != nil {
		_, _ = task.Delete(lasting)
	}

	return task, exited, err
}

// begin starts a process that containerd has made. The channel gets its exit
// status, also after ctx has ended. After an error, the process has ended, or
// the error is errLingers too.
//
// The start itself runs to its end, and ctx only counts before and after it.
// Cut off, it could still launch the process after the kill.
//
//nolint:nonamedreturns,wrapcheck // The error decides on the kill. The callers say what failed.
func begin(
	ctx context.Context, process client.Process,
) (exited <-chan client.ExitStatus, err error) {
	lasting := context.WithoutCancel(ctx)
	waiting, stop := context.WithCancel(lasting)

	defer func() {
		if err != nil {
			lingers := kill(waiting, process)
			if lingers != nil {
				err = fmt.Errorf("%w; %w: %w", err, errLingers, lingers)
			}

			stop() // A process that never ran has no end to wait for.
		}
	}()

	exited, err = process.Wait(waiting)

	err = cmp.Or(err, ctx.Err())
	if err == nil {
		err = cmp.Or(process.Start(lasting), ctx.Err())
	}

	return exited, err
}

// kill ends a process whose start failed, and waits for its end. It can be
// repeated. After an error, the process may still run. containerd's own
// WithProcessKill hides that the wait failed.
//
//nolint:wrapcheck // The callers say what failed.
func kill(ctx context.Context, process client.Process) error {
	if process.Pid() == 0 { // It never ran, and the signal would go to another process.
		return nil
	}

	exited, err := process.Wait(ctx)
	if err != nil {
		return err
	}

	err = process.Kill(ctx, syscall.SIGKILL, client.WithKillAll)
	ended := errdefs.IsNotFound(err)

	if err != nil && !ended {
		return err
	}

	status := <-exited

	if ended { // The wait finds nothing either if the process is deleted already.
		return ctx.Err()
	}

	return status.Error()
}

// endInput tells containerd that the input has ended, because its shim holds the
// pipe to the process open.
type endInput struct {
	io.Reader

	end func()
}

func (input endInput) Read(data []byte) (int, error) {
	count, err := input.Reader.Read(data)
	if errors.Is(err, io.EOF) {
		input.end()
	}

	return count, err //nolint:wrapcheck // The copier looks for io.EOF.
}

// runJob starts the container and logs its events. done closes once it has ended.
//
//nolint:wrapcheck // Run's caller names the call, and each error says what failed.
func runJob(
	req rpc.Request, logbook *events, done chan<- struct{},
) (_ io.WriteCloser, err error) {
	daemon, err := Connect()
	if err != nil {
		return nil, err
	}

	defer func() {
		if err != nil {
			_ = daemon.Close()
		}
	}()

	ctx := context.Background()

	container, err := daemon.NewContainer(ctx, job, client.WithNewSpec(jobSpec(req)...))
	if err != nil {
		return nil, err
	}

	var task client.Task

	reader, writer := io.Pipe()
	input := endInput{reader, func() { _ = task.CloseIO(ctx, client.WithStdinCloser) }}

	task, exited, err := startTask(ctx, container, cio.NewCreator(
		cio.WithStreams(input, output{logbook, "stdout"}, output{logbook, "stderr"}),
	))
	if err != nil {
		return nil, err
	}

	go func() {
		defer func() { _ = daemon.Close() }()

		status := <-exited

		task.IO().Wait() // The output precedes the status.
		logExit(int(status.ExitCode()), logbook, done)
	}()

	return writer, nil
}

type events struct {
	mu     sync.Mutex
	file   *os.File
	offset uint64
	closed bool
}
type output struct {
	log  *events
	kind string
}

func (w output) Write(data []byte) (int, error) {
	logbook := w.log
	logbook.mu.Lock()
	defer logbook.mu.Unlock()

	// What a command left running prints after its exit status is discarded.
	if logbook.closed {
		return len(data), nil
	}

	err := rpc.Send(logbook.file, rpc.Frame{Kind: w.kind, Data: data, Offset: logbook.offset})
	if err != nil {
		return 0, fmt.Errorf("write task event: %w", err)
	}

	logbook.offset++

	return len(data), nil
}

func logExit(code int, logbook *events, done chan<- struct{}) {
	defer close(done)

	_, _ = output{logbook, "exit"}.Write([]byte(strconv.Itoa(code)))

	logbook.mu.Lock()
	defer logbook.mu.Unlock()

	logbook.closed = true
	_ = logbook.file.Close()
}

// feed copies the caller's input to a task, and ends it after that. The task has
// started, so it can't miss the end. A terminal's input has none.
func feed(conn net.Conn, input io.WriteCloser, req rpc.Request) {
	rpc.Input(conn, input)

	if !req.TTY {
		_ = input.Close()
	}
}

// starter starts a task and logs its events. done closes once it has ended.
type starter func(rpc.Request, *events, chan<- struct{}) (io.WriteCloser, error)

// Run starts the main container once, and replays its log.
func Run(conn net.Conn, req rpc.Request) error {
	return execute(conn, req, "/run/job.events", runJob)
}

// execute starts a task unless its log at path exists, and replays the log from
// the requested offset.
func execute(conn net.Conn, req rpc.Request, path string, start starter) error {
	//nolint:gosec // Exec restricts IDs to a single local filename.
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, private)
	switch {
	case err == nil:
		var log events

		log.file = file
		done := make(chan struct{})

		input, startErr := start(req, &log, done)
		if startErr != nil {
			_ = file.Close()
			_ = os.Remove(path)

			return startErr
		}

		go feed(conn, input, req)
	case !errors.Is(err, os.ErrExist):
		return fmt.Errorf("create task log: %w", err)
	}

	return replay(conn, path, req.Offset)
}

func replay(conn net.Conn, path string, offset uint64) error {
	reader, err := os.Open(path) //nolint:gosec // Exec restricts IDs to a single local filename.
	if err != nil {
		return fmt.Errorf("open task log: %w", err)
	}
	defer func() { _ = reader.Close() }()

	for {
		frame, err := nextEvent(reader)
		if err != nil {
			return err
		}

		if frame.Offset < offset {
			continue
		}

		err = rpc.Send(conn, frame)
		if err != nil {
			return fmt.Errorf("send event: %w", err)
		}

		if frame.Kind == "exit" {
			return nil
		}
	}
}

func nextEvent(reader *os.File) (rpc.Frame, error) {
	for {
		pos, err := reader.Seek(0, io.SeekCurrent)
		if err != nil {
			return rpc.Frame{}, fmt.Errorf("locate event: %w", err)
		}

		frame, err := rpc.Read(reader)
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			_, err = reader.Seek(pos, io.SeekStart)
			if err != nil {
				return rpc.Frame{}, fmt.Errorf("retry partial event: %w", err)
			}

			time.Sleep(eventPoll)

			continue
		}

		if err != nil {
			return rpc.Frame{}, fmt.Errorf("decode task log: %w", err)
		}

		return frame, nil
	}
}
