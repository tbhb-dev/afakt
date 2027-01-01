// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/httpapi/workload"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// ending is an instance that ends right after one step of a request's check, as its
// records and its open requests have it: an end cuts only what's open by then.
type ending struct {
	*standIn

	mu        sync.Mutex
	at, steps int
	//exhaustruct:optional
	entered, passed int
	ended, lived    bool
	cut             context.CancelFunc
}

func (e *ending) Current(
	ctx context.Context, workloadID string, number int64,
) (workloads.CurrentInstance, error) {
	e.mu.Lock()
	ended := e.ended
	e.step() // The end comes after the read.
	e.mu.Unlock()

	if ended {
		return workloads.CurrentInstance{}, workloads.ErrInstanceNotCurrent
	}

	return e.standIn.Current(ctx, workloadID, number)
}

func (e *ending) EnterRequest(ctx context.Context, _ string) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)

	e.mu.Lock()
	e.cut = cancel
	e.entered++
	e.step()
	e.mu.Unlock()

	return ctx, func() {
		e.mu.Lock()
		e.passed++
		e.mu.Unlock()

		cancel()
	}
}

func (e *ending) ServeModelRequest(
	_ http.ResponseWriter, request *http.Request, _, _ string,
) {
	e.mu.Lock()
	e.lived = request.Context().Err() == nil
	e.mu.Unlock()
}

func (*ending) RefuseModelRequest(writer http.ResponseWriter, status int, _, _ string) {
	writer.WriteHeader(status)
}

func (e *ending) step() {
	e.steps++

	if e.steps != e.at {
		return
	}

	e.ended = true

	if e.cut != nil {
		e.cut()
	}
}

// Never: a request that stays open because its instance ended during its check.
// Wherever in the check the end comes, the request is refused, or its context ends.
func TestModelRequestEndsDuringItsCheck(t *testing.T) {
	t.Parallel()

	// 0 is no end at all, and each other number is one step of the check.
	for point := range 4 {
		stand := new(ending)
		stand.standIn, stand.at = new(standIn), point
		stand.now, stand.vouched = time.Now(), time.Now()

		address := listen(t, &workload.API{
			Proofs: stand, Instances: stand, Requests: stand, Models: stand, Authority: stand,
			VouchClock: time.Now,
		}, new(lines))
		status := askModel(t, address+"/v1/llm/requests")

		stand.mu.Lock()

		if stand.ended && stand.lived {
			t.Errorf("an end after step %d leaves the request open", point)
		}

		if point == 0 && !stand.lived {
			t.Errorf("without an end, the request doesn't get through: %d", status)
		}

		if stand.entered != stand.passed {
			t.Errorf("an end after step %d: %d entered, %d released", point, stand.entered,
				stand.passed)
		}

		stand.mu.Unlock()
	}
}

func askModel(t *testing.T, address string) int {
	t.Helper()

	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, address, http.NoBody)
	if err != nil || request == nil {
		t.Fatal(err)

		return 0
	}

	request.Header.Set("Authorization", "Bearer made-up")

	response, err := http.DefaultClient.Do(request)
	if err != nil || response == nil {
		t.Fatal(err)

		return 0
	}

	defer func() { _ = response.Body.Close() }()

	return response.StatusCode
}
