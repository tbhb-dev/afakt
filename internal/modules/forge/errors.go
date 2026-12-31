// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package forge

import "errors"

// The errors of the module.
var (
	ErrInvalid            = errors.New("invalid forge record")
	ErrProjectNotFound    = errors.New("project not found")
	ErrProviderUnknown    = errors.New("afakt doesn't know the forge provider")
	ErrConnectionUnknown  = errors.New("afakt doesn't know the connection yet")
	ErrConnectionRemoved  = errors.New("the connection was removed")
	ErrRepositoryNotFound = errors.New("repository not found")
	ErrRepositoryTaken    = errors.New("a project already has the repository")
)

// TakenError says whether the project that asked is the one that has the
// repository. It names no project.
type TakenError struct{ SameProject bool }

// Error implements error.
func (TakenError) Error() string { return ErrRepositoryTaken.Error() }

// Unwrap makes a TakenError an ErrRepositoryTaken.
func (TakenError) Unwrap() error { return ErrRepositoryTaken }
