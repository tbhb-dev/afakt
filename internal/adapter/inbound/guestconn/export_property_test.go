// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn

import (
	"context"
	"net"
	"sync"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

//nolint:gochecknoglobals // the schemas are the same for each server
var schemas = sync.OnceValues(func() (*wirecheck.Checker, error) { return wirecheck.New(guestv1.Schemas) })

// ServeOne is Serve for one connection that's there already. Reading the schemas
// takes most of a short session's time, so all of these share them.
func ServeOne(ctx context.Context, conn net.Conn, host *shared.Host, config Config) error {
	checker, err := schemas()
	if err != nil {
		return err
	}

	srv := &server{ //nolint:exhaustruct_v5 // no session yet
		host: host, checker: checker, unready: make(chan struct{}, 1),
		config: config, tunnels: make(chan struct{}, maxTunnels),
	}
	srv.unready <- struct{}{}

	srv.taken, srv.decided = context.WithCancel(ctx)
	defer srv.decided()

	srv.serve(ctx, conn)

	return nil
}
