// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
)

const (
	// maxModelLog is the most bytes in one workload's log of its connections. A guest
	// that dials without end needs hours to fill it, because of maxLines.
	maxModelLog = 10 << 20
	logMode     = 0o600
	lastLine    = "level=WARN msg=\"the log is full, so it has no later lines\"\n"
)

// newModelLog makes the file for the log of a workload's modelDialer, and the logger
// that writes to it. The file is new and only this user can open it. Deleting the
// workload has to leave it, so folder is never the workload's own.
func newModelLog(folder, workloadID string) (*slog.Logger, io.Closer, error) {
	path := filepath.Join(folder, workloadID+".model.log")

	//nolint:gosec // The host chose both names.
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, logMode)
	if err != nil {
		return nil, nil, fmt.Errorf("make the log of the workload's connections: %w", err)
	}

	return limitedLogger(file, maxModelLog), file, nil
}

// limitedLogger returns a logger that writes at most limit bytes to to. Its handler quotes
// a value with a line break or a control character, so a guest's name stays on its line.
func limitedLogger(to io.Writer, limit int) *slog.Logger {
	return slog.New(slog.NewTextHandler(&wholeLines{to: to, left: limit}, nil))
}

// wholeLines passes on each line that leaves room for lastLine. The first other one
// becomes lastLine, and nothing follows. A handler calls Write once for each line, and
// never twice at the same time.
type wholeLines struct {
	to   io.Writer
	left int
}

func (w *wholeLines) Write(line []byte) (int, error) {
	// The handler leaves this one control character as it is.
	kept := bytes.ReplaceAll(line, []byte("\x7f"), []byte(`\x7f`))

	switch {
	case w.left < len(lastLine): // The log is full.
		return len(line), nil
	case len(kept) > w.left-len(lastLine):
		kept, w.left = []byte(lastLine), 0
	default:
		w.left -= len(kept)
	}

	_, err := w.to.Write(kept)
	if err != nil {
		return 0, fmt.Errorf("write to the log of the workload's connections: %w", err)
	}

	return len(line), nil
}
