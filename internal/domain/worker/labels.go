// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"errors"
	"maps"
	"regexp"
)

// MaxUserLabels is how many labels people can give one worker.
const MaxUserLabels = 64

// The operations of a change to labels, as in JSON Patch.
const (
	LabelAdd     = "add"     // Sets the label, also one that's there.
	LabelReplace = "replace" // Sets a label that's there.
	LabelRemove  = "remove"  // Removes a label that's there.
)

// ErrInvalidLabel means that a person can't make this change to any worker.
var ErrInvalidLabel = errors.New("invalid label change")

// ErrNoLabel means that a change replaces or removes a label that the worker lacks.
var ErrNoLabel = errors.New("no such label")

// ErrTooManyLabels means that the changes leave more than [MaxUserLabels] labels.
var ErrTooManyLabels = errors.New("too many labels")

var (
	labelKey   = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,62}$`)
	labelValue = regexp.MustCompile(`^[A-Za-z0-9_.-]{0,63}$`)
)

// LabelChange is one change to the labels that people set. A removal has no value.
// An empty value is a value, so a label with one isn't a missing label.
type LabelChange struct{ Op, Key, Value string }

// OwnLabel reports whether the worker itself sets the label with this key, so that
// no person can.
func OwnLabel(key string) bool {
	return key == "os" || key == "architecture" || key == "hypervisor"
}

// Check fails with [ErrInvalidLabel] unless a person can ask for this change.
func (c LabelChange) Check() error {
	sets := c.Op == LabelAdd || c.Op == LabelReplace
	removes := c.Op == LabelRemove && c.Value == ""

	if !sets && !removes || OwnLabel(c.Key) || !labelKey.MatchString(c.Key) ||
		!labelValue.MatchString(c.Value) {
		return ErrInvalidLabel
	}

	return nil
}

// ChangeLabels returns the labels that people set after every change, in order. If one
// change fails, none of them applies. It leaves before as it is.
func ChangeLabels(before map[string]string, changes []LabelChange) (map[string]string, error) {
	after := make(map[string]string)
	maps.Copy(after, before)

	for _, change := range changes {
		err := change.Check()
		if err != nil {
			return nil, err
		}

		_, there := after[change.Key]
		if !there && change.Op != LabelAdd {
			return nil, ErrNoLabel
		}

		if change.Op == LabelRemove {
			delete(after, change.Key)
		} else {
			after[change.Key] = change.Value
		}
	}

	if len(after) > MaxUserLabels {
		return nil, ErrTooManyLabels
	}

	return after, nil
}
