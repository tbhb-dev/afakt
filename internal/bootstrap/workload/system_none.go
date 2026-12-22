// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !linux

package workload

func commands() map[string]command { return nil }

// checkArch leaves the other systems to say what they lack when they serve.
func checkArch(string) error { return nil }
