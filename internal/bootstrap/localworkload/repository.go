// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	_ "embed"

	"go.tbhb.dev/afakt/internal/adapter/outbound/gitbundle"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	repositoryLimit     = 5 * time.Minute
	repositoryTailBytes = 2 << 10
	repositoryErrorSize = 256
	commandNotFound     = 127
)

//go:embed repository.sh
var repositoryScript string

var errRepositoryCopy = errors.New("copy repository into workload")

// sendRepository checks out the bundle in a fresh workspace. The caller owns
// the workload and its cleanup.
func sendRepository(
	ctx context.Context,
	guest port.Guest,
	folder string,
	bundle *gitbundle.Bundle,
) error {
	return sendRepositoryInput(ctx, guest, folder, bundle.Format, bundle.Commit, bundle.File)
}

func sendRepositoryInput(
	ctx context.Context,
	guest port.Guest,
	folder, format, commit string,
	src io.Reader,
) error {
	ctx, cancel := context.WithTimeout(ctx, repositoryLimit)
	defer cancel()

	stderr := new(repositoryTail)

	proc, err := guest.Start(ctx, workload.Command{
		Args: []string{"/bin/sh", "-c", repositoryScript, "sh", folder, format, commit},
		Dir:  "/",
		TTY:  false,
		Size: nil,
		Env:  []string{"GIT_LFS_SKIP_SMUDGE=1", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C"},
	}, io.Discard, stderr)
	if err != nil {
		return repositoryFailure(ctx, "start", err)
	}

	input := passInput(src, proc.Stdin())
	done := async(proc.Wait)

	select {
	case err := <-input.ended:
		if err != nil {
			killErr := stopRepositoryCopy(ctx, proc)

			cancel()
			<-done

			return errors.Join(fmt.Errorf("%w: read bundle: %w", errRepositoryCopy, err), killErr)
		}

		input.end()
	case result := <-done:
		return repositoryResult(ctx, result, stderr)
	}

	return repositoryResult(ctx, <-done, stderr)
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

// deletion adds to the error of a deletion that left files how to finish it. A
// `run --rm` hasn't shown the ID before.
func deletion(workloadID string, err error) error {
	if errors.Is(err, workload.ErrFilesLeft) {
		return fmt.Errorf("delete workload %q: %w: fix that, and run "+
			"'afakt workload delete --local %s'", workloadID, err, workloadID)
	}

	return errors.Join(err)
}

type repositoryCreate struct {
	makeBundle func(ctx context.Context, path string) (*gitbundle.Bundle, error)
	create     func(ctx context.Context, launch func() error) (string, error)
	launch     func(ctx context.Context) (port.Guest, error)
	send       func(ctx context.Context, guest port.Guest, folder string, bundle *gitbundle.Bundle) error
}

// createRepository bundles path, reports what will be copied, launches the
// workload, and unpacks the bundle in /workspace. On any failed or canceled
// copy it kills the workload with an uncanceled context.
func createRepository(
	ctx context.Context,
	path string,
	stderr io.Writer,
	steps repositoryCreate,
) (string, error) {
	var (
		bundle *gitbundle.Bundle
		guest  port.Guest
	)

	defer func() {
		if bundle != nil {
			_ = bundle.Close()
		}
	}()

	workloadID, err := steps.create(ctx, func() error {
		made, bundleErr := steps.makeBundle(ctx, path)
		if bundleErr != nil {
			return bundleErr
		}

		bundle = made

		msgErr := writeRepositoryMessage(stderr, bundle)
		if msgErr != nil {
			return msgErr
		}

		launched, launchErr := steps.launch(ctx)
		if launchErr != nil {
			return launchErr
		}

		guest = launched

		return nil
	})
	if err != nil {
		return "", err
	}

	if guest == nil {
		return "", fmt.Errorf("%w: workload %q did not launch", errRepositoryCopy, workloadID)
	}

	err = steps.send(ctx, guest, workspaceDir, bundle)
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
		return deletion(workloadID, err)
	}

	return fmt.Errorf("delete workload %q: %w: run 'afakt workload delete --local %s'",
		workloadID, err, workloadID)
}

func writeRepositoryMessage(out io.Writer, bundle *gitbundle.Bundle) error {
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
