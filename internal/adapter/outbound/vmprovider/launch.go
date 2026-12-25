// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/opencontainers/go-digest"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/outbound/imagecache"
	"go.tbhb.dev/afakt/internal/adapter/outbound/imagedisk"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	failedLogs = 5 // How many logs of failed starts stay.
	failedEnd  = ".failed.log"
)

// provision readies dir for a new supervisor. The caller holds the owner lock.
func provision(ctx context.Context, dir string, plan boot, from source) error {
	// A caller that died while fetching leaves its partial folder behind.
	partial, err := filepath.Glob(filepath.Join(dir, bootDir+"-*"))
	if err != nil {
		return errors.Join(err)
	}

	for _, path := range partial {
		err = os.RemoveAll(path)
		if err != nil {
			return errors.Join(err)
		}
	}

	err = plan.fillCache(ctx, dir, from)
	if err != nil {
		return err
	}

	// The new workload has its disks, so a failure here is only worth a warning.
	if plan.Cache != "" {
		err = imagecache.Clean(plan.Cache, imagecache.Limit)
		if err != nil {
			slog.WarnContext(ctx, "image cache not cleaned", "folder", plan.Cache, "reason", err)
		}
	}

	return keepRefs(dir)
}

// fillCache fetches the images and makes the image's disk. No cleanup runs until
// the workload's folder says what it uses.
func (plan boot) fillCache(ctx context.Context, dir string, from source) error {
	if plan.Cache != "" {
		held, err := imagecache.Use(plan.Cache)
		if err != nil {
			return fmt.Errorf("image cache: %w", err)
		}
		defer func() { _ = held.Unlock() }()
	}

	err := prepareAssets(ctx, dir, plan, from)
	if err != nil {
		return err
	}

	// Report an incomplete folder or an unfit image here, before a VM boots.
	return plan.makeImage(ctx, dir)
}

// makeImage makes the disk of the workload's image, unless the cache has it, and
// records it in the workload directory dir. A reference with a digest takes that
// manifest from the image's layout.
func (plan boot) makeImage(ctx context.Context, dir string) error {
	ready, err := plan.finished(dir)
	if err != nil {
		return err
	}

	folder, err := filepath.Abs(filepath.Join(cmp.Or(plan.Cache, dir), "images"))
	if err != nil {
		return errors.Join(err)
	}

	cache, err := imagedisk.Open(folder)
	if err != nil {
		return fmt.Errorf("image disks: %w", err)
	}

	_, sum, _ := strings.Cut(ready.Spec.ImageRef, "@")

	image, err := cache.Image(
		ctx, filepath.Join(ready.Assets, "oci"), runtime.GOARCH, digest.Digest(sum),
	)
	if err == nil {
		err = cmp.Or(checkImageConfig(image), checkContainerCreate(image, ready.Spec))
	}

	if err != nil {
		return fmt.Errorf("image %s: %w", ready.Spec.ImageRef, err)
	}

	data, err := json.Marshal(image)
	if err == nil && plan.Cache != "" {
		err = plan.recordUses(dir, ready.Assets, image.Disk)
	}

	if err != nil {
		return errors.Join(err)
	}

	return errors.Join(os.WriteFile(filepath.Join(dir, imageSettings), data, privateFile))
}

var errTtyNeedsStdin = errors.New("a terminal requires input")

func checkContainerCreate(image imagedisk.Image, spec workload.WorkloadSpec) error {
	create, err := containerCreate(image, spec)
	if err != nil {
		return err
	}

	return imagedisk.CheckCreate(create) //nolint:wrapcheck // imagedisk says what failed.
}

// containerCreate builds the guest container.create request from image and spec.
func containerCreate(
	image imagedisk.Image, spec workload.WorkloadSpec,
) (guestv1.ContainerCreateParams, error) {
	if spec.Streams.Terminal != "" && !spec.Streams.Input {
		return guestv1.ContainerCreateParams{}, errTtyNeedsStdin
	}

	params := image.Container(spec.Command)
	params.Stdin = spec.Streams.Input

	if spec.Streams.Terminal != "" {
		params.Tty = true
		env := []string{"TERM=" + spec.Streams.Terminal}
		params.Env = &env
	}

	return params, nil
}

// checkImageConfig refuses image settings that the current guest can't apply,
// so none is ignored silently.
func checkImageConfig(image imagedisk.Image) error {
	if len(image.Entrypoint) > 0 {
		return fmt.Errorf("ENTRYPOINT unsupported; omit --image: %w", workload.ErrUnsupported)
	}

	if image.User != "" && image.User != "1000" && image.User != "1000:1000" {
		return fmt.Errorf("USER %q unsupported; use 1000: %w", image.User, workload.ErrUnsupported)
	}

	return nil
}

// recordUses says what the workload in dir uses of the cache: the VM image that
// fetching named in the folder assets, and the image's disk.
func (plan boot) recordUses(dir, assets, disk string) error {
	// An offline fixture fetched no VM image.
	//nolint:gosec // A record in the private workload directory.
	data, err := os.ReadFile(filepath.Join(assets, imagecache.UsesFile))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.Join(err)
	}

	uses := append(strings.Fields(string(data)), "images/"+filepath.Base(disk))

	return errors.Join(imagecache.Record(plan.Cache, dir, uses))
}

// keepRefs links the records of the fetched images into the workload folder,
// because a supervisor removes its boot assets when it ends. A fixture or a
// workload that fetched nothing has none.
func keepRefs(dir string) error {
	for _, name := range []string{imageFile, vmImageFile} {
		err := os.Link(filepath.Join(dir, bootDir, name), filepath.Join(dir, name))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return errors.Join(err)
		}
	}

	return nil
}

// supervisorEnv is the whole environment of a supervisor. It fetches nothing and
// runs no program, so the caller's other variables, such as a registry token,
// stay with the caller. The list is never nil: a nil one would inherit them all.
func supervisorEnv() []string {
	return []string{"HOME=" + os.Getenv("HOME"), "TMPDIR=" + os.Getenv("TMPDIR")}
}

// failedLog is where the log of a failed start stays. Listings read only folders,
// and a deletion takes only the workload's own log, so both leave this file alone.
func (p Provider) failedLog(dir string) string {
	return filepath.Join(cmp.Or(p.Logs, p.State), filepath.Base(dir)+failedEnd)
}

// modelLog is where the log of a guest's connections goes. As with failedLog, listings
// and deletions leave it alone.
func (p Provider) modelLog(dir string) string {
	return filepath.Join(cmp.Or(p.Logs, p.State), filepath.Base(dir)+".model.log")
}

// failed adds to why a start failed where the log is and which files stayed.
// Call it only once the supervisor has ended, or if none has started.
func (handle *guest) failed(err error) error {
	err = cmp.Or(handle.failure, err)

	if handle.log != nil {
		keepErr := keepLog(handle.failedLog, handle.log)
		if keepErr == nil {
			err = fmt.Errorf("%w: its log is %s", err, handle.failedLog)
		} else {
			err = fmt.Errorf("%w: its log wasn't kept: %w", err, keepErr)
		}
	}

	if handle.left != nil {
		err = fmt.Errorf("%w: %w", err, handle.filesLeft(handle.left))
	}

	return err
}

// keepLog writes the log of a failed start to path, and deletes the oldest ones
// beside it.
func keepLog(path string, log []byte) error {
	err := os.WriteFile(path, log, privateFile)
	if err != nil {
		return errors.Join(err)
	}

	folder := filepath.Dir(path)
	kept, _ := os.ReadDir(folder) // Without a list, the next failed start cleans up.

	kept = slices.DeleteFunc(kept, func(entry os.DirEntry) bool {
		return !strings.HasSuffix(entry.Name(), failedEnd)
	})
	slices.SortFunc(kept, func(a, b os.DirEntry) int { return written(b).Compare(written(a)) })

	for _, old := range kept[min(failedLogs, len(kept)):] {
		_ = os.Remove(filepath.Join(folder, old.Name()))
	}

	return nil
}

// written is the zero time for a file that another failed start just deleted.
func written(entry os.DirEntry) time.Time {
	info, err := entry.Info()
	if err != nil {
		return time.Time{}
	}

	return info.ModTime()
}
