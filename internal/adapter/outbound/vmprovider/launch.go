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
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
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

	modelLogEnd = ".model.log"
	// modelLogLimit is the most bytes that the logs of deleted workloads keep.
	modelLogLimit = 1_000_000_000
	// blockSize is the least that a file counts, so that empty ones reach the limit too.
	blockSize = 4 << 10
)

// modelLogName has the name of a workload's folder before modelLogEnd.
var modelLogName = regexp.MustCompile(`^[0-9a-f]{24}\.model\.log$`)

func (p Provider) confirmLaunch(ctx context.Context, handle *guest, workloadID string) error {
	err := handle.ready(ctx, cmp.Or(p.launch, launchLimit))
	if err != nil {
		// The command of an unattached workload can exit before the first health reply.
		_, exited, _ := p.Exited(workloadID)
		if p.client != nil || handle.owner.Generation != 0 || !exited || ctx.Err() != nil {
			return err
		}
	}

	if handle.owner.Generation != 0 {
		return handle.authorize(ctx, 'B')
	}

	handle.keep.Store(!handle.remove)

	return nil
}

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

	// The next launch with a profile tries again.
	if plan.Model != nil {
		logs := filepath.Dir(plan.Model.Log)

		err = cleanModelLogs(logs, filepath.Dir(dir), modelLogLimit)
		if err != nil {
			slog.WarnContext(ctx, "connection logs not cleaned", "folder", logs, "reason", err)
		}
	}

	return keepRefs(dir)
}

// fillCache fetches the images and makes the image's disk. No cleanup runs until
// the workload's folder says what it uses. A failure of one of the two is a
// [workload.ErrImage], unless ctx has ended: then a worker stopped or somebody
// canceled.
func (plan boot) fillCache(ctx context.Context, dir string, from source) error {
	if plan.Cache != "" {
		held, err := imagecache.Use(ctx, plan.Cache)
		if err != nil {
			return fmt.Errorf("image cache: %w", err)
		}
		defer func() { _ = held.Unlock() }()
	}

	err := prepareAssets(ctx, dir, plan, from)
	if err == nil {
		// Report an incomplete folder or an unfit image here, before a VM boots.
		err = plan.makeImage(ctx, dir)
	}

	if err != nil && ctx.Err() == nil {
		return imageError{err}
	}

	return err
}

// imageError reads as its cause, and is a [workload.ErrImage] too.
type imageError struct{ error }

func (e imageError) Unwrap() []error { return []error{e.error, workload.ErrImage} }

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

var (
	errTtyNeedsStdin  = errors.New("a terminal requires input")
	errNoImageCommand = errors.New("the image has no command of its own: give one after --")
)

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

	// Without the person's words or ImageCommand, nothing from the image starts.
	var command []string

	switch {
	case len(spec.Command) > 0:
		command = image.Command(spec.Command)
	case spec.ImageCommand:
		command = image.Command(nil)
		if len(command) == 0 {
			return guestv1.ContainerCreateParams{}, errNoImageCommand
		}
	}

	params := image.Container(command)
	params.Stdin = spec.Streams.Input

	if spec.Streams.Terminal != "" {
		params.Tty = true
		env := []string{"TERM=" + spec.Streams.Terminal}
		params.Env = &env
	}

	return params, nil
}

// checkImageConfig refuses an image whose user the current guest can't apply, so
// none is changed silently. Root is the one exception: as in an image without a
// user, its commands run as user 1000.
func checkImageConfig(image imagedisk.Image) error {
	switch image.User {
	case "", "1000", "1000:1000", "root", "0", "root:root", "0:0":
		return nil
	}

	return fmt.Errorf(
		"USER %q: afakt runs images only as user 1000 so far: %w",
		image.User, workload.ErrUnsupported,
	)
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
// and deletions leave it alone. Only cleanModelLogs removes it.
func (p Provider) modelLog(dir string) string {
	return filepath.Join(cmp.Or(p.Logs, p.State), filepath.Base(dir)+modelLogEnd)
}

// cleanModelLogs removes the oldest logs of connections that deleted workloads left in
// the folder logs, until those logs count at most limit bytes. The folders in state say
// which workloads exist.
func cleanModelLogs(logs, state string, limit int64) error {
	folder, err := os.OpenRoot(logs)
	if err != nil {
		return errors.Join(err)
	}
	defer func() { _ = folder.Close() }()

	// Without the state folder, every workload would look deleted.
	workloads, err := os.OpenRoot(state)
	if err != nil {
		return errors.Join(err)
	}
	defer func() { _ = workloads.Close() }()

	old, err := oldModelLogs(folder, workloads, limit)
	if err != nil {
		return err
	}

	var failed []error

	// The log directory is private. Other afakt commands can remove selected
	// names, but no new launch reuses them.
	for _, log := range old {
		err = folder.Remove(log.Name())
		if err != nil && !errors.Is(err, fs.ErrNotExist) { // Another command can be faster.
			failed = append(failed, err)
		}
	}

	return errors.Join(failed...)
}

// oldModelLogs returns the logs that cleanModelLogs has to remove, oldest first.
func oldModelLogs(folder, workloads *os.Root, limit int64) ([]fs.FileInfo, error) {
	// List the logs before looking for any workload's folder, never the other way
	// around. A launch makes the folder before the supervisor makes the log, and a
	// deletion removes the folder last. IDs are random, so a folder that's gone never
	// comes back. That's why no lock is needed.
	entries, err := fs.ReadDir(folder.FS(), ".")
	if err != nil {
		return nil, errors.Join(err)
	}

	deleted := make([]fs.FileInfo, 0, len(entries))

	for _, entry := range entries {
		if !modelLogName.MatchString(entry.Name()) {
			continue
		}

		info, err := folder.Lstat(entry.Name())
		if err != nil || !info.Mode().IsRegular() {
			continue
		}

		// Ask for each folder by itself. A listing of the state folder can miss entries
		// while another command deletes some, and a missed one would cost an existing
		// workload its log.
		_, err = workloads.Lstat(strings.TrimSuffix(entry.Name(), modelLogEnd))
		if errors.Is(err, fs.ErrNotExist) {
			deleted = append(deleted, info)
		} else if err != nil {
			return nil, fmt.Errorf("check workload for %s: %w", entry.Name(), err)
		}
	}

	slices.SortFunc(deleted, func(a, b fs.FileInfo) int {
		return cmp.Or(a.ModTime().Compare(b.ModTime()), cmp.Compare(a.Name(), b.Name()))
	})

	// The newest ones stay, as far as the limit goes.
	for index, info := range slices.Backward(deleted) {
		limit -= max(info.Size(), blockSize)
		if limit < 0 {
			return deleted[:index+1], nil
		}
	}

	return nil, nil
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
