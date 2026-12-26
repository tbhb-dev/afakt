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

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	repositoryLimit     = 5 * time.Minute
	repositoryTailBytes = 2 << 10
	repositoryErrorSize = 256
	commandNotFound     = 127

	workspaceDir = "/workspace" // The folder for a person's files, in every workload.
)

//go:embed repository.sh
var repositoryScript string

var errRepositoryCopy = errors.New("copy repository into workload")

// Repository reads the repositories on this computer.
type Repository interface {
	// Bundle makes a bundle with the files of the commit that's checked out in
	// folder. The caller closes it.
	Bundle(ctx context.Context, folder string) (workload.BundleInfo, io.ReadCloser, error)
}

// RepositoryTarget is the new workload that a repository is copied into.
type RepositoryTarget interface {
	// Launch prepares the workload, calls before, and boots the workload if before
	// returns no error. It returns the workload's ID and its guest.
	Launch(ctx context.Context, before func() error) (string, port.Guest, error)
}

// sendRepository checks out the bundle in a fresh workspace. The caller owns
// the workload and its cleanup.
func sendRepository(
	ctx context.Context,
	guest port.Guest,
	info workload.BundleInfo,
	bundle io.Reader,
) error {
	ctx, cancel := context.WithTimeout(ctx, repositoryLimit)
	defer cancel()

	stderr := new(repositoryTail)

	proc, err := guest.Start(ctx, workload.Command{
		Args: []string{
			"/bin/sh",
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

	ended := passBundle(bundle, proc.Stdin())
	done := async(proc.Wait)

	select {
	case err := <-ended:
		if err != nil {
			killErr := stopRepositoryCopy(ctx, proc)

			cancel()
			<-done

			return errors.Join(fmt.Errorf("%w: read bundle: %w", errRepositoryCopy, err), killErr)
		}

		// Close can wait for a shell that reads slowly, and must not hold up its end.
		go func() { _ = proc.Stdin().Close() }()
	case result := <-done:
		return repositoryResult(ctx, result, stderr)
	}

	return repositoryResult(ctx, <-done, stderr)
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

// passBundle starts to copy bundle to dest. The channel gets the end of the bundle
// as nil, or a failure to read it. It gets nothing after a failed write, because the
// exit status then says how the copy went.
func passBundle(bundle io.Reader, dest io.Writer) <-chan error {
	ended, input := make(chan error, 1), &shellInput{dest: dest, failed: false}

	go func() {
		_, err := io.Copy(input, bundle)
		if !input.failed {
			ended <- err
		}
	}()

	return ended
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

func stopRepositoryCopy(ctx context.Context, proc port.Process) error {
	stopped := async(func() (struct{}, error) {
		err := proc.Signal(workload.Kill)
		// EOF after a failed kill could let the shell publish the copy.
		if err == nil {
			_ = proc.Stdin().Close()
		}

		return struct{}{}, errors.Join(err)
	})

	select {
	case result := <-stopped:
		if result.err != nil {
			return repositoryFailure(ctx, "stop", result.err)
		}

		return nil
	case <-ctx.Done():
		return repositoryFailure(ctx, "stop", ctx.Err())
	}
}

func repositoryFailure(ctx context.Context, step string, err error) error {
	if ctx.Err() != nil {
		return fmt.Errorf("%w: %w", errRepositoryCopy, ctx.Err())
	}

	text := err.Error()
	quoted := strconv.QuoteToASCII(text[:min(len(text), repositoryErrorSize)])

	return fmt.Errorf("%w: %s: %s", errRepositoryCopy, step, quoted)
}

func repositoryResult(
	ctx context.Context,
	result result[workload.Exit],
	stderr *repositoryTail,
) error {
	if result.err != nil || ctx.Err() != nil {
		return repositoryFailure(ctx, "wait", result.err)
	}

	code := result.value.Code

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
		made, file, bundleErr := repository.Bundle(ctx, path)
		if bundleErr != nil {
			return errors.Join(bundleErr)
		}

		info, bundle = made, file

		return writeRepositoryMessage(stderr, info)
	})
	if err != nil {
		return "", errors.Join(err)
	}

	if guest == nil {
		return "", fmt.Errorf("%w: workload %q did not launch", errRepositoryCopy, workloadID)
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

func killFailedCopy(ctx context.Context, guest port.Guest, workloadID string) error {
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
