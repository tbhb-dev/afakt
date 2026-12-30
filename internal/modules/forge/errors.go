// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package forge

import "errors"

// The errors of the module.
var (
	ErrInvalid             = errors.New("invalid forge record")
	ErrProjectNotFound     = errors.New("project not found")
	ErrConnectionUnknown   = errors.New("afakt doesn't know the forge connection")
	ErrInstallationUnknown = errors.New("afakt doesn't know the installation yet")
	ErrInstallationRemoved = errors.New("the installation was removed")
	ErrRepositoryNotFound  = errors.New("repository not found")
	ErrRepositoryTaken     = errors.New("a project already has the repository")
)

// TakenError says whether the project that asked is the one that has the
// repository. It names no project.
type TakenError struct{ SameProject bool }

// Error implements error.
func (TakenError) Error() string { return ErrRepositoryTaken.Error() }

// Unwrap makes a TakenError an ErrRepositoryTaken.
func (TakenError) Unwrap() error { return ErrRepositoryTaken }
