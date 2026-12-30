// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build windows

package files

// SyncFolder does nothing: Windows flushes no folder through a handle that an
// ordinary program gets, and NTFS keeps a journal of its names.
func SyncFolder(string) error { return nil }
