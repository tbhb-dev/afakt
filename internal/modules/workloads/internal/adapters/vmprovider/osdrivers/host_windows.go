// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package osdrivers

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"syscall"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor/host"
)

// lifeVariable has the handle of the life pipe, which Windows gives no number
// that the child could know.
const lifeVariable = "AFAKT_LIFE_HANDLE"

var errBreakaway = errors.New(
	"Windows refused to start the supervisor outside this program's job object, " +
		"where it would end with the job: if a job that allows no breakaway runs this program, " +
		"start afakt from outside it",
)

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

// checkWorkloads is the driver's own check, which names what's missing.
func checkWorkloads() error { return host.New("", "").CheckHost(context.Background()) }

// Only an image for Hyper-V has its drivers.
func vmImageName(arch string) string { return "hyperv-" + arch }

func shareLife(command *exec.Cmd, life *os.File) {
	handle := windows.Handle(life.Fd())
	// A handle that can't be marked makes the start fail.
	_ = windows.SetHandleInformation(
		handle,
		windows.HANDLE_FLAG_INHERIT,
		windows.HANDLE_FLAG_INHERIT,
	)

	if command.SysProcAttr == nil {
		command.SysProcAttr = new(syscall.SysProcAttr)
	}

	command.SysProcAttr.AdditionalInheritedHandles = append(
		command.SysProcAttr.AdditionalInheritedHandles, syscall.Handle(handle),
	)
	command.Env = append(command.Environ(), lifeVariable+"="+strconv.FormatUint(uint64(handle), 10))
}

// Without the variable, the pipe reads as ended, as if the worker were gone.
func life() *os.File {
	handle, err := strconv.ParseUint(os.Getenv(lifeVariable), 10, 64)
	if err != nil {
		handle = uint64(windows.InvalidHandle)
	}

	_ = windows.SetHandleInformation(windows.Handle(handle), windows.HANDLE_FLAG_INHERIT, 0)

	return os.NewFile(uintptr(handle), "life")
}

// GroupAsService leaves command as it is: a job for it would forbid a program in it
// to leave.
func GroupAsService(*exec.Cmd) {}

func startError(err error) error {
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return fmt.Errorf("%w: %w", errBreakaway, err)
	}

	return err
}
