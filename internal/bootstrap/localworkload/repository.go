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
