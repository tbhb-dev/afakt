// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverapi

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	// inputLimit is what a download of an input may take, the server's own limit
	// and a moment.
	inputLimit  = workload.InputTransferTime + 10*time.Second
	digestField = "Afakt-Content-Digest"
	// The server's last words about an input that it no longer has.
	inputDamaged = "input-damaged"
)

var errInput = errors.New("the input didn't arrive whole")

// Input downloads the input of a claimed start on link.sock. It returns the
// whole bytes, with the size and the SHA-256 that the server said, or an error.
// A start without input has an empty one. A [worker.RefusalError] says that the
// server doesn't have the input anymore.
func (c *Client) Input(ctx context.Context, claim worker.Claim) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, inputLimit)
	defer cancel()

	data, err := c.input(ctx, claim)
	if err != nil {
		return nil, fmt.Errorf("download the input: %w", err)
	}

	return data, nil
}

func (c *Client) input(ctx context.Context, claim worker.Claim) ([]byte, error) {
	query := url.Values{
		"id":          {claim.WorkerID},
		"run":         {strconv.FormatUint(claim.Run, 10)},
		"reservation": {strconv.FormatUint(claim.Reservation, 10)},
	}
	path := startsPath + url.PathEscape(claim.StartID) + "/input?" + query.Encode()

	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		"http://afakt"+path,
		http.NoBody,
	)
	if err != nil {
		return nil, errors.Join(err)
	}

	conn, err := c.open(ctx)
	if err != nil {
		return nil, err
	}

	defer func() { _ = conn.Close() }()

	response, err := c.transport(conn).RoundTrip(request)
	if err != nil {
		return nil, errors.Join(err)
	}

	defer func() { _ = response.Body.Close() }()

	switch response.StatusCode {
	case http.StatusNoContent:
		return []byte{}, nil
	case http.StatusOK:
		return whole(response)
	default:
		return nil, inputRefusal(response)
	}
}

// whole reads the body of an answer with an input, and checks its size and
// digest.
func whole(response *http.Response) ([]byte, error) {
	size := response.ContentLength
	if size < 0 || size > workload.MaxInputSize {
		return nil, fmt.Errorf("%w: %d bytes", errInput, size)
	}

	data, err := io.ReadAll(io.LimitReader(response.Body, size+1))
	if err != nil {
		return nil, errors.Join(errInput, err)
	}

	if int64(len(data)) != size || workload.Digest(data) != response.Header.Get(digestField) {
		return nil, fmt.Errorf("%w: %d of %d bytes, or another digest", errInput, len(data), size)
	}

	return data, nil
}

// inputRefusal is the error of an answer without an input.
func inputRefusal(response *http.Response) error {
	var problem struct {
		Code string `json:"code"`
	}

	err := json.UnmarshalRead(io.LimitReader(response.Body, maxAnswer), &problem)

	switch {
	case err != nil:
		return fmt.Errorf("%w: status %d", errInput, response.StatusCode)
	case problem.Code == inputDamaged || problem.Code == notFound:
		return worker.RefusalError{Answer: problem.Code}
	default:
		return fmt.Errorf("%w: %s", errInput, problem.Code)
	}
}
