// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package watchdog connects the parts of one check by afakt-watchdog.
package watchdog

import (
	"context"
	"errors"
	"log/slog"
	"net/netip"

	"go.tbhb.dev/afakt/internal/adapter/outbound/serverprocess"
	"go.tbhb.dev/afakt/internal/adapter/outbound/stackdump"
	"go.tbhb.dev/afakt/internal/adapter/outbound/watchdogrecord"
	"go.tbhb.dev/afakt/internal/app/watchdog"
	"go.tbhb.dev/afakt/internal/driver/service"
	"go.tbhb.dev/afakt/internal/driver/service/host"
)

// Options say which server to check.
type Options struct {
	Service string         // Its name in the service manager.
	Server  netip.AddrPort // Where it answers.
	Folder  string         // Has the record, and the server's stack dumps.
}

// Run does one check with this system's service manager.
func Run(ctx context.Context, options Options, log *slog.Logger) error {
	return WithService(ctx, options, log, host.New())
}

// WithService does one check, and has services restart a server that hangs.
func WithService(
	ctx context.Context, options Options, log *slog.Logger, services service.Driver,
) error {
	return errors.Join(watchdog.Check{
		Name:    options.Service,
		Server:  serverprocess.New(options.Server),
		Service: services,
		Record:  watchdogrecord.New(options.Folder),
		Dumps:   stackdump.Folder(options.Folder),
		Log:     log,
	}.Run(ctx))
}
