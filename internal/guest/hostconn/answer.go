// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hostconn

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"strings"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

// cutOff is the error of a call whose context has ended.
func cutOff(ctx context.Context) error {
	switch why := context.Cause(ctx); {
	case errors.Is(why, errCanceled):
		return failure(guestv1.ErrorCodeCancelled, "canceled", errCanceled)
	case errors.Is(why, context.DeadlineExceeded):
		return failure(guestv1.ErrorCodeDeadlineExceeded, "deadline_exceeded", errTimeout)
	default:
		return failure(guestv1.ErrorCodeUnavailable, "session_lost", errLost)
	}
}

// answer sends the response to one request, and returns why the call failed or
// its response wasn't sent. A response that can't be sent is dropped: the
// session is lost then, or ends now.
func (s *server) answer(request guestv1.RequestId, result any, failed error) error {
	message, failed := encode(request, result, failed)

	err := s.session.Send(message)
	if err != nil {
		s.session.end()
	}

	return errors.Join(failed, err)
}

// encode builds the response to one request, and returns the error that it
// reports. The host gets the error's text too, as valid UTF-8 and cut to maxText.
func encode(request guestv1.RequestId, result any, failed error) ([]byte, error) {
	if failed == nil {
		var message []byte

		body, err := json.Marshal(result)
		if err == nil {
			message, err = json.Marshal(guestv1.ResultResponse{
				Id: request, Jsonrpc: guestv1.VersionN20, Result: body,
			})
		}

		if err == nil && len(message) <= shared.MaxMessage {
			return message, nil
		}

		failed = failure(guestv1.ErrorCodeInternal, "result_too_large", cmp.Or(err, errSize))
	}

	known := failure(guestv1.ErrorCodeInternal, "internal", failed)
	errors.As(failed, &known) // leaves it as it is without one

	text := strings.ToValidUTF8(failed.Error(), "\uFFFD")
	text = strings.ToValidUTF8(text[:min(len(text), maxText)], "") // drops half a character
	message, err := json.Marshal(guestv1.ErrorResponse{
		Id: request, Jsonrpc: guestv1.VersionN20,
		Error: guestv1.Error{
			Code: known.Code, Data: guestv1.ErrorData{Reason: known.Reason}, Message: text,
		},
	})

	return message, cmp.Or(err, failed) //nolint:wrapcheck // no message ends the session
}
