// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package osdrivers

func checkWorkloads() error { return nil }

func vmImageName(arch string) string { return arch }
