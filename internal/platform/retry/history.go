// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package retry

import (
	"cmp"
	"context"
	"errors"
	"time"

	"go.tbhb.dev/afakt/internal/modules/faults"
)

// history keeps the faults that the tries met, and reports what became of them.
type history struct {
	opts  Options
	tries int              //exhaustruct:optional
	open  []*faults.Report //exhaustruct:optional
}

// meet keeps the fault that err names. It returns the report of a new one, and nil otherwise.
func (h *history) meet(err error) *faults.Report {
	fault, namedSubject, cause := faults.Named(err)
	if cause == nil {
		return nil
	}

	subject := cmp.Or(namedSubject, h.opts.Subject)

	for _, known := range h.open {
		if known.Fault == fault && known.Subject == subject {
			known.LastError = cause.Error()

			return nil
		}
	}

	report := &faults.Report{
		Fault: fault, Subject: subject, State: faults.Handling, Since: time.Now(),
		Tries: h.tries, LastError: cause.Error(), Source: h.opts.Operation,
	}
	h.open = append(h.open, report)

	return report
}

// retry notes that another try follows err.
func (h *history) retry(ctx context.Context, err error) {
	if report := h.meet(err); report != nil && !errors.Is(ctx.Err(), context.Canceled) {
		h.report(ctx, report, faults.Handling)
	}
}

// finish notes that err is the last result, and returns what it means. It looks at ctx only once, so that the reports,
// the span, and the caller's error agree. Only a try that worked shows that the faults are over.
func (h *history) finish(ctx context.Context, err error) outcome {
	h.meet(err)

	result, state := failed, faults.Unresolved

	switch {
	case err == nil && h.tries > 1:
		result, state = recovered, faults.Ended
	case err == nil:
		result = worked
	case errors.Is(ctx.Err(), context.Canceled):
		return canceled // This caller wants no more news of a failure.
	}

	for _, report := range h.open {
		h.report(ctx, report, state)
	}

	return result
}

func (h *history) report(ctx context.Context, report *faults.Report, state faults.State) {
	if h.opts.Reporter == nil {
		return
	}

	report.State, report.Tries = state, h.tries
	h.opts.Reporter.Report(ctx, *report)
}
