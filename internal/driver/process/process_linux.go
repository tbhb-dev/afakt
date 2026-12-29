// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process

// allEnded is always false: Linux accepts a signal to a group whose processes have all
// ended, so a refusal has another reason.
func allEnded(int) bool { return false }
