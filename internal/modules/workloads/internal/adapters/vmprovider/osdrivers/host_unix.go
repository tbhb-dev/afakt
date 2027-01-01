// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package osdrivers

import (
	"os"
	"os/exec"
	"syscall"
)

// lifeDescriptor is the first descriptor after the owner lock.
const lifeDescriptor = 4

func checkWorkloads() error { return nil }

func vmImageName(arch string) string { return arch }

func shareLife(command *exec.Cmd, life *os.File) {
	command.ExtraFiles = append(command.ExtraFiles, life)
}

func life() *os.File {
	syscall.CloseOnExec(lifeDescriptor)

	return os.NewFile(lifeDescriptor, "life")
}

// GroupAsService puts command in a process group of its own, as a manager does with
// a service, where a program in it may still leave.
func GroupAsService(command *exec.Cmd) {
	command.SysProcAttr = new(syscall.SysProcAttr)
	command.SysProcAttr.Setpgid = true
}

// GroupAsService has done it from outside.
func enterServiceJob() error { return nil }

// A start in another session needs no one's leave.
func startError(err error) error { return err }
