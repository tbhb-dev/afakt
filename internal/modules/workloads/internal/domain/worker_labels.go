// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"maps"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// MaxUserLabels is how many labels people can give one worker.
const MaxUserLabels = 64

// ChangeLabels returns the labels that people set after every change, in order. If one
// change fails, none of them applies. It leaves before as it is.
func ChangeLabels(
	before map[string]string, changes []workloads.LabelChange,
) (map[string]string, error) {
	after := make(map[string]string)
	maps.Copy(after, before)

	for _, change := range changes {
		err := change.Check()
		if err != nil {
			return nil, err
		}

		_, there := after[change.Key]
		if !there && change.Op != workloads.LabelAdd {
			return nil, workloads.ErrNoLabel
		}

		if change.Op == workloads.LabelRemove {
			delete(after, change.Key)
		} else {
			after[change.Key] = change.Value
		}
	}

	if len(after) > MaxUserLabels {
		return nil, workloads.ErrTooManyLabels
	}

	return after, nil
}
