// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/inbound/supervisorlink"
	"go.tbhb.dev/afakt/internal/adapter/outbound/egress"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream"
	"go.tbhb.dev/afakt/internal/adapter/outbound/serverfiles"
	"go.tbhb.dev/afakt/internal/app/llmgateway"
	"go.tbhb.dev/afakt/internal/app/llmprofiles"
	"go.tbhb.dev/afakt/internal/config"
	sockets "go.tbhb.dev/afakt/internal/driver/sockets/host"
	"go.tbhb.dev/afakt/internal/support/faults"
)

var errAPISocket = errors.New("server.socket has the same path")

// provider connects to public addresses alone, as a workload's own egress does.
func provider() llmupstream.Options {
	var policy egress.Config // Its zero value is the strictest.

	return llmupstream.Strict(egress.New(policy).Dial)
}

// newGateway returns what answers model requests with the secrets of profiles.
func newGateway(
	log *slog.Logger, profiles *llmprofiles.Service, upstream llmupstream.Options,
	renewer llmgateway.Renewer,
) *llmgateway.Gateway {
	forwarder := llmgateway.NewForwarder(llmupstream.New(upstream), log,
		llmgateway.Timeout(faults.LogReporter{Log: log}, time.Now))

	return llmgateway.NewGateway(profiles, forwarder, defaultProject, renewer)
}

// countedGateway counts each model request in requests until its answer ends, and
// refuses it as [httpapi.Requests.Count] does.
type countedGateway struct {
	supervisorlink.Gateway

	requests *httpapi.Requests
}

func (g countedGateway) Serve(
	ctx context.Context, writer http.ResponseWriter, message io.Reader, workloadID, profile string,
) {
	g.requests.Count(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		g.Gateway.Serve(ctx, writer, message, workloadID, profile)
	})).ServeHTTP(writer, new(http.Request)) // Count only passes the request on.
}

// startModels answers the model requests of this user's supervisors on
// cfg.Folders.Link until ctx ends, and counts them in requests. When the listener is
// enabled, it registers the check of its socket in checks. The function that it
// returns ends that too, and waits for the open requests. Without a gateway, a
// path, or leave to use Unix sockets, it does nothing. If the socket doesn't
// open or can't be identified, it logs a warning, reports model-socket-missing to
// reporter, and the check stays false. Nothing tries again, so the fault lasts as long
// as this server.
func startModels(
	ctx context.Context, log *slog.Logger, reporter faults.Reporter, cfg config.Config,
	gateway *llmgateway.Gateway, requests *httpapi.Requests, files *serverfiles.Files,
	checks httpapi.Checks,
) func() {
	if gateway == nil || !cfg.ModelsEnabled() {
		return func() {}
	}

	// Default false until listening and identity capture succeed.
	// Present returns true for a check with no file.
	checks[serverfiles.ModelSocket] = func(context.Context) bool { return false }

	listener, err := listenModels(ctx, cfg)
	if err == nil {
		err = files.Add(serverfiles.ModelSocket, cfg.Folders.Link)
		if err != nil {
			err = errors.Join(err, listener.Close())
		}
	}

	if err != nil {
		log.WarnContext(ctx, "no model requests from local workloads", "error", err)
		reporter.Report(ctx, faults.Report{
			Fault: faults.ModelSocketMissing, Subject: filepath.Base(cfg.Folders.Link),
			State: faults.Unresolved, Since: time.Now(), Tries: 0, LastError: err.Error(),
			Source: serverfiles.ModelSocket,
		})

		return func() {}
	}

	checks[serverfiles.ModelSocket] = func(context.Context) bool {
		return files.Present(ctx, serverfiles.ModelSocket)
	}

	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})

	go func() {
		defer close(done)

		err := supervisorlink.Serve(ctx, log, listener, sockets.New().SameUser,
			countedGateway{gateway, requests})
		// ast-grep-ignore: fault-handling-002 -- The server works without it. See the fault model-socket-missing.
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

	err := config.CheckModelSocket(path)
	if err != nil {
		return nil, errors.Join(err)
	}

	err = config.PrepareDirectory(filepath.Dir(path))
	if err != nil {
		return nil, err //nolint:wrapcheck // Has the path.
	}

	listener, err := sockets.New().Listen(ctx, path)

	return listener, errors.Join(err)
}
