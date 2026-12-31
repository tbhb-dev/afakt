// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package exec

import (
	"context"
	"errors"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverfailure"
	"go.tbhb.dev/afakt/internal/platform/errs"
)

// watcher waits for the end of one launch.
type watcher struct {
	launch      string
	ahead, next string // What a failed wait says, and the command in it.
	// failures counts the reads in a row that failed, the first of them at since.
	failures int
	since    time.Time
}

// wait reads the launch until it has ended, and shows it. It tries a failed read again,
// within a limit on the reads in a row and on their time.
func wait(ctx context.Context, server Server, request Request, launch string) error {
	pause := request.Pause
	if pause <= 0 {
		pause = defaultPause
	}

	next := request.Streams.Invocation() + " agent result " + launch
	watch := &watcher{
		launch: launch, next: next, failures: 0, since: time.Time{},
		ahead: "The agent of the launch " + launch + " may still run. Read its result: " + next,
	}

	for {
		limited, cancel := context.WithTimeout(ctx, readLimit)
		result, ended, err := request.Ops.Read(limited, server, launch)

		cancel()

		if err == nil && ended {
			return request.Ops.Show(request.Streams, result)
		}

		if ctx.Err() != nil {
			return watch.stopped()
		}

		err = watch.judge(err, time.Now())
		if err != nil {
			return err
		}

		if !sleep(ctx, pause) {
			return watch.stopped()
		}
	}
}

func (w *watcher) stopped() error {
	return &interruptedError{message: "Stopped waiting. " + w.ahead, hint: w.next}
}

// judge returns the end of the wait after a read that failed with err at now, or nil if
// the wait goes on.
func (w *watcher) judge(err error, now time.Time) error {
	if err == nil {
		w.failures = 0

		return nil
	}

	if w.failures == 0 {
		w.since = now
	}

	w.failures++

	if retryable(err) && w.failures < maxFailures && now.Sub(w.since) < maxOutage {
		return nil
	}

	return endedEarly(err, w.ahead, w.next)
}

// sleep waits for pause, and says whether ctx is still good then.
func sleep(ctx context.Context, pause time.Duration) bool {
	timer := time.NewTimer(pause)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func retryable(err error) bool {
	marked, ok := errors.AsType[interface {
		error
		Retryable() bool
	}](err)

	return ok && marked.Retryable()
}

// endedEarly is a failed wait, which says that the agent may still run.
func endedEarly(err error, ahead, next string) error {
	coded, ok := errors.AsType[*errs.CodeError](err)
	if !ok {
		return &hintedError{
			err: cli.NewCodeError("server-unanswered",
				"The afakt server didn't answer in time. "+ahead),
			hint: next,
		}
	}

	said := strings.TrimSuffix(coded.Message, ".") + ". " + ahead

	return &hintedError{err: serverfailure.Restate(err, said), hint: next}
}
