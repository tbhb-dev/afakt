// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package dep has a function whose callers go fix inlines.
package dep

// Old is New under its former name.
//
//go:fix inline
func Old() int { return New() }

// New returns one.
func New() int { return 1 }
