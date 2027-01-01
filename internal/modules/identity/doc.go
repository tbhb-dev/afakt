// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package identity is the authority of the server, as RFC 0023 and RFC 0027 have it. It
// keeps the authority's key and the key of tokens in the secret store, signs certificates
// and tokens, and lists each client certificate that it issued. It decides nothing about
// who gets one: its callers name the party, after they've checked the proof. It also
// keeps the sign-in tokens and the sign-ins of af, as RFC 0027 has them.
package identity
