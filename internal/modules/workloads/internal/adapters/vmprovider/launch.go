// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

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
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/imagecache"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/imagedisk"
)

const (
	failedLogs = 5 // How many logs of failed starts stay.
	failedEnd  = ".failed.log"

	modelLogEnd = ".model.log"
	// modelLogLimit is the most bytes that the logs of deleted workloads keep.
	modelLogLimit = 1_000_000_000
	// blockSize is the least that a file counts, so that empty ones reach the limit too.
	blockSize = 4 << 10

	// unrecorded is the process status of a supervisor for errUnrecorded. Unlike a
	// file, it works on a full disk.
	unrecorded = 3
)

var errUnrecorded = errors.New("the main process has ended, and its exit status couldn't be saved")

// Status is the process status of a supervisor whose [Serve] returned err.
func Status(err error) int {
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errUnrecorded):
		return unrecorded
	default:
		return 1
	}
}

// modelLogName has the name of a workload's folder before modelLogEnd.
var modelLogName = regexp.MustCompile(`^[0-9a-f]{24}\.model\.log$`)

// provision readies dir for a new supervisor. The caller holds the owner lock.
func provision(ctx context.Context, dir string, plan boot, from source) error {
	err := plan.fillCache(ctx, dir, from)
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

// fillCache prepares the images of a launch, and records in the workload directory dir
// what it uses. No cleanup runs until the folder says so.
func (plan boot) fillCache(ctx context.Context, dir string, from source) error {
	return plan.prepare(ctx, dir, from, plan.recording(dir))
}

// imageDisk makes the disk of the image whose layout is in dir, unless the cache has
// it. It also returns the folder of the files that a boot reads. A reference with a
// digest takes that manifest from the image's layout.
func (plan boot) imageDisk(ctx context.Context, dir string) (string, imagedisk.Image, error) {
	var image imagedisk.Image

	ready, err := plan.finished(dir)
	if err == nil {
		err = checkScratch(filepath.Join(ready.Templates, scratchDisk))
	}

	if err != nil {
		return "", image, err
	}

	folder, err := filepath.Abs(filepath.Join(cmp.Or(plan.Cache, dir), "images"))
	if err != nil {
		return "", image, errors.Join(err)
	}

	cache, err := imagedisk.Open(folder)
	if err != nil {
		return "", image, fmt.Errorf("image disks: %w", err)
	}

	_, sum, _ := strings.Cut(ready.Spec.ImageRef, "@")

	image, err = cache.Image(
		ctx, filepath.Join(ready.Assets, "oci"), runtime.GOARCH, digest.Digest(sum),
	)
	if err == nil {
		err = cmp.Or(checkImageConfig(image), checkContainerCreate(image, ready.Spec))
	}

	if err != nil {
		return "", image, fmt.Errorf("image %s: %w", ready.Spec.ImageRef, err)
	}

	return ready.Assets, image, nil
}

// recording records in the workload directory dir what its supervisor reads of the image,
// and what the workload uses of the cache.
func (plan boot) recording(dir string) taker {
	return func(assets string, image imagedisk.Image) error {
		data, err := json.Marshal(image)
		if err == nil && plan.Cache != "" {
			err = plan.recordUses(dir, assets, image.Disk)
		}

		if err != nil {
			return errors.Join(err)
		}

		return errors.Join(os.WriteFile(filepath.Join(dir, imageSettings), data, privateFile))
	}
}

var (
	errTtyNeedsStdin  = errors.New("a terminal requires input")
	errNoImageCommand = errors.New("the image has no command of its own: give one after --")
)

func checkContainerCreate(image imagedisk.Image, spec workloads.WorkloadSpec) error {
	create, err := containerCreateParams(image, spec)
	if err != nil {
		return err
	}

	return imagedisk.CheckCreate(create)
}

// containerCreateParams builds the guest container.create params from image and spec.
func containerCreateParams(
	image imagedisk.Image, spec workloads.WorkloadSpec,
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

// containerCreate builds the container that the workload proxy gets to create, from image and spec. The main
// container has no terminal and no input, and it ends with its command.
func containerCreate(
	image imagedisk.Image, spec workloads.WorkloadSpec,
) (workloads.GuestContainer, error) {
	params, err := containerCreateParams(image, spec)
	if err != nil {
		return workloads.GuestContainer{}, err
	}

	var main workloads.GuestLandlock
	if params.Security.Main != nil {
		main = workloads.GuestLandlock(params.Security.Main.Landlock)
	}

	var names, args, imageEnv, env []string

	if params.Names != nil {
		names = *params.Names
	}

	if params.Args != nil {
		args = *params.Args
	}

	for _, entry := range value(params.ImageEnv) {
		imageEnv = append(imageEnv, string(entry))
	}

	for _, entry := range value(params.Env) {
		env = append(env, string(entry))
	}

	var workingDir string
	if params.WorkingDir != nil {
		workingDir = string(*params.WorkingDir)
	}

	return workloads.GuestContainer{
		Name: string(params.Name), Disk: params.Disk, Digest: string(params.Digest), Names: names,
		Hold: false, Args: args, WorkingDir: workingDir, ImageEnv: imageEnv, Env: env,
		User: params.User, TTY: false, Stdin: false,
		Security: workloads.GuestSecurity{
			Main: main, Exec: workloads.GuestLandlock(params.Security.Exec.Landlock),
		},
		CACertificate: "",
	}, nil
}

func value[T any](list *[]T) []T {
	if list == nil {
		return nil
	}

	return *list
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
		image.User, workloads.ErrUnsupported,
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

// supervisorEnv is the whole environment of a supervisor. The caller keeps
// variables such as registry tokens. On Linux the supervisor starts the
// launcher with an empty environment. A nil list would inherit all variables.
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
	workloadsDir, err := os.OpenRoot(state)
	if err != nil {
		return errors.Join(err)
	}
	defer func() { _ = workloadsDir.Close() }()

	old, err := oldModelLogs(folder, workloadsDir, limit)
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
func oldModelLogs(folder, workloadsDir *os.Root, limit int64) ([]fs.FileInfo, error) {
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
		_, err = workloadsDir.Lstat(strings.TrimSuffix(entry.Name(), modelLogEnd))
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
