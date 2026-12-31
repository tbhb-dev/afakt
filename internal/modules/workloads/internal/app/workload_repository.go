// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"errors"
	"fmt"
	"io"
	"strconv"

	_ "embed"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// workspaceDir is the folder for a person's files, in every workload.
const workspaceDir = "/workspace"

// shellPath is a shell that every image has.
const shellPath = "/bin/sh"

//go:embed repository.sh
var repositoryScript string

//go:embed run-in-repository.sh
var runInRepositoryScript string

var errBundleSize = errors.New("its data doesn't have its size")

// runInRepository returns what a new workload runs and reads to check out bundle in
// folder first, and then run command there with stdin. It refuses data that doesn't have
// the bundle's size: the rest would come from stdin, or go to command.
func runInRepository(
	folder string,
	bundle workloads.BundleInfo,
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

	return UnknownStatus, errors.Join(workloads.ErrNotCheckedOut, err)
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

// DeletionAdvice adds to the error of a deletion that left files how to finish it.
// A `run --rm` hasn't shown the ID before.
func DeletionAdvice(workloadID string, err error) error {
	if errors.Is(err, workloads.ErrFilesLeft) {
		return fmt.Errorf("delete workload %q: %w: fix that, and run "+
			"'afakt workload delete --local %s'", workloadID, err, workloadID)
	}

	return errors.Join(err)
}
