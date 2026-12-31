// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workerapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/worker"
)

// Image asks the server once how far it is with the private image of a reserved instance. Its
// errors are a [workloads.ImageError] with afakt's own words, unless ctx has ended.
func (c Client) Image(
	ctx context.Context, claim workloads.Claim, arch string,
) (workloads.ImagePull, error) {
	call, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	body := worker.InstanceImageRequest{
		Id: claim.WorkerID, Run: int(claim.Run), Reservation: int(claim.Reservation),
		Architecture: worker.InstanceImageRequestArchitecture(arch),
	}

	reply, err := c.wire.PullInstanceImageWithResponse(call, claim.InstanceID, body)
	if err != nil {
		return workloads.ImagePull{}, imageFailure(ctx, err)
	}

	got := reply.JSON200
	if got == nil {
		return workloads.ImagePull{}, imageFailure(ctx, errUnexpectedResponse)
	}

	pull := workloads.ImagePull{Done: got.Ready, Progress: int64(got.Progress), Files: nil}

	if got.Files != nil {
		for _, file := range *got.Files {
			pull.Files = append(pull.Files, workloads.ImageFile{
				Digest: file.Digest, Size: int64(file.Size),
			})
		}
	}

	return pull, nil
}

// ImageFile opens one file of the private image of a reserved instance. Its caller closes it
// and checks the content. A read fails if the answer breaks off or stands still.
func (c Client) ImageFile(
	ctx context.Context, claim workloads.Claim, digest string,
) (io.ReadCloser, error) {
	params := worker.GetInstanceImageFileParams{
		Id: claim.WorkerID, Run: int(claim.Run), Reservation: int(claim.Reservation),
	}

	// The generated method without "WithResponse" leaves the body to be read as it arrives.
	answer, err := c.wire.GetInstanceImageFile(ctx, claim.InstanceID, digest, &params)
	if err != nil {
		return nil, imageFailure(ctx, err)
	}

	if answer.StatusCode != http.StatusOK {
		_ = answer.Body.Close()

		return nil, imageFailure(ctx, fmt.Errorf("%w (HTTP %d)", errUnexpectedResponse,
			answer.StatusCode))
	}

	return answer.Body, nil
}

// imageKinds are the codes of the server's pull that say more than that it failed.
func imageKinds() map[string]error {
	return map[string]error{
		"ImageTokenMissing": workloads.ErrNoImageToken,
		"ImageTokenRefused": workloads.ErrImageRefused,
		"ImageNotFound":     workloads.ErrImageNotFound,
		"ImageNotSigned":    workloads.ErrImageUnsigned,
		"ImagePullFailed":   workloads.ErrImagePull,
	}
}

// imageFailure says why the server didn't give the image. A problem of the server's pull
// keeps its words, which are afakt's own.
func imageFailure(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return errors.Join(ctx.Err())
	}

	failed := &workloads.ImageError{
		Kind: workloads.ErrImagePull, Reason: "the worker couldn't get the image from the server",
	}

	problem, ok := errors.AsType[*sdk.Error](err)
	if ok && problem.Status == http.StatusBadGateway {
		kind, known := imageKinds()[problem.Problem.Code]
		if known {
			failed.Kind, failed.Reason = kind, problem.Problem.Detail
		}
	}

	return errors.Join(failed, err)
}
