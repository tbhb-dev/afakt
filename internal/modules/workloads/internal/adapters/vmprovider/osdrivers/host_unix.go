// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package osdrivers

import (
	"os"
	"os/exec"
)

// lifeDescriptor is the first descriptor after the owner lock.
const lifeDescriptor = 4

func checkWorkloads() error { return nil }

func vmImageName(arch string) string { return arch }

func shareLife(command *exec.Cmd, life *os.File) {
	command.ExtraFiles = append(command.ExtraFiles, life)
}

//coverage:ignore Only a program that ShareLife started has the pipe, and TestShareLife runs it in one.
func life() *os.File { return os.NewFile(lifeDescriptor, "life") }

// A start in another session needs no one's leave.
func startError(err error) error { return err }
