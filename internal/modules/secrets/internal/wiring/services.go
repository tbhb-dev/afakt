// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package wiring

import (
	"fmt"
	"sync/atomic"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/app"
)

var errNotStarted = fmt.Errorf("%w: the module of secrets hasn't started",
	secrets.ErrSecretStoreUnavailable)

// Services is what the module's types call. It's empty until the module starts, and its zero
// value is the module before Start.
type Services struct{ running atomic.Pointer[running] }

// running is what a module has once it has started.
type running struct {
	service *app.Service
	creator *app.Creator
}

// Start makes the service and the creator available. It's called once, at the end of the
// module's start.
func (s *Services) Start(service *app.Service, creator *app.Creator) {
	s.running.Store(&running{service, creator})
}

// Get returns the service and the creator, or the module's error before it has started.
func (s *Services) Get() (*app.Service, *app.Creator, error) {
	started := s.running.Load()
	if started == nil {
		return nil, nil, errNotStarted
	}

	return started.service, started.creator, nil
}
