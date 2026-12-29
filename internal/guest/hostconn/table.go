// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hostconn

import (
	"context"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/support/wire"
	"go.tbhb.dev/afakt/internal/support/wire/guestrules"
)

const (
	// The time limits of the methods: a default, and the most. The default of 0
	// is none, so that the call waits for a paused guest.
	unlimited       = time.Duration(0)
	quick, quickest = time.Second, 5 * time.Second
	slowest         = time.Minute
	longest         = time.Hour
	checkout        = 5 * time.Minute
	diff            = 10 * time.Minute
	save            = 10 * time.Second
	shutdownLimit   = 70 * time.Second
)

// Calls are the functions behind the host's methods. A method with a nil
// function is unknown. A function returns once its context ends.
type Calls struct {
	Health          func(context.Context, guestv1.HealthParams) (guestv1.HealthResult, error)
	SyncClock       func(context.Context, guestv1.SyncClockParams) (guestv1.SyncClockResult, error)
	ContainerCreate func(context.Context, guestv1.ContainerCreateParams) (guestv1.ContainerCreateResult, error)
	ContainerStart  func(context.Context, guestv1.ContainerStartParams) (guestv1.ContainerStartResult, error)
	// WorkspaceCheckout returns only once nothing of the checkout runs, also
	// after its context ends. Its error is the answer then too.
	WorkspaceCheckout func(
		context.Context, guestv1.WorkspaceCheckoutParams,
	) (guestv1.WorkspaceCheckoutResult, error)
	// WorkspaceDiff returns only once it has deleted its files, also after its
	// context ends.
	WorkspaceDiff func(
		context.Context, guestv1.WorkspaceDiffParams,
	) (guestv1.WorkspaceDiffResult, error)
	Exec     func(context.Context, guestv1.ExecParams) (guestv1.ExecResult, error)
	Attach   func(context.Context, guestv1.AttachParams) (guestv1.AttachResult, error)
	Signal   func(context.Context, guestv1.SignalParams) (guestv1.SignalResult, error)
	Shutdown func(context.Context, guestv1.ShutdownParams) (guestv1.ShutdownResult, error)
	// Canceled hears of each call that the host has canceled, also after its
	// answer. It returns at once.
	Canceled func(guestv1.RequestId)
}

type run func(context.Context) (any, error)

type method struct {
	timeout, limit time.Duration // the default, and the most a host may ask for
	prepare        func(params []byte) (run, error)
	// settles says that the answer waits for the function to return, also once
	// its context has ended.
	settles bool
}

func bind[P, R any](
	timeout, limit time.Duration,
	function func(context.Context, P) (R, error),
	check func(P) error,
) method {
	if function == nil {
		return method{} //nolint:exhaustruct_v5 // unknown
	}

	return method{timeout, limit, func(data []byte) (run, error) {
		params, err := wire.Decode[P](data)
		if err == nil && check != nil {
			err = check(params)
		}

		return func(ctx context.Context) (any, error) { return function(ctx, params) }, err
	}, false}
}

// settling is a method whose answer waits for its function.
func settling(bound method) method {
	bound.settles = true

	return bound
}

func (c Calls) table() map[guestv1.Method]method {
	return map[guestv1.Method]method{
		methodHealth:       bind(quick, quickest, c.Health, nil),
		"syncClock":        bind(quick, quickest, c.SyncClock, nil),
		"container.create": bind(unlimited, longest, c.ContainerCreate, guestrules.ContainerCreate),
		"container.start":  bind(unlimited, slowest, c.ContainerStart, guestrules.ContainerStart),
		methodCheckout: settling(
			bind(checkout, longest, c.WorkspaceCheckout, guestrules.WorkspaceCheckout),
		),
		methodDiff: settling(bind(diff, longest, c.WorkspaceDiff, nil)),
		methodExec: bind(unlimited, slowest, c.Exec, guestrules.Exec),
		"attach":   bind(unlimited, quickest, c.Attach, guestrules.Attach),
		"signal":   bind(unlimited, quickest, c.Signal, guestrules.Signal),
		// The grace period comes on top of the default.
		methodShutdown: bind(save, shutdownLimit, c.Shutdown, checkGrace),
	}
}

// checkGrace checks what the typed decode of shutdown doesn't.
func checkGrace(params guestv1.ShutdownParams) error {
	if grace := params.GraceMs; grace != nil && (*grace < 0 || *grace > maxGraceMs) {
		return errGrace
	}

	return nil
}
