// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package platformold has a name that starts like that of the package platform.
package platformold

// Live is called by platformapp.
func Live() int { return 1 }

// DeadInPlatformOld is called by nothing.
func DeadInPlatformOld() int { return 2 }
