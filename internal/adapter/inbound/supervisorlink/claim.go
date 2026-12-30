// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisorlink

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/app/workers"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

// claim takes a worker's claim of a reserved start. The answer goes out only
// after the database has committed the claim.
func claim(log *slog.Logger, starts workers.Starts, timeout time.Duration) http.HandlerFunc {
	route := claimRoute{log: log, timeout: timeout, refused: "claim-not-accepted"}

	return route.serve(starts != nil, func(start string, checker *wirecheck.Checker, raw []byte) (
		worker.Claim, func(context.Context) (any, error),
	) {
		var none worker.Claim

		msg, err := wirecheck.Decode[serverv1.StartClaimRequest](checker, "StartClaimRequest", raw)
		if err != nil {
			return none, nil
		}

		asked, err := decodeClaim(start, msg.Id, msg.Run, msg.Reservation)
		if err != nil {
			return asked, nil
		}

		return asked, func(ctx context.Context) (any, error) {
			answer, err := starts.Claim(ctx, asked)

			return encodeClaim(answer), err
		}
	})
}

func encodeClaim(answer worker.ClaimAnswer) serverv1.StartClaimAnswer {
	var msg serverv1.StartClaimAnswer

	if ended := answer.Ended; ended != nil {
		msg.Ended = &serverv1.StartDisposition{
			Outcome: serverv1.StartDispositionOutcome(ended.Outcome), Reason: nil,
		}
		if ended.Reason != "" {
			msg.Ended.Reason = &ended.Reason
		}

		return msg
	}

	receipt := answer.Receipt
	msg.Receipt = &serverv1.StartClaimReceipt{
		Control: int(receipt.Control), Run: int(min(receipt.Run, maxNumber)),
		ClaimedAt: receipt.ClaimedAt.UTC().Format(time.RFC3339Nano), Deadline: nil,
		Stopped: receipt.Stopped, Command: append([]string{}, answer.Command...), ExpiresAt: nil,
	}

	if !receipt.ExpiresAt.IsZero() {
		msg.Receipt.ExpiresAt = new(receipt.ExpiresAt.UTC().Format(time.RFC3339Nano))
	}

	if !receipt.Deadline.IsZero() {
		msg.Receipt.Deadline = new(receipt.Deadline.UTC().Format(time.RFC3339Nano))
	}

	return msg
}

// refusal takes a worker's word that it doesn't take a reserved start.
func refusal(log *slog.Logger, starts workers.Starts, timeout time.Duration) http.HandlerFunc {
	route := claimRoute{log: log, timeout: timeout, refused: "refusal-not-accepted"}

	return route.serve(starts != nil, func(start string, checker *wirecheck.Checker, raw []byte) (
		worker.Claim, func(context.Context) (any, error),
	) {
		var none worker.Claim

		msg, err := wirecheck.Decode[serverv1.StartRefusal](checker, "StartRefusal", raw)
		if err != nil {
			return none, nil
		}

		asked, err := decodeClaim(start, msg.Id, msg.Run, msg.Reservation)
		if err != nil {
			return asked, nil
		}

		refused := worker.Refusal{Claim: asked, Reason: msg.Reason, Message: ""}
		if msg.Message != nil {
			refused.Message = *msg.Message
		}

		return asked, func(ctx context.Context) (any, error) {
			return serverv1.StartReportAnswer{}, starts.Refuse(ctx, refused)
		}
	})
}
