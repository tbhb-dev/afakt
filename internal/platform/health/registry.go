// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package health

import (
	"context"
	"errors"
	"fmt"
)

var errTwice = errors.New("two health checks have one name")

// Check says whether what it looks at works. It has a second, and returns when ctx ends.
type Check func(ctx context.Context) bool

// Registry takes the checks of a program's parts. A module adds its own in its
// RegisterHealth method. A name is in the answers, and no two checks of a program have the
// same one.
type Registry interface {
	// Ready adds a check of readiness, which /readyz answers from. While it fails, the
	// program gets no work.
	Ready(name string, check Check)
	// Live adds a check of liveness, which /healthz answers from. While it fails, whoever
	// watches the program restarts it, so it fails only for what a restart can repair.
	Live(name string, check Check)
}

// Checklist is the Registry of a program. The zero value has no checks. The program adds
// them one after another at its start, and then gives it to [Handler] or [Serve].
type Checklist struct {
	ready, live map[string]Check
	twice       []error // One for each name that came again.
	shared      cache   // What ready said last.
}

var _ Registry = (*Checklist)(nil)

// Ready adds a check of readiness.
func (c *Checklist) Ready(name string, check Check) { c.add(&c.ready, name, check) }

// Live adds a check of liveness.
func (c *Checklist) Live(name string, check Check) { c.add(&c.live, name, check) }

// add keeps the first check of a name. [Handler] fails for any later one.
func (c *Checklist) add(kind *map[string]Check, name string, check Check) {
	_, ready := c.ready[name]
	_, live := c.live[name]

	if ready || live {
		c.twice = append(c.twice, fmt.Errorf("%w: %q", errTwice, name))

		return
	}

	if *kind == nil {
		*kind = map[string]Check{}
	}

	(*kind)[name] = check
}
