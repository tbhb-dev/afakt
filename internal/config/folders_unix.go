// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !windows

package config

import "path/filepath"

// Windows reads no XDG variable, so it leaves this out.

func xdg(lookup func(string) (string, bool), name, fallback, child string) string {
	home, _ := lookup("HOME")

	base, _ := lookup(name)
	if filepath.IsAbs(base) {
		return filepath.Join(base, "afakt", child)
	}

	if fallback != "" && filepath.IsAbs(home) {
		return filepath.Join(home, fallback, "afakt", child)
	}

	return ""
}
