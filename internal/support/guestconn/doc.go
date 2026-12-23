// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package guestconn is the guest connection, between a workload's VM (the
// guest) and its host. It also frames what passes over that connection.
//
// In the handshake, the guest is the TLS client and trusts only its workload's
// certificate. It then proves that it holds the workload's token, with an HMAC
// over keying material of this one TLS connection. The handshake dials and
// accepts nothing: both ends take a connection that the caller already has.
package guestconn
