// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverapi

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/url"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/support/errs"
)

const startsPath = "/v1/starts/"

// Outcome says on link.sock how the main process of a claimed start ended, while
// its virtual machine may still exist. A [worker.RefusalError] is the server's last
// word.
func (c *Client) Outcome(ctx context.Context, report worker.OutcomeReport) error {
	return c.tell(ctx, report.StartID, "/outcome", serverv1.StartOutcomeReport{
		Id: report.WorkerID, Run: number(report.Run), Reservation: number(report.Reservation),
		Result: startResult(report.Result),
	})
}

// End says on link.sock that the virtual machine of a claimed start is gone. A
// [worker.RefusalError] is the server's last word.
func (c *Client) End(ctx context.Context, report worker.EndReport) error {
	return c.tell(ctx, report.StartID, "/end", serverv1.StartEndReport{
		Id: report.WorkerID, Run: number(report.Run), Reservation: number(report.Reservation),
		Result: startResult(report.Result), CreationMarker: report.CreationMarker,
	})
}

// tell sends one message about a start.
func (c *Client) tell(ctx context.Context, startID, message string, content any) error {
	const limit = 20 * time.Second

	body, err := json.Marshal(content)
	if err != nil {
		return errors.Join(err)
	}

	path := startsPath + url.PathEscape(startID) + message
	ask := call{http.MethodPost, path, body, limit, maxAnswer, true}

	var answer serverv1.StartReportAnswer

	err = c.do(ctx, ask, &answer)

	problem, coded := errors.AsType[*errs.CodeError](err)
	if !coded {
		return err
	}

	// A repeat of these gets the same answer. Any other error can pass.
	switch problem.Code {
	case "not-found", "outcome-not-accepted", "end-not-accepted":
		return worker.RefusalError{Answer: problem.Code}
	default:
		return err
	}
}

func number(value uint64) int { return int(min(value, math.MaxInt64)) }

// startResult puts how a start ran into its form on the wire.
func startResult(result worker.Result) serverv1.StartResult {
	wire := serverv1.StartResult{
		ExitCode: result.ExitCode, Reason: nil,
		StartedAt: stamp(result.StartedAt), FinishedAt: stamp(result.FinishedAt),
		Stdout: stream(result.Stdout), Stderr: stream(result.Stderr),
	}
	if result.Reason != "" {
		wire.Reason = &result.Reason
	}

	return wire
}

func stream(output worker.ResultStream) serverv1.StartStreamResult {
	return serverv1.StartStreamResult{Size: int(output.Size), Missing: output.Missing}
}
