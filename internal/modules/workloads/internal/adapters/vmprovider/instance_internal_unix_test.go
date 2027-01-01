// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package vmprovider

import "testing"

func assertDiskReleased(*testing.T, string, bool) {}
