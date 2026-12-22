// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package activities

// Echo returns the compute task's input unchanged.
func Echo(message string) (string, error) {
	return message, nil
}
