// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	_ "embed"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	repositoryLimit     = 5 * time.Minute
	repositoryTailBytes = 2 << 10
	repositoryErrorSize = 256
	commandNotFound     = 127

	workspaceDir = "/workspace" // The folder for a person's files, in every workload.
)

// shellPath is a shell that every image has.
const shellPath = "/bin/sh"

//go:embed repository.sh
var repositoryScript string

//go:embed run-in-repository.sh
var runInRepositoryScript string

var (
	errRepositoryCopy = errors.New("copy repository into workload")
	errBundleSize     = errors.New("its data doesn't have its size")
)

// Repository reads the repositories on this computer.
type Repository interface {
	// Bundle makes a bundle with the files of one commit in folder. commit is a whole ID,
	// or "" for the checked-out commit. The caller closes the bundle.
	Bundle(ctx context.Context, folder, commit string) (workload.BundleInfo, io.ReadCloser, error)
}

// RepositoryTarget is the new workload that a repository is copied into.
type RepositoryTarget interface {
	// Launch prepares the workload, calls before, and boots the workload if before
	// returns no error. It returns the workload's ID and its guest.
	Launch(ctx context.Context, before func() error) (string, Guest, error)
}

// sendRepository checks out the bundle in a fresh workspace. The caller owns
// the workload and its cleanup.
func sendRepository(
	ctx context.Context,
	guest Guest,
	info workload.BundleInfo,
	bundle io.Reader,
) error {
	ctx, cancel := context.WithTimeout(ctx, repositoryLimit)
	defer cancel()

	stderr := new(repositoryTail)

	proc, err := guest.Start(ctx, workload.Command{
		Args: []string{
			shellPath,
			"-c",
			repositoryScript,
			"sh",
			workspaceDir,
			info.Format,
			info.Commit,
		},
		Dir:  "/",
		TTY:  false,
		Size: nil,
		Env:  []string{"GIT_LFS_SKIP_SMUDGE=1", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C"},
	}, io.Discard, stderr)
	if err != nil {
		return repositoryFailure(ctx, "start", err)
	}

	input := &shellInput{dest: proc.Stdin(), failed: false}

	// The end of the shell or of ctx also ends a write or a close that waits for the shell.
	_, err = io.Copy(input, bundle)

	switch {
	case err == nil:
		_ = proc.Stdin().Close()
	case !input.failed:
		// Deleting the workload can fail, so end the shell too. Without the end of its
		// input, it can't take a part for the whole.
		select {
		case <-async(func() (struct{}, error) { return struct{}{}, proc.Signal(workload.Kill) }):
		case <-ctx.Done(): // The signal has only the rest of the copy's time.
		}

		cancel()

		_, _ = proc.Wait()

		return fmt.Errorf("%w: read bundle: %w", errRepositoryCopy, err)
	}

	exit, err := proc.Wait() // After a failed write, it says how the copy went.

	return repositoryResult(ctx, exit.Code, err, stderr)
}

// runInRepository returns what a new workload runs and reads to check out bundle in
// folder first, and then run command there with stdin. It refuses data that doesn't have
// the bundle's size: the rest would come from stdin, or go to command.
func runInRepository(
	folder string,
	bundle workload.BundleInfo,
	data io.ReadSeeker,
	command []string,
	stdin io.Reader,
) ([]string, io.Reader, error) {
	if data == nil {
		return nil, nil, errBundleSize
	}

	size, err := data.Seek(0, io.SeekEnd)
	if err == nil && size != bundle.Size {
		err = errBundleSize
	}

	if err == nil {
		_, err = data.Seek(0, io.SeekStart)
	}

	if err != nil {
		return nil, nil, fmt.Errorf("read the bundle: %w", err)
	}

	argv := append([]string{
		shellPath, "-c", runInRepositoryScript, "sh", strconv.FormatInt(size, 10),
		folder, bundle.Format, bundle.Commit, repositoryScript,
	}, command...)

	if stdin == nil {
		return argv, data, nil
	}

	return argv, io.MultiReader(data, stdin), nil
}

// checkout is the output of runInRepositoryScript. It takes the first byte, which says
// that the checkout is done, and passes on the command's own output.
type checkout struct {
	out  io.Writer
	done bool
}

func (c *checkout) Write(data []byte) (int, error) {
	taken := 0
	if !c.done && len(data) > 0 {
		c.done, taken = true, 1
	}

	count, err := c.out.Write(data[taken:])

	return taken + count, errors.Join(err)
}

// result returns how the command ended. Without a checkout, a status is the script's own,
// and an error beside it is from the removal.
func (c *checkout) result(code int, err error) (int, error) {
	if code == UnknownStatus || c.done {
		return code, err
	}

	return UnknownStatus, errors.Join(workload.ErrNotCheckedOut, err)
}

// shellInput notes a failed write, which isn't a failure to read the bundle.
type shellInput struct {
	dest   io.Writer
	failed bool
}

func (w *shellInput) Write(data []byte) (int, error) {
	count, err := w.dest.Write(data)
	w.failed = err != nil

	return count, errors.Join(err)
}

// result is what a call has returned.
type result[T any] struct {
	value T
	err   error
}

// async runs call beside the caller, which doesn't have to wait for the result.
func async[T any](call func() (T, error)) <-chan result[T] {
	results := make(chan result[T], 1)

	go func() {
		value, err := call()
		results <- result[T]{value: value, err: err}
	}()

	return results
}

func repositoryFailure(ctx context.Context, step string, err error) error {
	if ctx.Err() != nil {
		return fmt.Errorf("%w: %w", errRepositoryCopy, ctx.Err())
	}

	text := err.Error()
	quoted := strconv.QuoteToASCII(text[:min(len(text), repositoryErrorSize)])

	return fmt.Errorf("%w: %s: %s", errRepositoryCopy, step, quoted)
}

func repositoryResult(ctx context.Context, code int, err error, stderr *repositoryTail) error {
	if err != nil || ctx.Err() != nil {
		return repositoryFailure(ctx, "wait", err)
	}

	switch code {
	case 0:
		return nil
	case commandNotFound:
		return fmt.Errorf("%w: --repo needs an image with sh and git", errRepositoryCopy)
	default:
		return fmt.Errorf("%w: exit status %d: %s", errRepositoryCopy, code, stderr.quoted())
	}
}

// DeletionAdvice adds to the error of a deletion that left files how to finish it.
// A `run --rm` hasn't shown the ID before.
func DeletionAdvice(workloadID string, err error) error {
	if errors.Is(err, workload.ErrFilesLeft) {
		return fmt.Errorf("delete workload %q: %w: fix that, and run "+
			"'afakt workload delete --local %s'", workloadID, err, workloadID)
	}

	return errors.Join(err)
}

// CreateWithRepository bundles path, reports what will be copied, launches the
// workload, and unpacks the bundle in /workspace. On any failed or canceled
// copy it kills the workload with an uncanceled context.
func CreateWithRepository(
	ctx context.Context,
	path string,
	stderr io.Writer,
	repository Repository,
	target RepositoryTarget,
) (string, error) {
	var (
		info   workload.BundleInfo
		bundle io.ReadCloser
	)

	defer func() {
		if bundle != nil {
			_ = bundle.Close()
		}
	}()

	workloadID, guest, err := target.Launch(ctx, func() error {
		made, file, bundleErr := repository.Bundle(ctx, path, "")
		if bundleErr != nil {
			return errors.Join(bundleErr)
		}

		info, bundle = made, file

		return writeRepositoryMessage(stderr, info)
	})
	if err != nil {
		return "", errors.Join(err)
	}

	err = sendRepository(ctx, guest, info, bundle)
	if err != nil {
		killErr := killFailedCopy(ctx, guest, workloadID)
		if killErr != nil {
			return "", errors.Join(err, killErr)
		}

		return "", err
	}

	return workloadID, nil
}

func killFailedCopy(ctx context.Context, guest Guest, workloadID string) error {
	err := guest.Kill(context.WithoutCancel(ctx))
	if err == nil {
		return nil
	}

	if errors.Is(err, workload.ErrFilesLeft) {
		return DeletionAdvice(workloadID, err)
	}

	return fmt.Errorf("delete workload %q: %w: run 'afakt workload delete --local %s'",
		workloadID, err, workloadID)
}

func writeRepositoryMessage(out io.Writer, bundle workload.BundleInfo) error {
	_, err := fmt.Fprintf(out, "Copying commit %s (%s), without its history.\n"+
		"Only what's committed goes along. Everything else in the repository stays on this computer.\n",
		bundle.Source, bundleSize(bundle.Size))
	if err != nil {
		return errors.Join(err)
	}

	total := len(bundle.Submodules)
	if total == 0 {
		return nil
	}

	const maxShown = 10

	shown := min(total, maxShown)
	names := make([]string, shown)

	for i, name := range bundle.Submodules[:shown] {
		names[i] = strconv.QuoteToASCII(name)
	}

	noun, extra := "submodules", ""
	if total == 1 {
		noun = "submodule"
	}

	if total > shown {
		extra = fmt.Sprintf(", and %d more", total-shown)
	}

	_, err = fmt.Fprintf(out, "Left out: %d %s (%s%s).\n",
		total, noun, strings.Join(names, ", "), extra)

	return errors.Join(err)
}

func bundleSize(bytes int64) string {
	const step = 1000

	if bytes < step {
		return fmt.Sprintf("%d B", bytes)
	}

	value, unit := float64(bytes)/step, 0
	for ; value >= step && unit < 2; unit++ {
		value /= step
	}

	return fmt.Sprintf("%.1f %s", value, []string{"KB", "MB", "GB"}[unit])
}

// repositoryTail keeps only the newest bytes of the guest's error stream.
type repositoryTail struct {
	data [repositoryTailBytes]byte
	used int
}

func (tail *repositoryTail) Write(data []byte) (int, error) {
	keep := min(tail.used, max(0, repositoryTailBytes-len(data)))
	copy(tail.data[:], tail.data[tail.used-keep:tail.used])
	tail.used = keep + copy(tail.data[keep:], data[max(0, len(data)-repositoryTailBytes):])

	return len(data), nil
}

func (tail *repositoryTail) quoted() string {
	text := strings.TrimRight(string(tail.data[:tail.used]), " \t\r\n")

	return strconv.QuoteToASCII(text[max(0, len(text)-repositoryErrorSize):])
}
