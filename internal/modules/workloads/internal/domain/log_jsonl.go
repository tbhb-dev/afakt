// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"bufio"
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
)

// MaxLogEntryLineBytes bounds an encoded entry including its newline. It leaves
// room for Base64 expansion of a full output piece and the entry's metadata.
const MaxLogEntryLineBytes = 64 << 10

const (
	logOutputType = "Output"
	logGapType    = "Gap"
	logEndType    = "End"
)

// ErrLogEntryTooLong indicates an encoded entry over MaxLogEntryLineBytes.
var ErrLogEntryTooLong = errors.New("workload log entry exceeds the line limit")

type logRecord[T any] struct {
	Type   string `json:"type"`
	Offset int64  `json:"offset"`
	Body   T      `json:",embed"`
}

// ReadLogEntry reads one complete JSON line. Use a buffered reader with at least
// MaxLogEntryLineBytes bytes and reuse it across calls. A partial final line
// returns io.ErrUnexpectedEOF, so it cannot become part of a recovered log.
func ReadLogEntry(reader *bufio.Reader) (LogEntry, error) {
	line, err := reader.ReadSlice('\n')

	switch {
	case errors.Is(err, bufio.ErrBufferFull):
		return LogEntry{}, ErrLogEntryTooLong
	case errors.Is(err, io.EOF) && len(line) > 0:
		return LogEntry{}, fmt.Errorf("read workload log entry: %w", io.ErrUnexpectedEOF)
	case err != nil:
		return LogEntry{}, fmt.Errorf("read workload log entry: %w", err)
	default:
		return DecodeLogEntry(line)
	}
}

// DecodeLogEntry checks and decodes a complete JSON line. Callers that forward
// entries can keep the original line after validation.
func DecodeLogEntry(line []byte) (LogEntry, error) {
	if len(line) > MaxLogEntryLineBytes {
		return LogEntry{}, ErrLogEntryTooLong
	}

	body, complete := bytes.CutSuffix(line, []byte("\n"))
	if !complete || bytes.IndexByte(body, '\n') >= 0 {
		return LogEntry{}, ErrInvalidLogEntry
	}

	var fields map[string]jsontext.Value

	err := json.Unmarshal(body, &fields)
	if err != nil {
		return LogEntry{}, ErrInvalidLogEntry
	}

	return decodeLogBody(body, fields)
}

func decodeLogBody(body []byte, fields map[string]jsontext.Value) (LogEntry, error) {
	var kind string

	err := json.Unmarshal(fields["type"], &kind)
	if err != nil || !hasLogFields(fields, "offset") {
		return LogEntry{}, ErrInvalidLogEntry
	}

	switch kind {
	case logOutputType:
		return decodeLogRecord[LogOutput](body, fields, "stream", "time", "data")
	case logGapType:
		return decodeLogRecord[LogGap](body, fields, "reason", "size", "stderrSize", "midLine")
	case logEndType:
		return decodeLogRecord[LogEnd](body, fields, "reason", "leftRunning")
	default:
		return LogEntry{}, ErrInvalidLogEntry
	}
}

func hasLogFields(fields map[string]jsontext.Value, names ...string) bool {
	for _, name := range names {
		kind := fields[name].Kind()
		if kind == jsontext.KindInvalid || kind == jsontext.KindNull {
			return false
		}
	}

	return true
}

func decodeLogRecord[T LogEntryBody](
	body []byte, fields map[string]jsontext.Value, required ...string,
) (LogEntry, error) {
	var record logRecord[T]

	err := json.Unmarshal(body, &record, json.RejectUnknownMembers(true))
	if err != nil || !hasLogFields(fields, required...) {
		return LogEntry{}, ErrInvalidLogEntry
	}

	decoded := LogEntry{Offset: record.Offset, Body: record.Body}

	_, err = decoded.NextOffset()
	if err != nil {
		return LogEntry{}, err
	}

	return decoded, nil
}

// EncodeLogEntry validates an entry and returns one JSON line with its newline.
// JSON conversion errors do not expose any of the process output.
func EncodeLogEntry(entry LogEntry) ([]byte, error) {
	var record any

	switch body := entry.Body.(type) {
	case LogOutput:
		record = logRecord[LogOutput]{Type: logOutputType, Offset: entry.Offset, Body: body}
	case LogGap:
		record = logRecord[LogGap]{Type: logGapType, Offset: entry.Offset, Body: body}
	case LogEnd:
		record = logRecord[LogEnd]{Type: logEndType, Offset: entry.Offset, Body: body}
	default:
		return nil, ErrInvalidLogEntry
	}

	_, err := entry.NextOffset()
	if err != nil {
		return nil, err
	}

	line, err := json.Marshal(record)
	if err != nil {
		return nil, ErrInvalidLogEntry
	}

	return append(line, '\n'), nil
}
