// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package installation

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	release "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

// RecordFile is the path of the file that keeps the record of the last run.
type RecordFile string

// Record returns the record's file, which may be missing.
func (i Installation) Record() RecordFile {
	return RecordFile(filepath.Join(i.State(), "last-run.json"))
}

// Load returns an empty record for one that can't be read or makes no sense, so
// that no file on an unattended host can stop the updates.
func (f RecordFile) Load(context.Context) release.Record {
	var saved, none release.Record

	data, err := os.ReadFile(string(f))
	if err != nil || json.Unmarshal(data, &saved) != nil || saved.Failures < 0 {
		return none
	}

	return saved
}

// Save replaces the record.
func (f RecordFile) Save(_ context.Context, record release.Record) error {
	data, err := json.Marshal(record)
	if err == nil {
		err = files.MakePrivate(filepath.Dir(string(f)))
	}

	if err == nil {
		err = atomicfile.Replace(string(f), data)
	}

	return errors.Join(err)
}
