// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package dns is the resolver of the guest's programs. It answers the names
// that the host gave the guest, such as llm.afakt.internal, with addresses of
// its own. It passes every other query whole to the host, which looks the name
// up, and gives the program the host's whole answer.
package dns
