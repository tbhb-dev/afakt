// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/support/atomicfile"
)

// The records of a start from the server, in its workload's folder. They're the
// host's: no guest can reach the folder.
const (
	bootRecord   = "spec"   // The boot record, which every workload has.
	startRecord  = "start"  // The start that the folder is for.
	answerRecord = "answer" // The server's last word about the start.
)

var errTrailing = errors.New("it has more than one record")

// ManagedStart names the start from the server that a new workload is for.
type ManagedStart struct {
	Start       string `json:"start"`
	Reservation uint64 `json:"reservation"`
	Attempt     uint64 `json:"attempt"`
}

func (s ManagedStart) valid() bool { return s.Start != "" && s.Reservation > 0 && s.Attempt > 0 }

// answered is what the server said last about a start.
type answered struct {
	ManagedStart

	Answer string `json:"answer"`
}

// readRecord reads the record name in dir. It's false without one. An error has
// the record's path, and a record with one is no evidence.
func readRecord(dir, name string, into any) (bool, error) {
	path := filepath.Join(dir, name)

	data, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, errors.Join(err)
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	err = decoder.Decode(into)
	if err == nil {
		_, end := decoder.Token()
		if !errors.Is(end, io.EOF) {
			err = errTrailing
		}
	}

	if err != nil {
		return true, fmt.Errorf("record %s: %w", path, err)
	}

	return true, nil
}

// writeRecord makes a new record that lasts, or none.
func writeRecord(writer atomicfile.Writer, dir, name string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return errors.Join(err)
	}

	return errors.Join(writer.Record(filepath.Join(dir, name), data))
}
