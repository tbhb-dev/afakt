// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package run

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"strconv"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverfailure"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

// prepare stores the input, if there is one. The server has no workload yet, so a
// signal or a terminal that's gone until then ends the run at once.
func prepare(ctx context.Context, server Server, request Request) (Spec, error) {
	if request.Input == nil {
		return request.Spec, nil
	}

	storing, cancel := context.WithCancel(ctx)
	defer cancel()

	type result struct {
		spec Spec
		err  error
	}

	stored := make(chan result, 1)

	go func() {
		spec, err := withInput(storing, server, request)
		stored <- result{spec, err}
	}()

	select {
	case got := <-stored:
		return got.spec, tool(got.err)
	case <-request.Signals.Interrupts:
		return request.Spec, tool(new(cli.CancelError))
	case <-request.Signals.Gone:
		return request.Spec, &cutError{why: terminalGone, hint: ""}
	}
}

// maxInput is the most bytes that the server stores as one input.
const maxInput = 8 << 20

var errInputTooLarge = cli.NewCodeError("content-too-large",
	"standard input is over 8 MiB, the most that a command can get")

// withInput is the spec of the request, with a reference to its input once the
// server has all of it.
func withInput(ctx context.Context, server Server, request Request) (Spec, error) {
	spec := request.Spec

	var err error

	spec.StdinContent, err = storeInput(ctx, server, request.Input)

	return spec, err
}

// storeInput reads source to its end, and stores it on the server.
func storeInput(
	ctx context.Context, server Server, source io.Reader,
) (*workloads.WorkloadContentRef, error) {
	data, err := readInput(ctx, source)
	if err != nil {
		return nil, err
	}

	sum := sha256.Sum256(data)
	params := &workloads.CreateWorkloadInputParams{
		Size: strconv.Itoa(len(data)), Digest: "sha256:" + hex.EncodeToString(sum[:]),
	}

	response, err := server.CreateWorkloadInputWithBodyWithResponse(
		ctx, params, "application/octet-stream", bytes.NewReader(data),
	)
	if err != nil {
		return nil, serverfailure.ServerError(err)
	}

	if response.JSON201 == nil {
		return nil, serverfailure.AnswerError()
	}

	return response.JSON201, nil
}

// readInput reads all of source, unless ctx ends first. A read of a terminal or a
// pipe can't be canceled, so it goes on until the program ends.
func readInput(ctx context.Context, source io.Reader) ([]byte, error) {
	type result struct {
		data []byte
		err  error
	}

	read := make(chan result, 1)

	go func() {
		data, err := io.ReadAll(io.LimitReader(source, maxInput+1))
		read <- result{data, err}
	}()

	select {
	case <-ctx.Done():
		return nil, interruptError(ctx)
	case got := <-read:
		switch {
		case got.err != nil:
			return nil, fmt.Errorf("read standard input: %w", got.err)
		case len(got.data) > maxInput:
			return nil, errInputTooLarge
		}

		return got.data, nil
	}
}
