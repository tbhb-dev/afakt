// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime //nolint:testpackage // Replaces containerd with a made-up one.

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/pkg/cio"
	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/opencontainers/runtime-spec/specs-go"

	"go.tbhb.dev/afakt/internal/guest/rpc"
)

// shim is the other side of a command's pipes.
type shim struct {
	in, out, errs *os.File
	inputEnded    chan struct{} // Closes once containerd is told.
	exited        chan client.ExitStatus
}

func (s shim) exit(code uint32) { s.exited <- *client.NewExitStatus(code, time.Time{}, nil) }

// containerd is a made-up one. It's the container and its task, and its one
// command at a time runs behave.
type containerd struct {
	client.Container

	spec    oci.Spec
	behave  func(shim)
	process *specs.Process // what the last command was started with
	deleted chan struct{}
}

func (c *containerd) Spec(context.Context) (*oci.Spec, error) { return &c.spec, nil }

//nolint:ireturn // The client's interface.
func (c *containerd) Task(context.Context, cio.Attach) (client.Task, error) {
	return mainTask{nil, c}, nil
}

type mainTask struct {
	client.Task

	daemon *containerd
}

//nolint:ireturn // The client's interface.
func (m mainTask) Exec(
	_ context.Context, id string, described *specs.Process, create cio.Creator,
) (client.Process, error) {
	pipes, err := create(id)
	m.daemon.process = described

	return &process{nil, m.daemon, pipes, shim{
		in: nil, out: nil, errs: nil,
		inputEnded: make(chan struct{}), exited: make(chan client.ExitStatus, 1),
	}}, err
}

type process struct {
	client.Process

	daemon *containerd
	io     cio.IO
	shim   shim
}

func (p *process) Wait(
	context.Context,
) (<-chan client.ExitStatus, error) {
	return p.shim.exited, nil
}

func (p *process) Start(context.Context) error {
	open := func(path string, flags int) *os.File {
		file, _ := os.OpenFile(path, flags, 0) //nolint:gosec // A pipe that containerd made.

		return file // A failure shows as missing input or output.
	}

	go func() {
		paths, side := p.io.Config(), p.shim
		side.in = open(paths.Stdin, os.O_RDONLY)
		side.out, side.errs = open(paths.Stdout, os.O_WRONLY), open(paths.Stderr, os.O_WRONLY)

		p.daemon.behave(side)
	}()

	return nil
}

func (p *process) CloseIO(context.Context, ...client.IOCloserOpts) error {
	close(p.shim.inputEnded)

	return nil
}

func (p *process) IO() cio.IO { return p.io } //nolint:ireturn // The client's interface.

func (p *process) Delete(
	context.Context, ...client.ProcessDeleteOpts,
) (*client.ExitStatus, error) {
	p.io.Cancel()
	p.io.Wait()
	_ = p.io.Close()

	p.daemon.deleted <- struct{}{}

	return nil, nil //nolint:nilnil // Nothing reads it.
}

// run starts a command, and returns its input and its log.
func run(t *testing.T, dir string, daemon *containerd) (io.WriteCloser, *os.File) {
	t.Helper()

	var (
		req     rpc.Request
		logbook events
		err     error
	)

	req.ID, req.Command.Args = "one", []string{"cat"}
	logbook.file, err = os.CreateTemp(dir, "log")
	log, readErr := os.Open(logbook.file.Name())
	input, startErr := startCommand(
		t.Context(), daemon, req, dir, &logbook, make(chan struct{}), func() error { return nil },
	)

	err = errors.Join(err, readErr, startErr)
	if err != nil || input == nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test.
	}

	return input, log
}

// logged reads a command's log up to its exit status.
func logged(t *testing.T, log *os.File) string {
	t.Helper()

	var got strings.Builder

	defer func() { _ = log.Close() }()

	for {
		frame, err := nextEvent(log)
		if err != nil {
			t.Fatal(err)
		}

		got.WriteString(frame.Kind + "=" + string(frame.Data) + ";")

		if frame.Kind == "exit" {
			return got.String()
		}
	}
}

func made(t *testing.T, behave func(shim)) *containerd {
	t.Helper()

	daemon := new(containerd)
	daemon.behave, daemon.deleted = behave, make(chan struct{}, 1000)
	daemon.spec.Root = &specs.Root{Path: t.TempDir(), Readonly: false}
	daemon.spec.Process = new(specs.Process)
	daemon.spec.Process.Cwd = "/src"
	daemon.spec.Process.Env = []string{"PATH=/bin", "HOME=/image"} // The entry below wins.

	etc := filepath.Join(daemon.spec.Root.Path, "etc")
	passwd := []byte("run:x:1000:1000::/home/run:/bin/sh\n")

	err := errors.Join(os.Mkdir(etc, 0o700), os.WriteFile(etc+"/passwd", passwd, private))
	if err != nil {
		t.Fatal(err)
	}

	return daemon
}

func TestCommand(t *testing.T) {
	t.Parallel()

	later, written := make(chan struct{}), make(chan error)
	daemon := made(t, func(side shim) {
		data, _ := io.ReadAll(side.in)
		<-side.inputEnded
		_, _ = side.out.Write(data)
		_, _ = side.errs.WriteString("oops")
		side.exit(3)

		<-later // A child of the command still holds its output.

		_, err := side.out.Write(make([]byte, 1<<20))
		_ = side.out.Close()

		written <- err
	})
	begun := time.Now()
	input, log := run(t, t.TempDir(), daemon)

	_, err := input.Write([]byte("hello"))
	if err != nil {
		t.Fatal(err)
	}

	_ = input.Close()

	got := logged(t, log) // The two streams are read at once.
	if !strings.Contains(got, "stdout=hello;") || !strings.HasSuffix(got, "exit=3;") ||
		time.Since(begun) < outputWait || len(daemon.deleted) != 0 {
		t.Fatal(got, time.Since(begun))
	}

	close(later)

	err = <-written
	if err != nil {
		t.Fatal("a child can't write anymore:", err)
	}

	<-daemon.deleted

	described(t, daemon.process)
}

// described checks what a command was started with.
func described(t *testing.T, process *specs.Process) {
	t.Helper()

	command := `/.afakt/bin/afakt-launch {"dir":"/src","command":["cat"]}`

	if strings.Join(process.Args, " ") != command || process.Cwd != "/" ||
		process.User.UID != 1000 || process.User.GID != 1000 || !process.NoNewPrivileges ||
		process.Capabilities == nil || len(process.Capabilities.Bounding) != 0 ||
		strings.Join(process.Env, " ") != "PATH=/bin HOME=/home/run" {
		t.Fatal(process.Args, process.Env, process.User, process.Capabilities)
	}
}

func TestCommandsKeepNoFilesOpen(t *testing.T) {
	t.Parallel()

	daemon := made(t, func(side shim) {
		_, _, _ = side.in.Close(), side.out.Close(), side.errs.Close()
		side.exit(0)
	})
	dir := t.TempDir() // Holds the logs and the pipes.

	const commands = 1000

	for range commands {
		_, log := run(t, dir, daemon)
		logged(t, log)
	}

	for range commands {
		<-daemon.deleted
	}

	descriptors, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Fatal(err)
	}

	for _, descriptor := range descriptors {
		target, _ := os.Readlink(filepath.Join("/proc/self/fd", descriptor.Name()))
		if strings.HasPrefix(target, dir) {
			t.Fatal("left open:", target)
		}
	}
}
