// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !linux

package config

const linuxFolders = false

func checkDirectory(string) error { return nil }
func checkSocket(string) error    { return nil }
