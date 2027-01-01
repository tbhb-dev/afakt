// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
	api "go.tbhb.dev/afakt/sdk/go/worker"
)

// ImageFileRoute is the pattern of the route that sends a file of the private image. A file
// can be large, so the server of the mux has to give it no time limit.
const ImageFileRoute = "GET /v1/workload-instances/{id}/image/files/{digest}"

// removalCheck is how often a transfer of a file asks whether somebody has removed its
// worker.
const removalCheck = time.Second

const (
	noImageFile     = "no such file"
	notFound        = "NotFound" // The code of each answer about what the sender can't see.
	unknownInstance = "no such instance"
)

var errStops = errors.New("the server stops, or the caller has left or lost its right")

// PullInstanceImage has the server pull the private image of an instance, and says how far
// the pull is.
func (h *Handler) PullInstanceImage(
	ctx context.Context, request PullInstanceImageRequestObject,
) (PullInstanceImageResponseObject, error) {
	body := request.Body

	claim, err := claimOf(ctx, request.Id, body.Run, body.Reservation)
	if err != nil {
		return nil, err
	}

	pulled, err := h.workloads.Image(ctx, claim, string(body.Architecture))
	if err != nil {
		return nil, pullFailure(err)
	}

	answer := PullInstanceImage200JSONResponse{
		Ready: pulled.Done, Progress: int(pulled.Progress), Files: nil,
	}

	if pulled.Done {
		files := make([]api.InstanceImageFile, 0, len(pulled.Files))
		for _, file := range pulled.Files {
			files = append(files, api.InstanceImageFile{Digest: file.Digest, Size: int(file.Size)})
		}

		answer.Files = &files
	}

	return answer, nil
}

// pullFailure answers a pull that didn't work. The words are all afakt's own, because the
// worker shows them to a person.
func pullFailure(err error) error {
	for _, known := range []struct {
		err    error
		status int
		code   string
		detail string
	}{
		{workloads.ErrClaimRefused, http.StatusNotFound, notFound, unknownInstance},
		{workloads.ErrWorkloadNotFound, http.StatusNotFound, notFound, unknownInstance},
		{workloads.ErrImageNotResolved, http.StatusConflict, "ImageNotResolved", err.Error()},
		{
			workloads.ErrNoImageToken, http.StatusBadGateway, "ImageTokenMissing",
			"the server has no usable GitHub packages token. Store one with " +
				"afakt-next secret create github-packages-token NAME",
		},
		{
			workloads.ErrImageRefused, http.StatusBadGateway, "ImageTokenRefused",
			"the registry refuses the server's GitHub packages token",
		},
		{
			workloads.ErrImageNotFound, http.StatusBadGateway, "ImageNotFound",
			"the registry doesn't have the image",
		},
		{
			workloads.ErrImageUnsigned, http.StatusBadGateway, "ImageNotSigned",
			"the image has no valid signature of its publisher",
		},
		{context.Canceled, http.StatusServiceUnavailable, "Cancelled", "the request was cancelled"},
	} {
		if errors.Is(err, known.err) {
			return problemdetails.New(known.status, known.code, known.detail)
		}
	}

	if failed, ok := errors.AsType[*workloads.ImageError](err); ok {
		detail := "the server's download of the image failed"
		if failed.Reason != "" {
			detail += ": " + failed.Reason
		}

		return problemdetails.New(http.StatusBadGateway, "ImagePullFailed", detail)
	}

	return err
}

// GetInstanceImageFile streams one file of the private image of an instance.
func (h *Handler) GetInstanceImageFile(
	ctx context.Context, request GetInstanceImageFileRequestObject,
) (GetInstanceImageFileResponseObject, error) {
	params := request.Params

	claim, err := claimOf(ctx, request.Id, params.Run, params.Reservation)
	if err != nil {
		return nil, err
	}

	part, err := h.workloads.ImageFile(ctx, claim, request.Digest)
	if err != nil {
		return nil, fileFailure(err)
	}

	size, err := part.Seek(0, io.SeekEnd)
	if err == nil {
		_, err = part.Seek(0, io.SeekStart)
	}

	if err != nil {
		return nil, errors.Join(err, part.Close())
	}

	return imageFile{
		part: part, size: size, stopping: httpserver.Stopping(ctx), left: ctx.Done(),
		recorded: h.stillRecorded(ctx, claim.WorkerID),
		release:  func() {}, // [Handler.whileProven] gives the file its own.
	}, nil
}

// stillRecorded returns a check for an answer that takes long to write, which fails once
// somebody has removed the worker, and when the records can't say. It asks them at most
// once in each removalCheck.
func (h *Handler) stillRecorded(ctx context.Context, workerID string) func() error {
	asked := time.Now()

	return func() error {
		if time.Since(asked) < removalCheck {
			return nil
		}

		asked = time.Now()
		_, err := h.join.Records.Worker(ctx, workerID)

		return errors.Join(err)
	}
}

// fileFailure answers a file that the server doesn't send. Each refusal is the same, so
// that it says nothing about other instances or images.
func fileFailure(err error) error {
	for _, unknown := range []error{
		workloads.ErrClaimRefused, workloads.ErrWorkloadNotFound, workloads.ErrImageNotFound,
		workloads.ErrImageNotResolved,
	} {
		if errors.Is(err, unknown) {
			return problemdetails.New(http.StatusNotFound, notFound, noImageFile)
		}
	}

	if errors.Is(err, context.Canceled) {
		return problemdetails.New(http.StatusServiceUnavailable, "Cancelled",
			"the request was cancelled")
	}

	return err
}

// imageFile is the answer with a file, which goes out as it's read.
type imageFile struct {
	part           io.ReadSeekCloser
	size           int64
	stopping, left <-chan struct{}
	recorded       func() error // Fails once the worker is gone from the records.
	release        func()       // Ends the context of left, once the file is written.
}

// VisitGetInstanceImageFileResponse writes the answer. A transfer that stops in the middle
// breaks off the answer, so that the caller can't take it for the whole file, and the
// server records the request as failed. The error goes nowhere, because the answer has
// begun. The status goes out with the first byte, so a file that stops before it has none.
func (f imageFile) VisitGetInstanceImageFileResponse(writer http.ResponseWriter) error {
	defer f.release()
	defer func() { _ = f.part.Close() }()

	writer.Header().Set("Content-Type", "application/octet-stream")
	writer.Header().Set("Content-Length", strconv.FormatInt(f.size, 10))

	_, err := io.CopyN(writer, f, f.size)
	if err != nil {
		panic(http.ErrAbortHandler)
	}

	return nil
}

// Read reads the file until the server stops, the caller leaves, the caller's
// certificate ends, or somebody removes the worker.
func (f imageFile) Read(data []byte) (int, error) {
	select {
	case <-f.stopping:
		return 0, errStops
	case <-f.left:
		return 0, errStops
	default:
	}

	err := f.recorded()
	if err != nil {
		return 0, errors.Join(errStops, err)
	}

	return f.part.Read(data)
}
