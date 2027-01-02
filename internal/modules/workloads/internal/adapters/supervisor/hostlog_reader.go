// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"bufio"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

const logVersion = 1

// HostLogReader streams entries from the supervisor's files without a writer.
type HostLogReader struct {
	file   *os.File
	lines  *bufio.Reader
	offset int64
	stop   error
}

// OpenHostLogReader seeks to a process offset previously returned at an entry
// boundary. A reader may keep calling Next as the file grows. For a torn tail,
// reopen at the last good offset after more bytes arrive.
func OpenHostLogReader(dir string, from int64) (*HostLogReader, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open process log directory: %w", err)
	}
	defer func() { _ = root.Close() }()

	file, err := root.Open(hostLogFile)
	if err != nil {
		return nil, fmt.Errorf("open process log: %w", err)
	}

	reader := new(HostLogReader)
	reader.file, reader.lines = file, bufio.NewReaderSize(file, domain.MaxLogEntryLineBytes)

	err = reader.seek(from)
	if err != nil {
		return nil, errors.Join(err, reader.Close())
	}

	return reader, nil
}

// Next returns the original entry and redacts its contents from errors. EOF
// means the reader has caught up or already returned the End.
func (reader *HostLogReader) Next() (domain.LogEntry, error) {
	if reader.stop != nil {
		return domain.LogEntry{}, reader.stop
	}

	entry, err := domain.ReadLogEntry(reader.lines)
	if err != nil {
		if !errors.Is(err, io.EOF) {
			reader.stop = err
		}

		return domain.LogEntry{}, err
	}

	if entry.Offset != reader.offset {
		reader.stop = domain.ErrInvalidLogEntry

		return domain.LogEntry{}, reader.stop
	}

	reader.offset, err = entry.NextOffset()
	if _, ended := entry.Body.(domain.LogEnd); ended {
		reader.stop = io.EOF
	}

	return entry, err
}

// Close closes the reader's own file handle.
func (reader *HostLogReader) Close() error { return reader.file.Close() }

func (reader *HostLogReader) seek(from int64) error {
	header, err := reader.lines.ReadSlice('\n')
	if err != nil {
		return fmt.Errorf("read process log header: %w", err)
	}

	var layout struct {
		Version int `json:"schemaVersion"`
	}

	err = json.Unmarshal(header, &layout)
	if err != nil {
		return domain.ErrInvalidLogEntry
	}

	if version := layout.Version; version != logVersion {
		return fmt.Errorf("got v%d, want v%d: %w", version, logVersion, domain.ErrInvalidLogEntry)
	}

	for reader.offset < from {
		_, err = reader.Next()
		if err != nil {
			return err
		}
	}

	if reader.offset != from {
		return domain.ErrInvalidLogEntry
	}

	return nil
}
