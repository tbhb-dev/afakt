// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package watchdog looks at the server on this computer once, keeps what it saw, and
// has a server that hangs restarted.
package watchdog

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go.tbhb.dev/afakt/internal/domain/watchdog"
)

// The service manager gives a server some seconds to end, and then ends it by force. A
// check has a minute in all.
const restartLimit = 40 * time.Second

// A request for a stack dump ends early enough for the next check to count as the third
// miss in a row. Until then, the server has time to write the dump.
const dumpLimit, missesBeforeDump = 10 * time.Second, 2

var errOther = errors.New("the process that hangs isn't the service's")

// Server is what a check asks about the server, and about the process that answers for it.
type Server interface {
	// Ask returns the ID of the process that answers for the server, or 0. It also
	// reports whether the server's port is closed, which one that hangs keeps open.
	Ask(ctx context.Context) (pid int, closed bool)
	// Identity tells a running process apart from a later one with the same ID.
	Identity(ctx context.Context, pid int) (string, error)
	// Paused reports whether a signal or a debugger has stopped the process.
	Paused(ctx context.Context, pid int) bool
}

// Service is what a check needs from the system's service manager.
type Service interface {
	// Process returns the ID of the service's process, or 0 if none runs.
	Process(ctx context.Context, name string) (int, error)
	// RequestDump asks the process with this ID for a stack dump, if it's the service's.
	RequestDump(ctx context.Context, name string, pid int) error
	// Restart ends the service's process, and starts a new one.
	Restart(ctx context.Context, name string) error
}

// RecordFile keeps what one check leaves for the next one. A canceled context stops none
// of its methods, because the record has to be right even when the time is up.
type RecordFile interface {
	// Lock takes the record for this check. While another check has it, the error is
	// [watchdog.ErrBusy].
	Lock(ctx context.Context) error
	// Unlock lets the next check have the record.
	Unlock(ctx context.Context)
	// Load returns the last check's record, or an empty one if there was no check. The
	// error for a damaged one is a [*watchdog.RecordError].
	Load(ctx context.Context) (watchdog.Record, error)
	// Save replaces the record. If it fails, the earlier one is still there, and the
	// error is a [*watchdog.RecordError].
	Save(ctx context.Context, record watchdog.Record) error
}

// Dumps are the stack dumps of the server.
type Dumps interface {
	// Newest returns the name of the last one after since, or "".
	Newest(ctx context.Context, since time.Time) string
}

// Check is one look at the server.
type Check struct {
	Name    string // The server's, in the service manager.
	Server  Server
	Service Service
	Record  RecordFile
	Dumps   Dumps
	Log     *slog.Logger
}

// Run compares the server with the record that the last check left, and leaves a new
// one. If the server hangs, it asks for a stack dump, and then has the server restarted,
// at most once an hour. While another check runs, it does nothing.
func (c Check) Run(ctx context.Context) error {
	err := c.Record.Lock(ctx)
	if errors.Is(err, watchdog.ErrBusy) {
		return nil
	}

	if err != nil {
		return errors.Join(err)
	}

	defer c.Record.Unlock(ctx)

	last, err := c.recall(ctx)
	if err != nil {
		return err
	}

	next := c.look(ctx, last)

	// A check that a signal cut short says nothing about the server.
	err = ctx.Err()
	if err != nil {
		return fmt.Errorf("check the server: %w", err)
	}

	// Before the restart, so that no failure can lead to a second one within the hour.
	err = c.Record.Save(ctx, next)
	if err != nil {
		if next.State == watchdog.Restarted {
			next = next.NotRestarted(last)
		}

		c.Log.WarnContext(ctx, "couldn't save the record", "event", "record-not-saved",
			"afakt.server.state", string(next.State), "process.pid", next.PID,
			"error", reason(err))

		return errors.Join(err)
	}

	c.requestDump(ctx, next)

	if next.State == watchdog.Restarted {
		// Logs don't contain paths, so this names the option that has it.
		c.Log.WarnContext(ctx, "the server hangs", "event", "server-hung",
			"process.pid", next.PID, "afakt.server.answered_at", next.AnsweredAt,
			"afakt.server.dump", cmp.Or(c.Dumps.Newest(ctx, next.AnsweredAt), "missing"),
			"afakt.server.dump_folder", "the one in --folder")

		next, err = c.restart(ctx, last, next)
	}

	// After a restart that failed, nobody knows what the server does.
	if err == nil || next.State != watchdog.Restarted {
		c.report(ctx, last, next)
	}

	return err
}

// recall returns the record that the last check left, or a new one.
func (c Check) recall(ctx context.Context) (watchdog.Record, error) {
	last, err := c.Record.Load(ctx)

	failure, ok := errors.AsType[*watchdog.RecordError](err)
	if !ok || !failure.Damaged {
		return last, errors.Join(err)
	}

	c.Log.WarnContext(ctx, "the record is damaged, so this check starts a new one",
		"event", "record-damaged", "error", failure.Reason)

	// The damaged one can have some of the fields. The last restart may be a moment ago.
	var none watchdog.Record

	none.RestartedAt = time.Now().UTC()

	return none, nil
}

// reason is what a log may say about a failure of the records. The error names files.
func reason(err error) string {
	failure, ok := errors.AsType[*watchdog.RecordError](err)
	if !ok {
		return "unknown"
	}

	return failure.Reason
}

func (c Check) look(ctx context.Context, record watchdog.Record) watchdog.Record {
	seen := watchdog.Silent

	answered, closed := c.Server.Ask(ctx)
	pid := cmp.Or(answered, record.PID)

	identity, err := c.Server.Identity(ctx, pid)

	switch {
	case err != nil, answered == 0 && (closed || identity != record.Process):
		// It ended, and a new one may be starting. A server that never answered is
		// down too, because its record has no process. One that has closed its port is
		// about to end. It may still save something, so it mustn't count as silent.
		seen = watchdog.Down
	case answered > 0:
		record.PID, record.Process = pid, identity
		seen = watchdog.Answers
	case c.Server.Paused(ctx, pid):
		seen = watchdog.Paused
	}

	return record.Next(seen, time.Now().UTC())
}

// requestDump asks a server that has missed two checks for a stack dump. If that fails,
// only the log says so, because the restart has to come anyway.
func (c Check) requestDump(ctx context.Context, now watchdog.Record) {
	if now.State != watchdog.Silent || now.Misses != missesBeforeDump {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, dumpLimit)
	defer cancel()

	err := c.checkProcess(ctx, now.PID)
	if err == nil {
		err = c.Service.RequestDump(ctx, c.Name, now.PID)
	}

	// ast-grep-ignore: fault-handling-002 -- The restart has to come, with or without a stack dump.
	if err != nil {
		c.Log.WarnContext(ctx, "couldn't ask the server for a stack dump",
			"event", "dump-request-failed", "process.pid", now.PID, "error", err)
	} else {
		c.Log.InfoContext(ctx, "asked the server for a stack dump",
			"event", "dump-requested", "process.pid", now.PID)
	}
}

// restart restarts the service, but only if its process is the one that hangs: that
// one may have ended since, and the service manager may have started another. It
// returns the record that it leaves.
func (c Check) restart(
	ctx context.Context, last, next watchdog.Record,
) (watchdog.Record, error) {
	ctx, cancel := context.WithTimeout(ctx, restartLimit)
	defer cancel()

	err := c.checkProcess(ctx, next.PID)
	if err != nil {
		next = next.NotRestarted(last)
		err = errors.Join(err, c.Record.Save(ctx, next))
	} else {
		err = c.Service.Restart(ctx, c.Name)
	}

	if err != nil {
		return next, fmt.Errorf("restart the server: %w", err)
	}

	return next, nil
}

// checkProcess fails unless the service's process is the one that stopped answering.
func (c Check) checkProcess(ctx context.Context, pid int) error {
	current, err := c.Service.Process(ctx, c.Name)
	if err == nil && current != pid {
		err = fmt.Errorf("%w: %d, and not %d", errOther, pid, current)
	}

	return err
}

func (c Check) report(ctx context.Context, last, next watchdog.Record) {
	if next.State != last.State {
		level := slog.LevelWarn
		if next.State == watchdog.Answers {
			level = slog.LevelInfo
		}

		c.Log.Log(ctx, level, "the server's state changed",
			"event", "server-"+string(next.State),
			"afakt.server.previous_state", string(last.State),
			"process.pid", next.PID,
			"afakt.server.answered_at", next.AnsweredAt)
	}
}
