// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

// Windows currently uses only the explicit assets override.
func (*Folders) platform(func(string) (string, bool)) {}
