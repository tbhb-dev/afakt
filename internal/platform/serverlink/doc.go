// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package serverlink is a proxy's way to the afakt server (RFC 0019 and RFC 0023). The proxy never dials: its
// supervisor connects a socket and passes it on, and the proxy speaks HTTP/2 over TLS 1.3 on it. Each request shows the
// token of one service. The supervisor gives the proxy the server's address, trust bundle, and tokens as one [Access],
// which only the memory of the two processes has.
//
// The proxy asks for a socket only when a request needs one and it has no connection. A new set, a socket that fails,
// and a connection that ends ask for none, so a workload without a request doesn't connect. The server ends a
// connection that has been without a request for a while, and the next request gets a new one.
package serverlink
