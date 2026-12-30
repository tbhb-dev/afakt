// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package apiroute

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/platform/problemdetails"
)

// Cancelled is the code of a request that was cancelled, which is no failure of the server.
const Cancelled = "Cancelled"

// Known says how the API answers an error of a module. The detail is in afakt's own words.
type Known struct {
	Cause        error
	Status       int
	Code, Detail string
}

// On is the entry for one error.
func On(cause error, status int, code, detail string) Known {
	return Known{Cause: cause, Status: status, Code: code, Detail: detail}
}

// Find returns the problem of the first entry that err is, or nil if err is none of them.
func Find(known []Known, err error) *problemdetails.Error {
	for _, one := range known {
		if errors.Is(err, one.Cause) {
			return problemdetails.New(one.Status, one.Code, one.Detail)
		}
	}

	return nil
}

// Respond answers the error of a method with problem, or as a failure of the server if
// problem is nil. The log gets logged for a failure of the server, unless the request was
// cancelled.
func Respond(
	problems problemdetails.Errors, writer http.ResponseWriter, request *http.Request,
	problem *problemdetails.Error, logged error,
) {
	switch {
	case problem == nil:
		problems.Response(writer, request, logged)
	case problem.Code == Cancelled:
		problems.Request(writer, request, problem)
	default:
		problems.Response(writer, request, fmt.Errorf("%w: %w", problem, logged))
	}
}

// Count writes a number that counts up, such as a version or a revision, as the API's
// types have it.
func Count(number uint64) int {
	if number > math.MaxInt {
		return math.MaxInt
	}

	return int(number)
}

// Code writes a module's name of a state or a reason, such as needs-rotation, as the API
// does: NeedsRotation.
func Code(name string) string {
	var written strings.Builder

	for word := range strings.SplitSeq(name, "-") {
		if word != "" {
			written.WriteString(strings.ToUpper(word[:1]) + word[1:])
		}
	}

	return written.String()
}

// Time writes an instant in RFC 3339, and nothing for one that hasn't happened.
func Time(instant time.Time) string {
	if instant.IsZero() {
		return ""
	}

	return instant.UTC().Format(time.RFC3339)
}
