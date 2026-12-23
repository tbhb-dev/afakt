// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package capture takes the TCP connections of the programs in a guest, which
// has no network card, and hands each one to a dial function by name and port.
// It refuses UDP.
package capture
