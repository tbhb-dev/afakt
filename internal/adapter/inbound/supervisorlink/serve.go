// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package supervisorlink serves model requests, worker reports, the claims,
// output and ends of workloads, and launch repositories over HTTP/2 on a Unix socket.
package supervisorlink

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"time"

	"go.tbhb.dev/afakt/internal/app/workers"
	"go.tbhb.dev/afakt/internal/domain/network"
	"go.tbhb.dev/afakt/internal/support/health"
)

const (
	// maxStreams is for each connection. The model proxy takes as many of a
	// workload's connections, with one request at a time on each.
	maxStreams = 16
	// requestTimeout limits the start of a request and the wait for a report answer.
	requestTimeout = 10 * time.Second
	idleTimeout    = 5 * time.Minute
	stopTimeout    = 2 * time.Second
)

var workloadID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// Gateway answers a workload's model request through an LLM profile.
type Gateway interface {
	// Serve reads a request from message and answers writer. The profile is
	// unchecked. Neither reads nor writes have a time limit, and message has no
	// limit on its size, so Serve sets its own. It returns soon after ctx ends.
	Serve(ctx context.Context, writer http.ResponseWriter, message io.Reader,
		workloadID, profile string)
}

// Serve answers the supervisors that connect to listener until ctx ends, and
// closes listener. It closes each connection that opts.Own doesn't accept, and
// without opts.Own, every one.
//
// The end of ctx also ends the open requests. Serve then gives their handlers 2
// seconds to return before closing connections. It waits for every report save.
func Serve(
	ctx context.Context, log *slog.Logger, listener net.Listener,
	opts Options, gateway Gateway,
) error {
	guarded := &ownListener{Listener: listener, own: opts.Own, refused: func() {
		log.WarnContext(ctx, "closed a connection that isn't from this user")
	}}

	return serve(ctx, log, guarded, gateway, opts, requestTimeout)
}

func serve(
	ctx context.Context, log *slog.Logger, listener net.Listener,
	gateway Gateway, opts Options, timeout time.Duration,
) error {
	var protocols http.Protocols

	protocols.SetUnencryptedHTTP2(true)

	//nolint:exhaustruct_v5 // Go's defaults for the rest.
	streams := http.HTTP2Config{MaxConcurrentStreams: maxStreams}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/llm/requests", handler(gateway))
	mux.HandleFunc("/v1/agent-launches/{launch}/repository", repository(log, opts.Repositories))

	report, stopReports := reports(log, opts, timeout)
	defer stopReports()

	mux.HandleFunc("POST /v1/worker-reports", report)
	handleStarts(mux, log, opts, timeout)

	server := &http.Server{ //nolint:exhaustruct_v5 // Go's defaults for the rest.
		Handler:           mux,
		Protocols:         &protocols,
		HTTP2:             &streams,
		BaseContext:       func(net.Listener) context.Context { return ctx },
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
		ReadHeaderTimeout: requestTimeout,
		ReadTimeout:       timeout,
		WriteTimeout:      timeout,
		IdleTimeout:       idleTimeout,
	}
	defer func() { _ = server.Close() }() // Cuts what Shutdown left open.

	health.CloseUnused(server)

	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()

	log.InfoContext(ctx, "listening for supervisors")

	select {
	case err := <-done:
		return fmt.Errorf("serve supervisors: %w", err)
	case <-ctx.Done():
	}

	drain, cancel := context.WithTimeout(context.WithoutCancel(ctx), stopTimeout)
	defer cancel()

	err := server.Shutdown(drain)

	<-done //nolint:errcheck // Shutdown closed the listener, so its error says nothing new.

	if err != nil {
		return fmt.Errorf("stop serving supervisors: %w", err)
	}

	return nil
}

// handleStarts adds the routes of the starts that workers hold.
func handleStarts(mux *http.ServeMux, log *slog.Logger, opts Options, timeout time.Duration) {
	var starts workers.Starts
	if opts.Reports != nil {
		starts = opts.Reports.Starts
	}

	for pattern, route := range map[string]http.Handler{
		"POST /v1/starts/{id}/output":     output(log, opts.Outputs, timeout),
		"GET /v1/starts/{id}/preparation": preparation(log, starts, timeout),
		"GET /v1/starts/{id}/input":       inputRoute(log, opts.Inputs),
		"POST /v1/starts/{id}/claim":      claim(log, starts, timeout),
		"POST /v1/starts/{id}/refusal":    refusal(log, starts, timeout),
		"POST /v1/starts/{id}/outcome":    outcome(log, starts, timeout),
		"POST /v1/starts/{id}/end":        end(log, starts, timeout),
	} {
		mux.Handle(pattern, opts.counting(route))
	}
}

func handler(gateway Gateway) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		if gateway == nil {
			writer.Header().Set("Content-Type", "application/json")
			writer.Header().Set("Afakt-Llm-Gateway-Error", "gateway-unavailable")
			writer.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(writer, `{"type":"error","error":{"type":"api_error","message":`+
				`"afakt LLM gateway: gateway-unavailable: this server takes no model requests"}}`+"\n")

			return
		}

		// The gateway can wait minutes for a secret before it reads, and for the
		// model before it writes, so it sets its own limits. This is net/http's
		// writer in the handler's goroutine, so neither call can fail.
		control := http.NewResponseController(writer)
		_ = control.SetReadDeadline(time.Time{})
		_ = control.SetWriteDeadline(time.Time{})

		header := request.Header

		for name, valid := range map[string]func(string) bool{
			"Content-Type":      func(value string) bool { return value == "message/http" },
			"X-Forwarded-Host":  func(value string) bool { return value == network.ModelName },
			"Afakt-Workload-Id": workloadID.MatchString,
			"Afakt-Profile":     func(string) bool { return true }, // The gateway checks it.
		} {
			if values := header.Values(name); len(values) != 1 || !valid(values[0]) {
				http.Error(writer, name+" has to appear once, with a valid value",
					http.StatusBadRequest)

				return
			}
		}

		gateway.Serve(request.Context(), writer, request.Body,
			header.Get("Afakt-Workload-Id"), header.Get("Afakt-Profile"))
	}
}

// ownListener passes on only the connections that own accepts.
type ownListener struct {
	net.Listener

	own     func(net.Conn) bool
	refused func()
}

func (l *ownListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}

		if l.own != nil && l.own(conn) {
			return conn, nil
		}

		_ = conn.Close()

		l.refused()
	}
}
