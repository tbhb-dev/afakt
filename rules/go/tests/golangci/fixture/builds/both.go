// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo || !cgo

package builds

// onlyTested is in both builds, and only a test calls it. The build without
// cgo has no test, so a report on this file from there would call it unused.
func onlyTested() {}
