// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"encoding/json"
	"errors"
	"os"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	fenceRecord = "fence" // The managed guest's current owner.
	savedResult = 's'
)

func writeFence(path string, owner workload.Owner) error {
	data, err := json.Marshal(owner)
	if err == nil {
		err = os.WriteFile(path+".new", data, privateFile)
	}

	if err == nil {
		err = os.Rename(path+".new", path)
	}

	return errors.Join(err)
}
