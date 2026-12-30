// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktworkloadproxy wires the per-workload authority and model link
// for the workload proxy program.
package afaktworkloadproxy

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"

	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/models/internal/adapters/llmproxy"
	"go.tbhb.dev/afakt/internal/platform/egress"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

// NewEndpoint builds the model and credential endpoints of a workload.
func NewEndpoint(
	workloadID, profile, socket string, brokered map[string]http.Handler,
) (*llmproxy.Endpoint, error) {
	modelHosts := []string{}

	if profile != "" {
		ref, err := models.ParseRef(profile)
		if err != nil {
			return nil, fmt.Errorf("read the model profile: %w", err)
		}

		modelHosts = append(modelHosts, egress.ModelName)
		if ref.Provider == models.Agy {
			modelHosts = append(modelHosts, egress.AgyOAuthHost)
		}
	}

	//nolint:forbidigo // The model stream reports link failures to the harness.
	var dialer net.Dialer

	link := llmproxy.NewLink(workloadID, profile, func(ctx context.Context) (net.Conn, error) {
		conn, err := dialer.DialUnix(ctx, "unix", nil, &net.UnixAddr{Name: socket, Net: "unix"})
		if err != nil {
			return nil, fmt.Errorf("connect to the model link: %w", err)
		}

		err = sockets.CheckPeer(conn, os.Geteuid(), sockets.Peer)
		if err != nil {
			_ = conn.Close()

			return nil, err
		}

		return conn, nil
	})

	return llmproxy.NewEndpoint(link, modelHosts, brokered)
}
