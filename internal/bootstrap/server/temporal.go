// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"fmt"

	"go.temporal.io/sdk/client"

	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
	"go.tbhb.dev/afakt/internal/config"
)

type temporalService struct {
	conn               client.Client
	address, namespace string
	stop               func()
}

func startTemporal(
	ctx context.Context, cfg config.Addresses, version string,
) (temporalService, error) {
	var srv temporalService

	if cfg.TemporalAddress == "" {
		embedded := temporalserver.Start(version)
		srv.conn = embedded.GetDefaultClient()
		srv.address, srv.namespace = embedded.GetFrontendHostPort(), embedded.GetDefaultNamespace()
		// embedded.Stop waits a second or more for open requests, and there's nothing
		// to save: the store is in memory and ends with the process. Once Temporal
		// keeps its data on disk, this has to be embedded.Stop.
		srv.stop = srv.conn.Close
	} else {
		var opts client.Options

		opts.HostPort, opts.Namespace = cfg.TemporalAddress, cfg.TemporalNamespace

		conn, err := client.DialContext(ctx, opts)
		if err != nil {
			return srv, fmt.Errorf("dial Temporal: %w", err)
		}

		srv.conn, srv.stop = conn, conn.Close
		srv.address, srv.namespace = opts.HostPort, opts.Namespace
	}

	return srv, nil
}
