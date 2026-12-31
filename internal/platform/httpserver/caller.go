// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpserver

import (
	"context"
	"net"
	"net/http"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

// Caller is who makes a request, as far as the server knows.
type Caller struct {
	// Actor names the user of the program at the other end of a Unix socket, the way a
	// record keeps it, as [sockets.Self] does.
	Actor string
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
func SocketUser(request *http.Request) (Caller, bool) {
	caller, known := request.Context().Value(socketUserKey{}).(Caller)

	return caller, known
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
