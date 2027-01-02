// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package platform stands for a folder that a test leaves out.
package platform

import "example.com/deadcode/called"

// Live is called by platformapp.
func Live() int { return called.ByPlatform() }

// DeadInPlatform is called by nothing.
func DeadInPlatform() int { return 2 }
