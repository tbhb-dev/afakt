// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package osdrivers reports whether this host system can run workloads from the
// server.
package osdrivers

// CheckWorkloads returns the reason why this system can't run workloads, or nil.
func CheckWorkloads() error { return checkWorkloads() }
