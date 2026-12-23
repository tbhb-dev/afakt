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
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/pkg/cio"
	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/creack/pty"
	"github.com/opencontainers/runtime-spec/specs-go"
	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/guest/rpc"
)

// Root is the folder that the workload's container starts on. It has to hold the
// image before [Execute] runs the container.
const Root = "/var/lib/image/rootfs"

const (
	socket       = "/run/containerd/containerd.sock"
	namespace    = "default" // The one that ctr uses, which exec still runs.
	job          = "job"
	startLimit   = 15 * time.Second
	eventPoll    = 10 * time.Millisecond
	startPoll    = 50 * time.Millisecond
	private      = 0o600
	user, rootID = 1000, 0
)

var errID = errors.New("invalid exec ID")

func connect() (*client.Client, error) {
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

	daemon, err := connect()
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

// jobSpec describes the main container, whose process 1 is the request's command.
// The request's environment and folder are the image's.
func jobSpec(req rpc.Request) []oci.SpecOpts {
	bind := func(source, dest string) specs.Mount {
		return specs.Mount{
			Source: source, Destination: dest, Type: "bind", Options: []string{"rbind", "rw"},
			UIDMappings: nil, GIDMappings: nil,
		}
	}

	mounts := []specs.Mount{
		bind("/work/workspace", "/workspace"),
		bind("/work/result", "/result"),
	}
	if req.Docker {
		mounts = append(mounts, bind("/run/docker.sock", "/var/run/docker.sock"))
	}

	account := uint32(user)
	if req.Root {
		account = rootID
	}

	host, _ := os.Hostname()

	return []oci.SpecOpts{
		oci.WithDefaultSpec(), oci.WithDefaultUnixDevices, oci.WithRootFSPath(Root),
		oci.WithDefaultPathEnv, // For an image that sets no PATH.
		oci.WithEnv(append([]string{"HOSTNAME=" + host}, req.Command.Env...)),
		oci.WithProcessArgs(req.Command.Args...),
		oci.WithProcessCwd(cmp.Or(req.Command.Dir, "/")),
		oci.WithUIDGID(account, account),
		oci.WithAdditionalGIDs(fmt.Sprintf("%d:%d", account, account)),
		oci.WithHostNamespace(specs.NetworkNamespace),
		oci.WithHostHostsFile, oci.WithHostResolvconf, oci.WithMounts(mounts),
	}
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
//nolint:wrapcheck // Execute's caller names the call, and each error says what failed.
func runJob(
	req rpc.Request, logbook *events, done chan<- struct{},
) (_ io.WriteCloser, err error) {
	daemon, err := connect()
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

	task, err = container.NewTask(ctx, cio.NewCreator(
		cio.WithStreams(input, output{logbook, "stdout"}, output{logbook, "stderr"}),
	))
	if err != nil {
		return nil, err
	}

	exited, err := task.Wait(ctx)
	if err != nil {
		return nil, err
	}

	err = task.Start(ctx)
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
}
type output struct {
	log  *events
	kind string
}

func (w output) Write(data []byte) (int, error) {
	logbook := w.log
	logbook.mu.Lock()
	defer logbook.mu.Unlock()

	err := rpc.Send(logbook.file, rpc.Frame{Kind: w.kind, Data: data, Offset: logbook.offset})
	if err != nil {
		return 0, fmt.Errorf("write task event: %w", err)
	}

	logbook.offset++

	return len(data), nil
}

func command(req rpc.Request) *exec.Cmd {
	args := []string{"tasks", "exec", "--exec-id", req.ID}

	account := "1000:1000"
	if req.Root {
		account = "0:0"
	}

	args = append(args, "--user", account)
	if req.TTY {
		args = append(args, "--tty")
	}

	if req.Command.Dir != "" {
		args = append(args, "--cwd", req.Command.Dir)
	}

	for _, v := range req.Command.Env {
		args = append(args, "--env", v)
	}

	args = append(args, job)

	return exec.CommandContext( //nolint:gosec // Workload argv follows the job ID.
		context.Background(),
		"ctr",
		append(
			args,
			req.Command.Args...,
		)...,
	)
}

// start runs cmd and logs its events. done closes once cmd has ended.
func start(
	cmd *exec.Cmd, req rpc.Request, logbook *events, done chan<- struct{},
) (io.WriteCloser, error) {
	out := output{logbook, "stdout"}

	if req.TTY {
		var size *pty.Winsize

		if initial := req.Command.Size; initial != nil {
			size = &pty.Winsize{Rows: initial.Rows, Cols: initial.Columns, X: 0, Y: 0}
		}

		terminal, err := pty.StartWithSize(cmd, size)
		if err != nil {
			return nil, fmt.Errorf("start terminal: %w", err)
		}

		go func() { _, _ = io.Copy(out, terminal); _ = terminal.Close(); finish(cmd, logbook, done) }()

		return terminal, nil
	}

	cmd.Stdout = out
	cmd.Stderr = output{logbook, "stderr"}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("open stdin: %w", err)
	}

	err = cmd.Start()
	if err != nil {
		return nil, fmt.Errorf("start task: %w", err)
	}

	go finish(cmd, logbook, done)

	return stdin, nil
}

func finish(cmd *exec.Cmd, logbook *events, done chan<- struct{}) {
	_ = cmd.Wait()
	logExit(cmd.ProcessState.ExitCode(), logbook, done)
}

func logExit(code int, logbook *events, done chan<- struct{}) {
	defer close(done)

	_, _ = output{logbook, "exit"}.Write([]byte(strconv.Itoa(code)))
	_ = logbook.file.Close()
}

// closeInput ends a command's input once the command has started, because ctr
// drops an end that arrives earlier. CONT does nothing to a running command,
// and ctr can deliver it only once the command exists. done closes if ctr ends
// first.
func closeInput(
	input io.Closer, signal func(rpc.Request) error, req rpc.Request, done <-chan struct{},
) {
	req.Signal = "CONT"

	for signal(req) != nil {
		select {
		case <-done:
			_ = input.Close()

			return
		case <-time.After(startPoll):
		}
	}

	_ = input.Close()
}

// begin starts the main container, or a command beside it.
func begin(
	req rpc.Request, run bool, logbook *events, done chan<- struct{},
) (io.WriteCloser, error) {
	if run {
		return runJob(req, logbook, done)
	}

	return start(command(req), req, logbook, done)
}

// feed copies the caller's input to a task, and ends it after that.
func feed(
	conn net.Conn, input io.WriteCloser, req rpc.Request, run bool, done <-chan struct{},
) {
	rpc.Input(conn, input)

	switch {
	case req.TTY:
	case run:
		_ = input.Close() // The container has started, so it can't miss the end.
	default:
		closeInput(input, Signal, req, done)
	}
}

// Execute starts a task once and replays its log from the requested offset.
func Execute(conn net.Conn, req rpc.Request, run bool) error {
	path := "/run/job.events"

	if !run {
		if req.ID == "" || !filepath.IsLocal(req.ID) || filepath.Base(req.ID) != req.ID {
			return errID
		}

		path = "/run/exec-" + req.ID + ".events"
	}

	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, private)
	switch {
	case err == nil:
		var log events

		log.file = file
		done := make(chan struct{})

		input, startErr := begin(req, run, &log, done)
		if startErr != nil {
			_ = file.Close()
			_ = os.Remove(path)

			return startErr
		}

		go feed(conn, input, req, run, done)
	case !errors.Is(err, os.ErrExist):
		return fmt.Errorf("create task log: %w", err)
	}

	return replay(conn, path, req.Offset)
}

func replay(conn net.Conn, path string, offset uint64) error {
	reader, err := os.Open(path) //nolint:gosec // Execute restricts IDs to a single local filename.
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
