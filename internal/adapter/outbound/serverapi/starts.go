// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/errs"
)

// The server's last words about a start that a worker means to take.
const (
	notFound            = "not-found"
	claimNotAccepted    = "claim-not-accepted"
	preparationRefused  = "preparation-not-accepted"
	refusalNotAccepted  = "refusal-not-accepted"
	startRequestTimeout = 20 * time.Second
)

// Preparation asks on link.sock what a start that's reserved for the worker
// needs. A [worker.RefusalError] is the server's last word.
func (c *Client) Preparation(ctx context.Context, claim worker.Claim) (worker.Preparation, error) {
	var (
		needs  worker.Preparation
		answer serverv1.StartPreparation
	)

	query := url.Values{
		"id":          {claim.WorkerID},
		"run":         {strconv.FormatUint(claim.Run, 10)},
		"reservation": {strconv.FormatUint(claim.Reservation, 10)},
	}
	path := startsPath + url.PathEscape(claim.StartID) + "/preparation?" + query.Encode()
	ask := call{http.MethodGet, path, nil, startRequestTimeout, maxAnswer, true}

	err := c.do(ctx, ask, &answer)
	if err != nil {
		return needs, final(err, preparationRefused)
	}

	needs.WorkloadID, needs.Image, needs.ImageDigest = answer.WorkloadID, answer.Image,
		answer.ImageDigest
	needs.VCPUs, needs.Memory = answer.Resources.Vcpus, answer.Resources.Memory

	for _, disk := range answer.Disks {
		size, err := worker.ParseBytes(disk.Size)
		if err != nil {
			return needs, fmt.Errorf("read the size of the %s disk: %w", disk.Name, err)
		}

		switch disk.Name {
		case serverv1.StartDiskNameWorkspace:
			needs.WorkspaceBytes = size
		case serverv1.StartDiskNameScratch:
			needs.ScratchBytes = size
		}
	}

	return needs, nil
}

// Claim takes a reserved start on link.sock, or gets the same answer as before.
// A [worker.RefusalError] is the server's last word.
func (c *Client) Claim(ctx context.Context, claim worker.Claim) (worker.ClaimAnswer, error) {
	var (
		got    worker.ClaimAnswer
		answer serverv1.StartClaimAnswer
	)

	err := c.postStart(ctx, claim.StartID, "/claim", serverv1.StartClaimRequest{
		Id: claim.WorkerID, Run: number(claim.Run), Reservation: number(claim.Reservation),
	}, &answer)
	if err != nil {
		return got, final(err, claimNotAccepted)
	}

	if ended := answer.Ended; ended != nil {
		got.Ended = &worker.Disposition{Outcome: string(ended.Outcome), Reason: ""}
		if ended.Reason != nil {
			got.Ended.Reason = *ended.Reason
		}

		return got, nil
	}

	receipt := answer.Receipt
	if receipt == nil {
		return got, coded("invalid-answer", "the server's answer to a claim has nothing in it")
	}

	got.Command = receipt.Command
	got.Receipt.Control, got.Receipt.Run = int64(receipt.Control), uint64(max(receipt.Run, 0))
	got.Receipt.Stopped = receipt.Stopped

	var claimed, deadline, expires error

	got.Receipt.ClaimedAt, claimed = moment(&receipt.ClaimedAt)
	got.Receipt.Deadline, deadline = moment(receipt.Deadline)
	got.Receipt.ExpiresAt, expires = moment(receipt.ExpiresAt)

	return got, errors.Join(claimed, deadline, expires)
}

// Refuse says on link.sock that the worker doesn't take a reserved start.
func (c *Client) Refuse(ctx context.Context, refusal worker.Refusal) error {
	message := serverv1.StartRefusal{
		Id: refusal.WorkerID, Run: number(refusal.Run), Reservation: number(refusal.Reservation),
		Reason: refusal.Reason, Message: nil,
	}
	if text := worker.CleanText(refusal.Message); text != "" {
		message.Message = &text
	}

	var answer serverv1.StartReportAnswer

	return final(
		c.postStart(ctx, refusal.StartID, "/refusal", message, &answer),
		refusalNotAccepted,
	)
}

func (c *Client) postStart(
	ctx context.Context, startID, message string, content, answer any,
) error {
	body, err := json.Marshal(content)
	if err != nil {
		return errors.Join(err)
	}

	path := startsPath + url.PathEscape(startID) + message

	return c.do(
		ctx,
		call{http.MethodPost, path, body, startRequestTimeout, maxAnswer, true},
		answer,
	)
}

// final turns the server's last word, not-found or the refusal of this route,
// into a [worker.RefusalError]. Any other error can pass.
func final(err error, refusal string) error {
	problem, ok := errors.AsType[*errs.CodeError](err)
	if ok && (problem.Code == notFound || problem.Code == refusal) {
		return worker.RefusalError{Answer: problem.Code}
	}

	if errors.Is(err, workload.ErrNotFound) {
		return worker.RefusalError{Answer: notFound}
	}

	return err
}

// moment reads a time in RFC 3339 that a message may leave out.
func moment(text *string) (time.Time, error) {
	if text == nil {
		return time.Time{}, nil
	}

	instant, err := time.Parse(time.RFC3339Nano, *text)
	if err != nil {
		return time.Time{}, fmt.Errorf("read a time of the server: %w", err)
	}

	return instant, nil
}
