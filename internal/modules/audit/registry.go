// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package audit

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"go.tbhb.dev/afakt/internal/platform/agentheader"
)

var (
	errClaimed    = errors.New("audit action is claimed already")
	errNotClaimed = errors.New("audit action isn't one of this logger's")
)

// Logger logs the records of the actions that it was made for.
type Logger interface {
	// Log writes the record as Writer.Write says. It refuses a record of an action that
	// the logger wasn't made for.
	Log(ctx context.Context, r Record) error
}

// Registry gives each module a logger for its actions, and keeps two modules from
// claiming the same action.
type Registry struct {
	writer Writer

	mutex   sync.Mutex
	claimed map[string]bool // By the action's name.
}

// NewRegistry makes a registry whose loggers write to w.
func NewRegistry(w Writer) *Registry {
	return &Registry{writer: w, mutex: sync.Mutex{}, claimed: map[string]bool{}}
}

// Logger claims the actions and returns a logger for them. It refuses an action whose
// name is claimed already, also twice in one call, and a refused call claims nothing.
func (r *Registry) Logger(actions ...Action) (*ActionLogger, error) {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	names := map[string]bool{}

	for _, action := range actions {
		if r.claimed[action.Name] || names[action.Name] {
			return nil, fmt.Errorf("%w: %s", errClaimed, action.Name)
		}

		names[action.Name] = true
	}

	for name := range names {
		r.claimed[name] = true
	}

	// The caller can change its slice later.
	return &ActionLogger{writer: r.writer, actions: slices.Clone(actions)}, nil
}

// ActionLogger logs records for the actions that a Registry assigned to it.
type ActionLogger struct {
	writer  Writer
	actions []Action
}

var _ Logger = (*ActionLogger)(nil)

// Log compares the whole action, so that a record can't give an action another kind.
func (l *ActionLogger) Log(ctx context.Context, record Record) error {
	action := record.Action
	if !slices.Contains(l.actions, action) {
		return fmt.Errorf("%w: %s of kind %s", errNotClaimed, action.Name, action.Kind)
	}

	record.Claims = agentheader.RequestFields(ctx)

	err := l.writer.Write(ctx, record)
	if err != nil {
		return fmt.Errorf("write the audit record of %s: %w", action.Name, err)
	}

	return nil
}
