// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmproxy

import (
	"context"
	"net"
	"net/http"
	"strings"
	"sync"
)

// serveHandler has handler answer the requests on one connection of an agent to
// name, and then closes it. It returns once the last request is done. conn carries
// the bytes inside the encrypted session.
func serveHandler(ctx context.Context, conn net.Conn, name string, handler http.Handler) {
	listener := &oneConnection{
		conn: stalling{conn}, addr: conn.LocalAddr(), done: make(chan struct{}),
	}

	// A handler that takes the connection over still runs when the server is done.
	var running sync.WaitGroup

	defer running.Wait()

	checked := onlyFor(name, handler)

	var server http.Server

	server.Handler = http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		running.Add(1)
		defer running.Done()

		checked.ServeHTTP(writer, request)
	})
	server.ReadHeaderTimeout, server.IdleTimeout = headTimeout, idleTimeout
	server.BaseContext = func(net.Listener) context.Context { return ctx }
	server.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateClosed || state == http.StateHijacked {
			close(listener.done)
		}
	}

	// It ends with net.ErrClosed, once the connection is done.
	_ = server.Serve(listener)
}

// onlyFor refuses a request for another name, which handler could take for one of
// its own.
func onlyFor(name string, handler http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if !strings.EqualFold(request.Host, name) && !strings.EqualFold(request.Host, name+":443") {
			writer.Header().Set("Connection", "close")
			http.Error(writer, "the request has to be for "+name, http.StatusBadRequest)

			return
		}

		handler.ServeHTTP(writer, request)
	})
}

// oneConnection is a listener of one connection that's already open.
type oneConnection struct {
	conn net.Conn // Nil once it's taken.
	addr net.Addr
	done chan struct{} // Closed once the server is done with the connection.
}

// Accept returns the connection, and then waits until it's done.
func (l *oneConnection) Accept() (net.Conn, error) {
	if conn := l.conn; conn != nil {
		l.conn = nil

		return conn, nil
	}

	<-l.done

	return nil, net.ErrClosed
}

// Close does nothing, because the connection closes by itself.
func (*oneConnection) Close() error { return nil }

// Addr is the address of the connection.
func (l *oneConnection) Addr() net.Addr { return l.addr }
