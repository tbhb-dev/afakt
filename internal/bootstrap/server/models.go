// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/inbound/supervisorlink"
	"go.tbhb.dev/afakt/internal/adapter/outbound/egress"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/postgres"
	"go.tbhb.dev/afakt/internal/app/llmgateway"
	"go.tbhb.dev/afakt/internal/app/llmprofiles"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/port"
)

var errAPISocket = errors.New("server.socket has the same path")

// dialPublic connects to public addresses alone, as a workload's own egress does.
func dialPublic(ctx context.Context, _, address string) (net.Conn, error) {
	// Without both parts, the service is empty, and no number.
	host, service, _ := net.SplitHostPort(address)

	number, err := strconv.ParseUint(service, 10, 16)
	if err != nil {
		return nil, fmt.Errorf("dial %q: %w", address, err)
	}

	var policy egress.Config // Its zero value is the strictest.

	conn, err := egress.New(policy).Dial(ctx, host, uint16(number))
	if denied, ok := errors.AsType[*egress.DeniedError](err); ok {
		return nil, &port.ModelAddressError{Name: host, Kind: denied.Kind}
	}

	return conn, err //nolint:wrapcheck // Has the address.
}

// newGateway returns what answers model requests with the secrets in sql. Without
// roots, it trusts the system's.
func newGateway(
	log *slog.Logger, sql postgres.Store, service *secrets.Service,
	dial llmupstream.Dial, roots *x509.CertPool,
) *llmgateway.Gateway {
	forwarder := llmgateway.NewForwarder(llmupstream.New(dial, roots), log)

	return llmgateway.NewGateway(llmprofiles.New(sql, sql, service), forwarder, defaultProject)
}

// startModels answers the model requests of this user's supervisors on
// cfg.Folders.Link until ctx ends. The function that it returns ends that too, and
// waits for the open requests. Without a gateway, a path, or leave to use Unix
// sockets, it does nothing. If the socket doesn't open, it only logs a warning.
func startModels(
	ctx context.Context, log *slog.Logger, cfg config.Config, gateway *llmgateway.Gateway,
) func() {
	if gateway == nil || cfg.Folders.Link == "" ||
		!slices.Contains(cfg.Server.UnauthenticatedBinds, unixNetwork) {
		return func() {}
	}

	listener, err := listenModels(ctx, cfg)
	if err != nil {
		log.WarnContext(ctx, "no model requests from local workloads", "error", err)

		return func() {}
	}

	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})

	go func() {
		defer close(done)

		err := supervisorlink.Serve(ctx, log, listener, sameUser, gateway)
		if err != nil {
			log.WarnContext(ctx, "model requests from local workloads ended", "error", err)
		}
	}()

	return func() { cancel(); <-done }
}

func listenModels(ctx context.Context, cfg config.Config) (net.Listener, error) {
	path := cfg.Folders.Link
	// A Mac's file system usually ignores case.
	if strings.EqualFold(filepath.Clean(cfg.Server.Socket), path) {
		return nil, errAPISocket
	}

	err := config.CheckSocket(path)
	if err == nil {
		err = config.PrepareDirectory(filepath.Dir(path))
	}

	if err != nil {
		return nil, err //nolint:wrapcheck // Has the path.
	}

	return listenSocket(ctx, path)
}

// sameUser reports whether the server's own user is at the other end.
func sameUser(conn net.Conn) bool {
	uid, err := httpapi.CallerUID(conn)

	return err == nil && uid == os.Geteuid()
}
