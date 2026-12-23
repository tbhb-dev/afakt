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
	imageFile   = "image"
	imageRecord = "vm-image"
	fetchLimit  = 45 * time.Second
	reasonFile  = "reason"
	reasonLimit = 512
)

type boot struct {
	Managed bool
	Assets  string
	Spec    workload.WorkloadSpec
	Key     []byte
}

//go:embed images.sh
var imagesScript string

// stageImages runs in the supervisor, in the workload directory. The caller has
// already fetched the images, so it starts no program.
func (plan boot) stageImages() (boot, error) {
	err := os.WriteFile("pid", []byte(strconv.Itoa(os.Getpid())), privateFile)
	if err != nil {
		return plan, errors.Join(err)
	}

	plan, err = plan.finished(".")
	if err != nil || !plan.Managed {
		return plan, err
	}

	// From here on machine setup may create the only copy of a managed disk.
	return plan, errors.Join(os.WriteFile("managed", nil, privateFile))
}

// Unmanaged digest fixtures supply their own complete offline assets.
func (plan boot) offline() bool {
	return !plan.Managed && strings.Contains(plan.Spec.ImageRef, "@sha256:")
}

// prepareAssets fetches and verifies the images for the workload directory dir.
// The caller of the supervisor runs it: the worker or the command line. The
// folder is built beside its final place and renamed, so it is never half
// written.
func prepareAssets(ctx context.Context, dir string, plan boot, script string) error {
	if plan.offline() {
		return nil
	}

	partial, err := os.MkdirTemp(dir, bootDir+"-*")
	if err != nil {
		return errors.Join(err)
	}
	// After the rename there is nothing left here to remove.
	defer func() { _ = os.RemoveAll(partial) }()

	ref, err := plan.fetchImages(ctx, partial, script)
	if err != nil {
		return err
	}

	err = os.WriteFile(filepath.Join(partial, imageFile), []byte(ref), privateFile)
	if err != nil {
		return errors.Join(err)
	}

	err = os.Rename(partial, filepath.Join(dir, bootDir))
	// Another caller renamed its complete folder into place first.
	if errors.Is(err, os.ErrExist) {
		return nil
	}

	if err == nil {
		keepRecord(dir)
	}

	return errors.Join(err)
}

// keepRecord moves the script's record of the VM image out of the boot folder,
// which doesn't last. It reports nothing, because a workload boots without the
// record. No record is better than the one of an earlier boot.
func keepRecord(dir string) {
	record := filepath.Join(dir, imageRecord)
	if os.Rename(filepath.Join(dir, bootDir, imageRecord), record) != nil {
		_ = os.Remove(record)
	}
}

// finished returns the plan that boots from the workload directory dir. It
// refuses an assets folder that lacks a file.
func (plan boot) finished(dir string) (boot, error) {
	if !plan.offline() {
		assets, err := filepath.Abs(filepath.Join(dir, bootDir))
		if err != nil {
			return plan, errors.Join(err)
		}

		//nolint:gosec // Written by the caller in the private workload directory.
		ref, err := os.ReadFile(filepath.Join(assets, imageFile))
		if err != nil {
			return plan, fmt.Errorf("assets folder %s is not finished: %w", assets, err)
		}

		plan.Assets, plan.Spec.ImageRef = assets, string(ref)
	}

	work, err := plan.workTemplate()
	if err != nil {
		return plan, err
	}

	for _, name := range []string{"kernel", "initrd", "base", "scratch", work, "oci/blobs"} {
		_, err = os.Stat(filepath.Join(plan.Assets, name))
		if err != nil {
			return plan, fmt.Errorf("assets folder %s is missing %s: %w", plan.Assets, name, err)
		}
	}

	return plan, nil
}

// workTemplate names the disk that the workspace disk is cloned from.
func (plan boot) workTemplate() (string, error) {
	space := plan.Spec.Workspace
	if space == nil {
		return "workspace.ext4", nil
	}

	if filepath.Base(space.ArtifactDigest) != space.ArtifactDigest {
		return "", os.ErrInvalid
	}

	return filepath.Join("workspaces", space.ArtifactDigest+".ext4"), nil
}

func (plan boot) fetchImages(parent context.Context, dir, script string) (string, error) {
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
		return "", fmt.Errorf("fetch workload images: %w%s", err, scriptReason(dir))
	}

	return strings.TrimSpace(string(ref)), nil
}

// scriptReason reads why the image script failed. The script writes only its own
// words and checked digests there, never a registry client's output, which can
// carry a credential.
func scriptReason(dir string) string {
	//nolint:gosec // Written by the script in the private partial folder.
	data, err := os.ReadFile(filepath.Join(dir, reasonFile))
	if err != nil {
		return ""
	}

	return ": " + strings.TrimSpace(string(data[:min(len(data), reasonLimit)]))
}
