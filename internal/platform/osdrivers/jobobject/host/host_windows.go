// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package host

import (
	"errors"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/windows/jobobject"
)

// Supported reports whether this system has job objects.
const Supported = true

// CurrentAllowsBreakaway is [jobobject.CurrentAllowsBreakaway].
func CurrentAllowsBreakaway() (bool, error) { return jobobject.CurrentAllowsBreakaway() }

// Thread is [jobobject.Thread].
type Thread = jobobject.Thread

// New is [jobobject.New], with the handle as a number.
func New() (uintptr, error) {
	job, err := jobobject.New()

	return uintptr(job), errors.Join(err)
}

// Resume is [jobobject.Resume].
func Resume(pid int) (int, error) {
	resumed, err := jobobject.Resume(pid)

	return resumed, errors.Join(err)
}

// Threads is [jobobject.Threads].
func Threads(pid int) []Thread { return jobobject.Threads(pid) }

// Debugged is [jobobject.Debugged].
func Debugged(pid int) bool { return jobobject.Debugged(pid) }
