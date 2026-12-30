// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package controlwire is the format of what passes over a workload supervisor's
// private socket: how messages and tunnel frames are framed, and which of them
// an end accepts. A command's output and a guest's answers go over that socket,
// so what's read from it can be the guest's own words.
package controlwire
