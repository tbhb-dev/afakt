// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package watchdog looks at the server on this computer once, keeps what it saw, and
// has a server that hangs restarted.
package watchdog

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/stackdump"
	"go.tbhb.dev/afakt/internal/domain/watchdog"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
	"go.tbhb.dev/afakt/internal/support/process"
)

// The server has this long to answer /healthz, with at most this many bytes.
const timeout, maxAnswer = 5 * time.Second, 4 << 10

// The service manager gives a server some seconds to end, and then ends it by force. A
// check has a minute in all.
const restartLimit = 40 * time.Second

// A request for a stack dump ends early enough for the next check to count as the third
// miss in a row. Until then, the server has time to write the dump.
const dumpLimit, missesBeforeDump = 10 * time.Second, 2

// A check logs far fewer lines than this. Once it's done, a slow reader has this long to
// take them.
const mostLines, lastLines = 16, time.Second

var (
	errEmpty = errors.New("it has no state")
	errUsage = errors.New("it needs --service, --address and --folder, and nothing else")
	errOther = errors.New("the process that hangs isn't the service's")
)

// Tells the errortype analyzer that syscall.Errno is compared by value.
var _ error = syscall.Errno(0)

// Services is what a check needs from the system's service manager.
type Services interface {
	// Process returns the ID of the service's process, or 0 if none runs.
	Process(ctx context.Context, name string) (int, error)
	// Restart ends the service's process, and starts a new one.
	Restart(ctx context.Context, name string) error
	// Signal sends the signal to the process with this ID, if it's the service's.
	Signal(ctx context.Context, name string, pid int, signal os.Signal) error
}

// lines is a log that never waits for its reader, because the restart mustn't either. It
// drops what doesn't fit.
type lines chan []byte

func (l lines) Write(line []byte) (int, error) {
	select {
	case l <- bytes.Clone(line):
	default:
	}

	return len(line), nil
}

// follow passes the lines on to out until the caller calls what it returns. That waits for
// the last ones, but not for long.
func (l lines) follow(out io.Writer) func() {
	written := make(chan struct{})

	go func() {
		defer close(written)

		for line := range l {
			_, _ = out.Write(line) // Nowhere is left to report it.
		}
	}()

	return func() {
		close(l)

		select {
		case <-written:
		case <-time.After(lastLines): // Nobody reads a pipe that's full.
		}
	}
}

// Run does one check. It compares the server with the record that the last check
// left in the folder, and leaves a new one. If the server hangs, it asks for a stack
// dump, which it expects in the same folder, and then has services restart it, at most
// once an hour. Its log goes to stderr, and nothing waits for somebody to read it. While
// another check runs, it does nothing.
func Run(ctx context.Context, args []string, stderr io.Writer, services Services) error {
	flags := flag.NewFlagSet("afakt-watchdog", flag.ContinueOnError)
	flags.SetOutput(io.Discard) // The caller reports the error.

	service := flags.String("service", "", "the server's name in the service manager")
	folder := flags.String("folder", "", "the folder of the record")

	var server netip.AddrPort

	flags.TextVar(&server, "address", server, "the server's IP address and port")

	err := flags.Parse(args)
	if err != nil {
		return fmt.Errorf("read the options: %w", err)
	}

	if *service == "" || *folder == "" || !server.IsValid() || flags.NArg() > 0 {
		return errUsage
	}

	entries := make(lines, mostLines)
	defer entries.follow(stderr)()

	log := slog.New(slog.NewJSONHandler(entries, nil)).With("service", "watchdog")

	path := filepath.Join(*folder, "watchdog.json")

	err = atomicfile.Create(path + ".lock")
	if err != nil {
		return err //nolint:wrapcheck // Has the path.
	}

	lock, err := host.New().TryLock(path+".lock", files.Exclusive)
	if err != nil {
		if errors.Is(err, files.ErrLocked) {
			return nil
		}

		return err //nolint:wrapcheck // Has the path.
	}

	defer func() { _ = lock.Unlock() }()

	removeLeftovers(*folder)

	return check(ctx, log, server, path, services, *service)
}

// removeLeftovers deletes the new records of checks that ended halfway. Another
// program, such as the server, may still write a file that's less than an hour old.
func removeLeftovers(folder string) {
	paths, _ := filepath.Glob(filepath.Join(folder, ".new-*"))
	for _, path := range paths {
		info, err := os.Lstat(path)
		if err == nil && time.Since(info.ModTime()) > time.Hour {
			_ = os.Remove(path)
		}
	}
}

func check(
	ctx context.Context, log *slog.Logger, server netip.AddrPort, path string,
	services Services, service string,
) error {
	last, err := recall(ctx, log, path)
	if err != nil {
		return err
	}

	next := look(ctx, server, last)

	// A check that a signal cut short says nothing about the server.
	err = ctx.Err()
	if err != nil {
		return fmt.Errorf("check the server: %w", err)
	}

	// Before the restart, so that no failure can lead to a second one within the hour.
	err = write(path, next)
	if err != nil {
		if next.State == watchdog.Restarted {
			next = next.NotRestarted(last)
		}

		// The write error names files. Only log a reason that contains no path.
		reason := "file replacement failed"
		if errors.Is(err, io.ErrShortWrite) {
			reason = io.ErrShortWrite.Error()
		}

		if errno, ok := errors.AsType[syscall.Errno](err); ok {
			reason = errno.Error()
		}

		log.WarnContext(ctx, "couldn't save the record", "event", "record-not-saved",
			"afakt.server.state", string(next.State), "process.pid", next.PID, "error", reason)

		return err
	}

	requestDump(ctx, log, services, service, next)

	if next.State == watchdog.Restarted {
		// Logs don't contain paths, so this names the option that has it.
		dump := cmp.Or(stackdump.Newest(filepath.Dir(path), next.AnsweredAt), "missing")
		log.WarnContext(ctx, "the server hangs", "event", "server-hung", "process.pid", next.PID,
			"afakt.server.answered_at", next.AnsweredAt,
			"afakt.server.dump", dump, "afakt.server.dump_folder", "the one in --folder")

		next, err = restart(ctx, services, service, path, last, next)
	}

	// After a restart that failed, nobody knows what the server does.
	if err == nil || next.State != watchdog.Restarted {
		report(ctx, log, last, next)
	}

	return err
}

// recall returns the record that the last check left, or a new one.
func recall(ctx context.Context, log *slog.Logger, path string) (watchdog.Record, error) {
	var last, none watchdog.Record

	data, err := os.ReadFile(path) //nolint:gosec // The caller chose the folder.
	if errors.Is(err, os.ErrNotExist) {
		return none, nil
	}

	if err != nil {
		return none, fmt.Errorf("read the record: %w", err)
	}

	err = json.Unmarshal(data, &last)
	if err == nil && last.State == "" { // Such as null, which is no error.
		err = errEmpty
	}

	if err == nil {
		return last, nil
	}

	log.WarnContext(ctx, "the record is damaged, so this check starts a new one",
		"event", "record-damaged", "error", err)

	// The damaged one can have some of the fields. The last restart may be a moment ago.
	none.RestartedAt = time.Now().UTC()

	return none, nil
}

func report(ctx context.Context, log *slog.Logger, last, next watchdog.Record) {
	if next.State != last.State {
		level := slog.LevelWarn
		if next.State == watchdog.Answers {
			level = slog.LevelInfo
		}

		log.Log(ctx, level, "the server's state changed",
			"event", "server-"+string(next.State),
			"afakt.server.previous_state", string(last.State),
			"process.pid", next.PID,
			"afakt.server.answered_at", next.AnsweredAt)
	}
}

func write(path string, record watchdog.Record) error {
	data, _ := json.Marshal(record) //nolint:errchkjson // Only strings, numbers and times.

	err := atomicfile.Replace(path, data)
	if err != nil {
		return fmt.Errorf("write the record: %w", err)
	}

	return nil
}

// requestDump asks a server that has missed two checks for a stack dump. If that fails,
// only the log says so, because the restart has to come anyway.
func requestDump(
	ctx context.Context, log *slog.Logger, services Services, service string, now watchdog.Record,
) {
	if now.State != watchdog.Silent || now.Misses != missesBeforeDump {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, dumpLimit)
	defer cancel()

	err := checkProcess(ctx, services, service, now.PID)
	if err == nil {
		err = services.Signal(ctx, service, now.PID, syscall.SIGQUIT)
	}

	// ast-grep-ignore: fault-handling-002 -- The restart has to come, with or without a stack dump.
	if err != nil {
		log.WarnContext(ctx, "couldn't ask the server for a stack dump",
			"event", "dump-request-failed", "process.pid", now.PID, "error", err)
	} else {
		log.InfoContext(ctx, "asked the server for a stack dump",
			"event", "dump-requested", "process.pid", now.PID)
	}
}

// checkProcess fails unless the service's process is the one that stopped answering.
func checkProcess(ctx context.Context, services Services, service string, pid int) error {
	current, err := services.Process(ctx, service)
	if err == nil && current != pid {
		err = fmt.Errorf("%w: %d, and not %d", errOther, pid, current)
	}

	return err
}

// restart restarts the service, but only if its process is the one that hangs: that
// one may have ended since, and the service manager may have started another. It
// returns the record that it leaves.
func restart(
	ctx context.Context, services Services, service, path string, last, next watchdog.Record,
) (watchdog.Record, error) {
	ctx, cancel := context.WithTimeout(ctx, restartLimit)
	defer cancel()

	err := checkProcess(ctx, services, service, next.PID)
	if err != nil {
		next = next.NotRestarted(last)
		err = errors.Join(err, write(path, next))
	} else {
		err = services.Restart(ctx, service)
	}

	if err != nil {
		return next, fmt.Errorf("restart the server: %w", err)
	}

	return next, nil
}

func look(ctx context.Context, server netip.AddrPort, record watchdog.Record) watchdog.Record {
	seen := watchdog.Silent

	answered, closed := ask(ctx, server)
	pid := cmp.Or(answered, record.PID)

	identity, err := process.Identity(pid)

	switch {
	case err != nil, answered == 0 && (closed || identity != record.Process):
		// It ended, and a new one may be starting. A server that never answered is
		// down too, because its record has no process. One that has closed its port is
		// about to end. It may still save something, so it mustn't count as silent.
		seen = watchdog.Down
	case answered > 0:
		record.PID, record.Process = pid, identity
		seen = watchdog.Answers
	case paused(ctx, pid):
		seen = watchdog.Paused
	}

	return record.Next(seen, time.Now().UTC())
}

// ask returns the ID of the process that answers for the server, or 0. It also reports
// whether the port is closed. The port of a server that hangs is still open, because the
// system takes its connections. With too many of them, it resets new ones.
//
//nolint:forbidigo // A probe with a limit of 5 seconds. Silence is what it looks for.
func ask(ctx context.Context, server netip.AddrPort) (int, bool) {
	//nolint:exhaustruct_v5 // Go's defaults for the rest.
	client := http.Client{
		Timeout:   timeout,
		Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"http://"+server.String()+"/healthz", nil)
	if err != nil {
		return 0, false
	}

	response, err := client.Do(request)
	if err != nil {
		return 0, errors.Is(err, syscall.ECONNREFUSED)
	}
	defer func() { _ = response.Body.Close() }()

	// A newer server can send more fields, and it doesn't hang.
	var answer struct {
		PID int `json:"pid"`
	}

	err = json.NewDecoder(io.LimitReader(response.Body, maxAnswer)).Decode(&answer)
	if err != nil || response.StatusCode != http.StatusOK {
		return 0, false
	}

	return max(answer.PID, 0), false
}

// paused reports whether a signal or a debugger has stopped the process. Without
// ps, as on Windows, none counts as stopped.
func paused(ctx context.Context, pid int) bool {
	//nolint:gosec // A fixed program and a number.
	state, err := exec.CommandContext(ctx, "ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()

	return err == nil && bytes.ContainsAny(state, "TtX")
}
