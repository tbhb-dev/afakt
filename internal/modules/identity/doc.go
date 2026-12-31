// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package identity is the authority of the server, as RFC 0023 has it. It keeps the
// authority's key and the key of tokens in the secret store, signs certificates and
// tokens, and lists each certificate that it issued to a worker. It decides nothing about who gets one: its
// callers name the party, after they've checked the proof.
package identity
