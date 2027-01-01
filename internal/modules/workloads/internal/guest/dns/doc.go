// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package dns assigns synthetic addresses inside the guest. Public names get
// addresses on demand. Internal names must be supplied when the table is made.
// The host resolves public names when it connects to them.
package dns
