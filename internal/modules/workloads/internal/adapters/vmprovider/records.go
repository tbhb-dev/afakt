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

// The records of an instance from the server, in its workload's folder. They're the
// host's: no guest can reach the folder. Each one is written only once.
const (
	bootRecord     = "spec"     // The boot record, which every workload has.
	instanceRecord = "instance" // The instance that the folder is for.
	markerRecord   = "marker"   // A command may have run.
	startedRecord  = "started"  // When the main process started.
	finishedRecord = "finished" // How and when it ended.
	causeRecord    = "cause"    // The host's reason to end the instance.
	claimRecord    = "claim"    // The server's answer to the claim.
	attemptRecord  = "attempt"  // A boot has begun, and there's no second one.
	runRecord      = "run"      // The highest run of the worker that the supervisor has seen.
	answerRecord   = "answer"   // The server's last word about the instance.
)

var errTrailing = errors.New("it has more than one record")

// instanceIDs is the form of an instance's ID. The server refuses a whole report with
// another one.
var instanceIDs = regexp.MustCompile(`^workload_instance_[0-7][0-9a-hjkmnp-tv-z]{25}$`)

// maxNumber is the highest reservation that a message to the server can have.
const maxNumber = 1<<53 - 1

// intent is the record of the instance that a folder is for: what the worker means
// to claim, and what that instance needs. Its zero parts after the instance are those
// of a test.
type intent struct {
	ManagedInstance

	Worker      string `json:"worker,omitempty"`
	Workload    string `json:"workload,omitempty"`
	Image       string `json:"image,omitempty"`
	ImageDigest string `json:"imageDigest,omitempty"`
	VCPUs       int    `json:"vcpus,omitempty"`
	Memory      string `json:"memory,omitempty"`
	Workspace   int64  `json:"workspace,omitempty"`
	Scratch     int64  `json:"scratch,omitempty"`
}

// ManagedInstance names the instance from the server that a new workload is for.
type ManagedInstance struct {
	Instance    string `json:"instance"`
	Reservation int64  `json:"reservation"`
	Attempt     uint64 `json:"attempt"`
}

func (s ManagedInstance) valid() bool {
	return instanceIDs.MatchString(s.Instance) && s.Reservation > 0 && s.Reservation <= maxNumber &&
		s.Attempt > 0
}

// marked names one boot of an instance. A marker has this.
type marked struct {
	ManagedInstance

	Boot string `json:"boot"`
}

// attempted is the record of a boot attempt: the boot that it begins, and the run
// of the worker's program that began it. That run isn't the claim's if the worker
// has started again since its claim.
type attempted struct {
	marked

	Run int64 `json:"run"`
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

// caused is the host's reason to end an instance.
type caused struct {
	ManagedInstance

	Reason string        `json:"reason"`
	At     time.Time     `json:"at"`
	Grace  time.Duration `json:"grace"`
}

// claimed is the server's answer to the claim of an instance: the receipt that lets
// it boot, or how the instance has ended.
type claimed struct {
	ManagedInstance

	Control    int64     `json:"control,omitempty"`
	Run        int64     `json:"run,omitempty"`
	ClaimedAt  time.Time `json:"claimedAt,omitzero"`
	Deadline   time.Time `json:"deadline,omitzero"`
	ExpiresAt  time.Time `json:"expiresAt,omitzero"`
	Command    []string  `json:"command,omitempty"`
	LLMProfile string    `json:"llmProfile,omitempty"`
	// Workspace is where the workspace's files come from. Nil starts empty.
	Workspace *workloads.JobWorkspace `json:"workspace,omitempty"`
	// StdinContent is the stored input that the input file has to have.
	StdinContent *workloads.ContentRef `json:"stdinContent,omitempty"`
	Stopped      bool                  `json:"stopped,omitempty"`
	Ended        string                `json:"ended,omitempty"` // The outcome of an instance that has ended.
	Reason       string                `json:"reason,omitempty"`
}

// answered is what the server said last about an instance.
type answered struct {
	ManagedInstance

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
