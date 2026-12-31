// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

// An instance from the server has its input and its output in its folder. The
// supervisor writes the output, and the worker sends it.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// The files of an instance's streams, in its folder.
const (
	inputFile  = "input"
	stdoutFile = "stdout"
	stderrFile = "stderr"
)

var errOutputStream = errors.New("unknown output stream")

// OpenOutput opens the kept stream of an instance. It grows while the instance's
// supervisor runs.
func (p Provider) OpenOutput(
	instance workloads.Folder,
	stream workloads.Stream,
) (io.ReadSeekCloser, error) {
	err := p.filed(instance.Dir, instance.WorkloadID)
	if err != nil {
		return nil, err
	}

	name, err := streamFile(stream)
	if err != nil {
		return nil, err
	}

	folder, err := os.OpenRoot(instance.Dir)
	if err != nil {
		return nil, errors.Join(err)
	}

	defer func() { _ = folder.Close() }()

	info, err := folder.Lstat(name)
	if err != nil {
		return nil, errors.Join(err)
	}

	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("output %s: %w", name, os.ErrInvalid)
	}

	file, err := folder.Open(name)
	if err != nil {
		return nil, errors.Join(err)
	}

	return file, nil
}

// sentParts is the record of the parts of a stream that the worker has set out to
// send.
type sentParts struct {
	ManagedInstance

	Sizes []int64 `json:"sizes"`
}

// partsRecord is the record's name, after the stream's file.
const partsRecord = "-parts"

// Parts reads the sizes of the parts of a stream that the worker has set out to
// send. A stream without any has none.
func (p Provider) Parts(instance workloads.Folder, stream workloads.Stream) ([]int64, error) {
	name, err := streamFile(stream)
	if err != nil {
		return nil, err
	}

	owner, err := instanceOf(instance)
	if err != nil {
		return nil, err
	}

	var record sentParts

	found, err := readRecord(instance.Dir, name+partsRecord, &record)
	if err != nil {
		return nil, err
	}

	// The worker cuts its buffer by these sizes.
	unfit := func(size int64) bool { return size < 1 || size > domain.MaxOutputPartSize }
	if found && (record.ManagedInstance != owner || slices.ContainsFunc(record.Sizes, unfit)) {
		return nil, fmt.Errorf(
			"record %s of %s: %w",
			name+partsRecord,
			instance.Dir,
			errContradiction,
		)
	}

	return record.Sizes, nil
}

// KeepParts replaces the sizes of a stream's parts, so that they last. After a
// failure, the old sizes may stand, or the new ones.
func (p Provider) KeepParts(
	instance workloads.Folder, stream workloads.Stream, sizes []int64,
) error {
	name, err := streamFile(stream)
	if err != nil {
		return err
	}

	owner, err := instanceOf(instance)
	if err != nil {
		return err
	}

	data, err := json.Marshal(sentParts{ManagedInstance: owner, Sizes: sizes})
	if err != nil {
		return errors.Join(err)
	}

	// Replace and not Record, which would take the old sizes with it on a failure.
	return errors.Join(p.records.Replace(filepath.Join(instance.Dir, name+partsRecord), data))
}

func streamFile(stream workloads.Stream) (string, error) {
	switch stream {
	case workloads.Stdout:
		return stdoutFile, nil
	case workloads.Stderr:
		return stderrFile, nil
	default:
		return "", fmt.Errorf("%w %q", errOutputStream, stream)
	}
}
