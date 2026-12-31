// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpserver

import (
	"context"
	"crypto/tls"
	"log/slog"
	"strings"
)

// secured returns a copy of config that allows TLS 1.3 only, gives out no session tickets,
// so that each connection does a whole handshake, and offers only HTTP/2. A configuration
// that GetConfigForClient chooses for one handshake gets the same.
func secured(config *tls.Config) *tls.Config {
	strict := config.Clone()
	strict.MinVersion, strict.MaxVersion = tls.VersionTLS13, 0
	strict.SessionTicketsDisabled = true
	strict.NextProtos = []string{"h2"}

	choose := strict.GetConfigForClient
	if choose == nil {
		return strict
	}

	strict.GetConfigForClient = func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
		chosen, err := choose(hello)
		if err != nil || chosen == nil { // Nil means the one above.
			return nil, err
		}

		return secured(chosen), nil
	}

	return strict
}

// reports takes what net/http logs about a server with TLS. Any stranger can bring about
// nearly all of it, and much of that quotes what the stranger sent. So it goes to debug
// without its text, apart from the failures of the server itself.
type reports struct {
	slog.Handler // Of the server's log.

	log *slog.Logger
}

// Enabled takes every line, because Handle chooses the level.
func (reports) Enabled(context.Context, slog.Level) bool { return true }

// Handle logs one line of net/http, which is the record's message.
func (r reports) Handle(ctx context.Context, record slog.Record) error {
	line := record.Message

	switch {
	case strings.HasPrefix(line, "http: Accept error"):
		r.log.WarnContext(ctx, "couldn't accept a connection", "error", line)
	case strings.HasPrefix(line, "http: panic serving"):
		// The panic's value comes before the stack, and can hold a secret.
		stack := line[strings.LastIndex(line, "\ngoroutine ")+1:]
		r.log.ErrorContext(ctx, "recovered a panic of a connection", "stack", stack)
	default:
		r.log.DebugContext(ctx, "a connection failed")
	}

	return nil
}
