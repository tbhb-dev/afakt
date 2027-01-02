// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"go.tbhb.dev/afakt/internal/support/faults"
)

// endReason finds at the end of a supervisor's log why the workload ended. It
// returns nil if someone asked for the end, or if there's no log or no reason.
func endReason(log *os.File) error {
	info, err := log.Stat()
	if err != nil {
		return nil //nolint:nilerr // A log that nobody can read has no reason.
	}

	start := max(0, info.Size()-reasonLog)
	data, _ := io.ReadAll(io.NewSectionReader(log, start, reasonLog))

	var reason error

	for line := range strings.Lines(string(data)) {
		_, why, found := strings.Cut(line, errEnded.Error()+": ")
		if found {
			reason = fmt.Errorf("%w: %s", errEnded, strings.TrimSpace(why))
		}
	}

	return reason
}

// launchLog gets the faults of a launch, before there's a supervisor.
type launchLog struct{ handle *guest }

// Report writes to the log that the supervisor of a local workload goes on with.
func (l launchLog) Report(ctx context.Context, report faults.Report) {
	// The supervisor needs the same file, so the launch fails if it doesn't open.
	file, err := l.handle.openSupervisorLog()
	if err != nil {
		return
	}

	defer func() { _ = file.Close() }()

	faults.LogReporter{Log: slog.New(slog.NewJSONHandler(file, nil))}.Report(ctx, report)
}

// A local supervisor outlives the invoking CLI and its output pipes.
func (handle *guest) openSupervisorLog() (*os.File, error) {
	// A root refuses a link that leads out of it.
	folder, err := os.OpenRoot(filepath.Dir(handle.logPath))
	if err != nil {
		return nil, errors.Join(err)
	}

	defer func() { _ = folder.Close() }()

	output, err := folder.OpenFile(
		filepath.Base(handle.logPath), os.O_CREATE|os.O_RDWR|os.O_APPEND, privateFile,
	)

	return output, errors.Join(err)
}
