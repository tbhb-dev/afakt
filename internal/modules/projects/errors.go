// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package projects

import "errors"

// The errors of projects.
var (
	ErrInvalidName = errors.New("invalid project name")
	ErrNameTaken   = errors.New("project name already exists")
	ErrNotFound    = errors.New("project not found")
)
