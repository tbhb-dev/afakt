// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package serverlink is a proxy's way to the afakt server (RFC 0019 and RFC 0023). The proxy never dials: its
// supervisor connects a socket and passes it on, and the proxy speaks HTTP/2 over TLS 1.3 on it. Each request shows the
// token of one service. The supervisor gives the proxy the server's address, trust bundle, and tokens as one [Access],
// which only the memory of the two processes has.
package serverlink
