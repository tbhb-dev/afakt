// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package dns answers DNS inside the guest. It resolves an exact list of names to
// synthetic addresses, and tells a program that every other name doesn't exist.
// It never sends a query anywhere else.
package dns
