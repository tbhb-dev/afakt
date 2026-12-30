// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package guestconn is the guest connection, between a workload's VM (the
// guest) and its host. It also frames what passes over that connection.
//
// In the handshake, the guest is the TLS client. Each end trusts only the one
// certificate that was made for the other end of its workload. The handshake
// dials and accepts nothing: both ends take a connection that the caller already
// has.
//
// The guest gets its certificates from an archive that its host appends to the
// initramfs of one boot.
package guestconn
