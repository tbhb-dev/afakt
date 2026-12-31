// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package shortfolder

// Parent returns /tmp, whatever the temporary folder is.
func Parent(_, _ string) string { return "/tmp" }
