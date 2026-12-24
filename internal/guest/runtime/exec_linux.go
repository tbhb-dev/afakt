// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"slices"
	"time"

	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/pkg/cio"
	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/opencontainers/runtime-spec/specs-go"

	passwd "github.com/moby/sys/user"

	"go.tbhb.dev/afakt/internal/guest/launch"
	"go.tbhb.dev/afakt/internal/guest/rpc"
)

const (
	launcher = "/.afakt/bin/afakt-launch"
	// outputWait is how long the rest of a command's output is read after its
	// first process has ended. What it left running can hold the output open.
	outputWait = time.Second
)

var errID, errEnded = errors.New("invalid exec ID"), errors.New("the command has ended")

// Exec starts a command in the main container once, and replays its log.
func Exec(conn net.Conn, req rpc.Request) error {
	if req.ID == "" || !filepath.IsLocal(req.ID) || filepath.Base(req.ID) != req.ID {
		return errID
	}

	return execute(conn, req, "/run/exec-"+req.ID+".events", execJob)
}

func execJob(
	req rpc.Request, logbook *events, done chan<- struct{},
) (io.WriteCloser, error) {
	daemon, err := connect()
	if err != nil {
		return nil, err
	}

	var input io.WriteCloser

	ctx := context.Background()

	container, err := daemon.LoadContainer(ctx, job)
	if err == nil {
		input, err = startCommand(ctx, container, req, "", logbook, done, daemon.Close)
	}

	if err != nil {
		_ = daemon.Close()

		return nil, fmt.Errorf("start the command: %w", err)
	}

	return input, nil
}

// startCommand has containerd start the launcher beside process 1, and logs
// what becomes of it. The pipes to it go in fifos, or in containerd's own folder
// when that's empty. release runs once the command has ended.
//
//nolint:wrapcheck // execJob adds what was being done.
func startCommand(
	ctx context.Context, container client.Container, req rpc.Request, fifos string,
	logbook *events, done chan<- struct{}, release func() error,
) (io.WriteCloser, error) {
	spec, err := container.Spec(ctx)
	if err != nil {
		return nil, err
	}

	description, err := commandProcess(ctx, spec, req)
	if err != nil {
		return nil, err
	}

	main, err := container.Task(ctx, nil)
	if err != nil {
		return nil, err
	}

	var process client.Process

	reader, writer := io.Pipe()
	input := endInput{reader, func() { _ = process.CloseIO(ctx, client.WithStdinCloser) }}

	streams := []cio.Opt{
		cio.WithStreams(input, output{logbook, "stdout"}, output{logbook, "stderr"}),
		cio.WithFIFODir(fifos),
	}
	if req.TTY {
		streams = append(streams, cio.WithTerminal)
	}

	process, err = main.Exec(ctx, req.ID, description, cio.NewCreator(streams...))
	if err != nil {
		_ = reader.Close() // Nothing reads more input.

		return nil, err
	}

	exited, err := process.Wait(ctx)
	if err == nil {
		err = process.Start(ctx)
	}

	if err != nil {
		_ = reader.Close()
		_, _ = process.Delete(ctx)

		return nil, err
	}

	go awaitCommand(ctx, process, reader, exited, logbook, done, release)

	return writer, nil
}

// awaitCommand logs the command's exit status, deletes its process, and then
// calls release.
func awaitCommand(
	ctx context.Context, process client.Process, reader *io.PipeReader,
	exited <-chan client.ExitStatus, logbook *events, done chan<- struct{}, release func() error,
) {
	defer func() { _ = release() }()

	status := <-exited

	_ = reader.CloseWithError(errEnded) // Nothing reads more input.

	drained := make(chan struct{})

	go func() { defer close(drained); process.IO().Wait() }()

	select {
	case <-drained:
	case <-time.After(outputWait):
	}

	logExit(int(status.ExitCode()), logbook, done)

	// Deleting the process closes its output, so it waits for what still
	// holds that. The container's end does so at the latest.
	<-drained

	_, _ = process.Delete(ctx)
}

// commandProcess describes the launcher, which becomes the command. It has the
// limits of the container's spec. runc enters no folder from a request: the
// launcher does, with the command's user and rights.
func commandProcess(ctx context.Context, spec *oci.Spec, req rpc.Request) (*specs.Process, error) {
	process := *spec.Process

	argument, err := json.Marshal(launch.Request{
		Dir: cmp.Or(req.Command.Dir, process.Cwd), Command: req.Command.Args, Landlock: nil,
	})
	if err != nil {
		return nil, fmt.Errorf("describe the command: %w", err)
	}

	account := uint32(user)
	// Only the host's own step that prepares the workspace runs as root. It
	// keeps the container's capabilities.
	if req.Root {
		account = rootID
	} else {
		process.Capabilities = &specs.LinuxCapabilities{
			Bounding: nil, Effective: nil, Inheritable: nil, Permitted: nil, Ambient: nil,
		}
	}

	process.Args = []string{launcher, string(argument)}
	process.Cwd = "/"
	process.NoNewPrivileges = true
	process.User = specs.User{
		UID: account, GID: account, AdditionalGids: []uint32{account}, Umask: nil, Username: "",
	}
	process.Terminal = req.TTY
	process.ConsoleSize = nil

	if size := req.Command.Size; req.TTY && size != nil {
		process.ConsoleSize = &specs.Box{Height: uint(size.Rows), Width: uint(size.Columns)}
	}

	env := slices.Concat([]string{"HOME=" + homeFolder(spec.Root.Path, account)}, req.Command.Env)

	process.Env = slices.Clone(process.Env)
	replace := oci.WithEnv(env)

	err = replace(ctx, nil, nil, &oci.Spec{Process: &process}) //nolint:exhaustruct_v5 // Env only.
	if err != nil {
		return nil, fmt.Errorf("set the environment: %w", err)
	}

	return &process, nil
}

// homeFolder is the home of a user in the image at root, or "/". HOME is always
// set, because runc reads the image's passwd file without it, however big that
// is.
func homeFolder(root string, account uint32) string {
	own := func(entry passwd.User) bool { return entry.Uid == int(account) }

	entry, _ := oci.UserFromPath(root, own) // empty without one

	return cmp.Or(entry.Home, "/")
}
