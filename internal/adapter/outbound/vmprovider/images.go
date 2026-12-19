// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	_ "embed"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	privateFile = 0o600
	privateDir  = 0o700
	bootDir     = "boot"
	fetchLimit  = 45 * time.Second
)

type boot struct {
	Managed bool
	Assets  string
	Spec    workload.WorkloadSpec
	NAT     bool
}

//go:embed images.sh
var imagesScript string

func (plan *boot) stageImages(ctx context.Context, script string) error {
	err := os.WriteFile("pid", []byte(strconv.Itoa(os.Getpid())), privateFile)
	if err != nil {
		return errors.Join(err)
	}

	// Unmanaged digest fixtures supply their own complete offline assets.
	if !plan.Managed && strings.Contains(plan.Spec.ImageRef, "@sha256:") {
		return nil
	}

	dir, err := filepath.Abs(bootDir)
	if err != nil {
		return errors.Join(err)
	}

	err = os.Mkdir(dir, privateDir)
	if err != nil {
		return errors.Join(err)
	}

	err = plan.fetchImages(ctx, dir, script)
	if err != nil {
		return err
	}

	// From here on machine setup may create the only copy of a managed disk.
	if plan.Managed {
		return errors.Join(os.WriteFile("managed", nil, privateFile))
	}

	return nil
}

func (plan *boot) fetchImages(parent context.Context, dir, script string) error {
	ctx, cancel := context.WithTimeout(parent, fetchLimit)
	defer cancel()

	//nolint:gosec // Embedded script, with launch data passed only as arguments.
	cmd := exec.CommandContext(ctx, "/bin/bash", "-c", script,
		"images", plan.Assets, runtime.GOARCH, plan.Spec.ImageRef)
	// Kill registry clients too, including children holding the output pipe.
	cmd.SysProcAttr = new(syscall.SysProcAttr)
	cmd.SysProcAttr.Setpgid = true
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	// Bound stdout draining if the shell exits before a child closes its pipe.
	cmd.WaitDelay = time.Second
	cmd.Dir = dir
	cmd.Stderr = os.Stderr

	ref, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("fetch workload images: %w", err)
	}

	plan.Assets = dir
	plan.Spec.ImageRef = strings.TrimSpace(string(ref))

	return nil
}
