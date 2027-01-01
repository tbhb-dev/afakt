// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"
)

const followDelay = time.Second // Between two tries of a signal or of a record.

// mainExit passes on how the main process ended.
type mainExit struct {
	ended   chan struct{} // Closes when it has.
	code    chan int
	tried   chan struct{} // Closes after the first attempt to record the exit.
	records *recorder     // Nil without a recorder.
}

func newMainExit() mainExit {
	return mainExit{
		ended: make(
			chan struct{},
		),
		code:    make(chan int, 1),
		tried:   make(chan struct{}),
		records: nil,
	}
}

// recordMain runs session, and records in dir how the main process ended meanwhile. If
// it can't, the error has [errUnrecorded] too. records, of a workload from the
// server, also writes when the process started.
func recordMain(
	records *recorder, session func(exit mainExit, over <-chan struct{}) error,
) error {
	exit, over, kept := newMainExit(), make(chan struct{}), make(chan error, 1)
	exit.records = records

	starts := make(chan error, 1)

	if records != nil {
		go func() { starts <- records.keepStart(over) }()
	} else {
		close(starts)
	}

	go func() { kept <- exit.keep(over) }()

	err := session(exit, over)

	// A boot that failed after the workspace got its files has no patch, and says so.
	records.missPatch(os.Stderr)

	close(over) // After the guest's last report.

	return errors.Join(err, <-kept, <-starts)
}

// report takes the exit code, once, and never waits.
func (m mainExit) report(code int) {
	m.code <- code

	close(m.ended)
}

// keep records the exit code. over closes when no report can come anymore, and
// one that has come by then still counts. The error is [errUnrecorded].
func (m mainExit) keep(over <-chan struct{}) error {
	select {
	case <-m.ended:
	case <-over:
	}

	select {
	case code := <-m.code:
		if m.records == nil {
			close(m.tried)

			return nil
		}

		return keepExit(over, func() error { return m.records.recordExit(code) }, m.tried)
	default:
		return nil
	}
}

// keepExit records the main process's status with write. If that fails, such as on
// a full disk, it retries through shutdown, with one last try once over closes.
func keepExit(over <-chan struct{}, write func() error, tried chan<- struct{}) error {
	err := keepTrying(over, write, tried, func(err error) {
		slog.Error("exit status not recorded yet", "reason", err)
	})
	if err != nil {
		return fmt.Errorf("%w: %w", errUnrecorded, err)
	}

	return nil
}

// keepTrying runs write until it works, or until over closes, with one last try
// then. It closes tried after the first try, and logs each failure with report.
func keepTrying(
	over <-chan struct{}, write func() error, tried chan<- struct{}, report func(error),
) error {
	err := write()

	close(tried)

	// ast-grep-ignore: fault-handling-003 -- Workload shutdown bounds retries for the exit record.
	for err != nil {
		report(err)

		select {
		case <-over:
			return write()
		case <-time.After(followDelay):
			err = write()
		}
	}

	return nil
}
