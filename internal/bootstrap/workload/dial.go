// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"log/slog"
	"net/netip"

	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	"go.tbhb.dev/afakt/internal/adapter/outbound/egress"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	app "go.tbhb.dev/afakt/internal/app/supervisor"
)

// ConnectPublic installs the default public egress dialer for a local workload.
func ConnectPublic(config *supervisor.Config, allowed ...netip.AddrPort) {
	var defaults egress.Config

	defaults.Policy = egress.NewPolicy(nil, allowed...)
	config.Dial = guestDial(app.NewPublicDialer(slog.Default(), egress.New(defaults)))
}

// guestDial returns dialer for the guest connection. It passes on the connection
// itself, whose type decides how the guest connection writes to it and resets it.
func guestDial(dialer app.Dialer) guestconn.Dial {
	return func(ctx context.Context, name string, port uint16) (guestconn.Conn, error) {
		return dialer.Dial(ctx, name, port)
	}
}

// outsideDialer is the dial that a workload has without its model proxy.
type outsideDialer guestconn.Dial

// Dial is as [app.Dialer] says.
//
//nolint:ireturn // This only passes on what the function returns.
func (d outsideDialer) Dial(ctx context.Context, name string, port uint16) (app.Conn, error) {
	return d(ctx, name, port)
}
