// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpserver

import (
	"context"
	"net"
	"net/http"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
)

// Caller is who makes a request, as far as the server knows. It doesn't say how the proof
// went.
type Caller struct {
	// Actor names the user of the program at the other end of a Unix socket, the way a
	// record keeps it, as [sockets.Self] does.
	Actor string //exhaustruct:optional
	// ID is what the caller proved to be, such as a worker's ID, or empty.
	ID string //exhaustruct:optional
	// Instance is the number of a workload's instance, from 1 up, or 0 for another caller.
	Instance uint64 //exhaustruct:optional
	// Detail is what else Options.Caller found out about the caller, for the handlers
	// of its routes. Nil means nothing.
	Detail any //exhaustruct:optional
}

type (
	callerKey     struct{} // Holds the Caller of a request.
	socketUserKey struct{} // Holds the Caller of a connection from the server's own user.
)

// CallerFrom returns the caller of the request whose context ctx is. It's false for a
// caller that the server doesn't know, which only an open route ever sees.
func CallerFrom(ctx context.Context) (Caller, bool) {
	caller, known := ctx.Value(callerKey{}).(Caller)

	return caller, known
}

// SocketUser knows one caller: the server's own user, at the other end of a Unix socket of a
// Server. It doesn't know a caller over TCP.
func SocketUser(request *http.Request) (Caller, error) {
	caller, known := request.Context().Value(socketUserKey{}).(Caller)
	if !known {
		return caller, problemdetails.New(http.StatusForbidden, "NotAllowed",
			"this is served only on the server's Unix socket, to its own user")
	}

	return caller, nil
}

// check asks Caller about a request. It returns the caller, or nil for a stranger on an open
// route, and false once it has refused the request.
func (s *Server) check(response *answer, request *http.Request, open bool) (*Caller, bool) {
	caller, err := s.opts.Caller(request)

	switch {
	case err == nil:
		if kept := visitOf(request.Context()); kept != nil {
			kept.prove()
		}

		return &caller, true
	case open:
		return nil, true
	default:
		// Unlike refuse, this logs a failure of the server, such as an error without a status.
		closeUnproven(response, request)
		s.problems.Response(response, request, err)

		return nil, false
	}
}

// withSocketUser marks the context of a connection's requests when the server's own user is
// at the other end of a Unix socket, as [sockets.SameUser] tells.
func withSocketUser(ctx context.Context, conn net.Conn) context.Context {
	if !sockets.SameUser(conn) {
		return ctx
	}

	actor, err := sockets.Self()
	if err != nil {
		return ctx // Without a name for the caller, the server doesn't know it.
	}

	return context.WithValue(ctx, socketUserKey{}, Caller{Actor: actor})
}
