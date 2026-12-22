// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !linux

package config

import "log/slog"

const linuxFolders = false

func secureDir(string, *slog.Logger) error { return nil }
func checkSocket(string) error             { return nil }
