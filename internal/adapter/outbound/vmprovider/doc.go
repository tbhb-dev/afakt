// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package vmprovider owns virtual machine providers.
//
// On macOS, every request on a supervisor's control socket carries the key
// from the workload's boot record, which only its owner can read. The key
// doesn't stop a process of the same user that runs outside a sandbox: it can
// read the record and then control the guest.
package vmprovider
