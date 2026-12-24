// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !linux

package config

const linuxFolders = false

func checkSocket(string) error    { return nil }
