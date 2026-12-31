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
	"regexp"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
)

// The records of a start from the server, in its workload's folder. They're the
// host's: no guest can reach the folder. Each one is written only once.
const (
	bootRecord     = "spec"     // The boot record, which every workload has.
	startRecord    = "start"    // The start that the folder is for.
	markerRecord   = "marker"   // A command may have run.
	startedRecord  = "started"  // When the main process started.
	finishedRecord = "finished" // How and when it ended.
	causeRecord    = "cause"    // The host's reason to end the start.
	claimRecord    = "claim"    // The server's answer to the claim.
	attemptRecord  = "attempt"  // A boot has begun, and there's no second one.
	answerRecord   = "answer"   // The server's last word about the start.
)

var errTrailing = errors.New("it has more than one record")

// startIDs is the form of a start's ID. The server refuses a whole report with
// another one.
var startIDs = regexp.MustCompile(`^workload_start_[0-7][0-9a-hjkmnp-tv-z]{25}$`)

// maxNumber is the highest reservation that a message to the server can have.
const maxNumber = 1<<53 - 1

// intent is the record of the start that a folder is for: what the worker means
// to claim, and what that start needs. Its zero parts after the start are those
// of a test.
type intent struct {
	ManagedStart

	Worker      string `json:"worker,omitempty"`
	Workload    string `json:"workload,omitempty"`
	Image       string `json:"image,omitempty"`
	ImageDigest string `json:"imageDigest,omitempty"`
	VCPUs       int    `json:"vcpus,omitempty"`
	Memory      string `json:"memory,omitempty"`
	Workspace   int64  `json:"workspace,omitempty"`
	Scratch     int64  `json:"scratch,omitempty"`
}

// ManagedStart names the start from the server that a new workload is for.
type ManagedStart struct {
	Start       string `json:"start"`
	Reservation int64  `json:"reservation"`
	Attempt     uint64 `json:"attempt"`
}

func (s ManagedStart) valid() bool {
	return startIDs.MatchString(s.Start) && s.Reservation > 0 && s.Reservation <= maxNumber &&
		s.Attempt > 0
}

// marked names one boot of a start. A marker has this.
type marked struct {
	ManagedStart

	Boot string `json:"boot"`
}

// startTime is the time of the start by the host's clock.
type startTime struct {
	marked

	At time.Time `json:"at"`
}

// exitRecord is how the main process ended, and the time by the host's clock. One that
// ended because its worker had gone has no exit status of its own.
type exitRecord struct {
	marked

	Code *int      `json:"code,omitempty"`
	Lost bool      `json:"lost,omitempty"`
	At   time.Time `json:"at"`
}

// caused is the host's reason to end a start.
type caused struct {
	ManagedStart

	Reason string        `json:"reason"`
	At     time.Time     `json:"at"`
	Grace  time.Duration `json:"grace"`
}

// claimed is the server's answer to the claim of a start: the receipt that lets
// it boot, or how the start has ended.
type claimed struct {
	ManagedStart

	Control    int64     `json:"control,omitempty"`
	Run        int64     `json:"run,omitempty"`
	ClaimedAt  time.Time `json:"claimedAt,omitzero"`
	Deadline   time.Time `json:"deadline,omitzero"`
	ExpiresAt  time.Time `json:"expiresAt,omitzero"`
	Command    []string  `json:"command,omitempty"`
	LLMProfile string    `json:"llmProfile,omitempty"`
	// StdinContent is the stored input that the input file has to have.
	StdinContent *workloads.ContentRef `json:"stdinContent,omitempty"`
	Stopped      bool                  `json:"stopped,omitempty"`
	Ended        string                `json:"ended,omitempty"` // The outcome of a start that has ended.
	Reason       string                `json:"reason,omitempty"`
}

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
