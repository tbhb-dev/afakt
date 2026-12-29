// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strconv"
	"time"

	"go.tbhb.dev/afakt/internal/support/atomicfile"
)

const followDelay = time.Second // Between two tries of a signal or of a record.

// mainExit passes on how the main process ended.
type mainExit struct {
	ended   chan struct{} // Closes when it has.
	code    chan int
	tried   chan struct{} // Closes after the first attempt to record the exit.
	records *recorder     // Nil for a local workload.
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
	dir string, records *recorder, session func(exit mainExit, over <-chan struct{}) error,
) error {
	exit, over, kept := newMainExit(), make(chan struct{}), make(chan error, 1)
	exit.records = records

	starts := make(chan error, 1)

	if records != nil {
		go func() { starts <- records.keepStart(over) }()
	} else {
		close(starts)
	}

	go func() { kept <- exit.keep(over, dir) }()

	err := session(exit, over)

	close(over) // After the guest's last report.

	return errors.Join(err, <-kept, <-starts)
}

// report takes the exit code, once, and never waits.
func (m mainExit) report(code int) {
	m.code <- code

	close(m.ended)
}

// keep records the exit code in dir. over closes when no report can come anymore,
// and one that has come by then still counts. The error is [errUnrecorded].
func (m mainExit) keep(over <-chan struct{}, dir string) error {
	select {
	case <-m.ended:
	case <-over:
	}

	select {
	case code := <-m.code:
		write := func() error { return recordExit(dir, code) }
		if m.records != nil {
			write = func() error { return m.records.recordExit(code) }
		}

		return keepExit(over, write, m.tried)
	default:
		return nil
	}
}

// keepExit records the main process's status with write. If that fails, such as on
// a full disk, it retries through shutdown, with one last try once over closes.
func keepExit(over <-chan struct{}, write func() error, tried chan<- struct{}) error {
	err := keepTrying(over, write, tried, func(err error) {
		slog.Error("exit status not recorded yet", "reason", err) // The log is on the same disk.
	})
	if err != nil {
		return fmt.Errorf("%w: %w", errUnrecorded, err)
	}

	return nil
}

// keepTrying calls write until it works, or until its last try once over closes,
// whose error it returns. failed hears the first error, and tried closes after
// the first try.
func keepTrying(
	over <-chan struct{}, write func() error, tried chan<- struct{}, failed func(error),
) error {
	// ast-grep-ignore: fault-handling-003 -- Retries the exit record while running, with one last try at shutdown.
	for logged, last := false, false; ; logged = true {
		err := write()

		if !logged {
			close(tried)
		}

		if err == nil || last {
			return errors.Join(err)
		}

		if !logged {
			failed(err)
		}

		select {
		case <-over:
			last = true
		case <-time.After(followDelay):
		}
	}
}

// recordExit records the exit status of a local workload so that it lasts.
func recordExit(dir string, status int) error {
	var writer atomicfile.Writer

	path := filepath.Join(dir, exitedRecord)

	return errors.Join(writer.Record(path, []byte(strconv.Itoa(status))))
}
