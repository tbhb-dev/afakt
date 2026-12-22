// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime

import (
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
	"time"

	"github.com/creack/pty"

	"go.tbhb.dev/afakt/internal/guest/rpc"
)

const mirror = "127.0.0.1:29174/"

const (
	socketPoll = 50 * time.Millisecond
	eventPoll  = 10 * time.Millisecond
	startPoll  = 50 * time.Millisecond
	private    = 0o600
)

var errID = errors.New("invalid exec ID")

// Ensure pulls an image through the local mirror bridge.
func Ensure(image string) error {
	for range 300 {
		_, err := os.Stat("/run/containerd/containerd.sock")
		if err == nil {
			break
		}

		time.Sleep(socketPoll)
	}

	return ctr("images", "pull", "--local", "--plain-http", mirror+image)
}

func ctr(args ...string) error {
	//nolint:gosec // The command and all subcommands are fixed by the guest.
	cmd := exec.CommandContext(context.Background(), "ctr", args...)

	b, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("ctr: %.2048s: %w", b, err)
	}

	return nil
}

// Signal targets the main task or a single named exec.
func Signal(req rpc.Request) error {
	args := []string{"tasks", "kill", "--signal", "SIG" + string(req.Signal)}
	if req.ID != "" {
		args = append(args, "--exec-id", req.ID)
	}

	return ctr(append(args, "job")...)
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

func command(req rpc.Request, run bool) *exec.Cmd {
	args := []string{"tasks", "exec", "--exec-id", req.ID}
	if run {
		args = []string{
			"run",
			"--net-host",
			"--mount",
			"type=bind,src=/work/workspace,dst=/workspace,options=rbind:rw",
			"--mount",
			"type=bind,src=/work/result,dst=/result,options=rbind:rw",
		}
		if req.Docker {
			args = append(
				args,
				"--mount",
				"type=bind,src=/run/docker.sock,dst=/var/run/docker.sock,options=bind:rw",
			)
		}
	}

	user := "1000:1000"
	if req.Root {
		user = "0:0"
	}

	args = append(args, "--user", user)
	if req.TTY {
		args = append(args, "--tty")
	}

	if req.Command.Dir != "" {
		args = append(args, "--cwd", req.Command.Dir)
	}

	for _, v := range req.Command.Env {
		args = append(args, "--env", v)
	}

	if run {
		args = append(args, mirror+req.Image)
	}

	args = append(args, "job")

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
	defer close(done)

	_ = cmd.Wait()
	_, _ = output{logbook, "exit"}.Write([]byte(strconv.Itoa(cmd.ProcessState.ExitCode())))
	_ = logbook.file.Close()
}

// closeInput ends a command's input once the command has started, because ctr
// drops an end that arrives earlier. CONT does nothing to a running command,
// and ctr can deliver it only once the command exists. done closes if ctr ends
// first.
func closeInput(input io.Closer, req rpc.Request, run bool, done <-chan struct{}) {
	req.Signal = "CONT"
	if run {
		req.ID = "" // The main task has no exec ID.
	}

	for Signal(req) != nil {
		select {
		case <-done:
			_ = input.Close()

			return
		case <-time.After(startPoll):
		}
	}

	_ = input.Close()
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

		input, startErr := start(command(req, run), req, &log, done)
		if startErr != nil {
			_ = file.Close()
			_ = os.Remove(path)

			return startErr
		}

		go func() {
			rpc.Input(conn, input)

			if !req.TTY {
				closeInput(input, req, run, done)
			}
		}()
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
