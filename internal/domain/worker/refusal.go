// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"strings"
	"time"
	"unicode"
)

// The reasons for which a worker refuses a start. A reason that's in neither
// group counts as one that another try can get past.
const (
	// ImageNotFound and ImageInvalid say that no worker could ever run a start.
	ImageNotFound = "image-not-found"
	ImageInvalid  = "image-invalid"
	// DiskFull and the three after it only hold now, on this worker.
	DiskFull            = "disk-full"
	RegistryUnreachable = "registry-unreachable"
	ImageElsewhere      = "image-in-another-cache"
	PreparationFailed   = "preparation-failed"
	// NoProgress is what the server gives a preparation that got no further.
	NoProgress = "no-progress"
)

// MaxRefusalText is how many characters of a worker's text the server keeps.
const MaxRefusalText = 200

// Refusal is a worker's word that it doesn't take a reserved start.
type Refusal struct {
	Claim

	Reason, Message string
}

// Permanent says whether no worker could ever run a start that got this reason.
func Permanent(reason string) bool {
	return reason == ImageNotFound || reason == ImageInvalid
}

// The delays before a start gets another try.
const (
	firstRetry = time.Minute
	maxRetry   = 10 * time.Minute
)

// RetryDelay is the time until the next try after this many failed ones. It
// starts at a minute, and doubles up to ten minutes.
func RetryDelay(refusals int) time.Duration {
	delay := firstRetry
	for range max(refusals-1, 0) {
		delay *= 2
		if delay >= maxRetry {
			return maxRetry
		}
	}

	return delay
}

// CleanText makes a worker's text safe to store and to show. Each control and
// format character, and each line break, becomes a space, and it keeps at most
// [MaxRefusalText] characters.
func CleanText(text string) string {
	clean := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsGraphic(r) {
			return r
		}

		return ' '
	}, strings.ToValidUTF8(text, " ")))

	if runes := []rune(clean); len(runes) > MaxRefusalText {
		clean = strings.TrimSpace(string(runes[:MaxRefusalText]))
	}

	return clean
}

// RefusalError is the server's final answer that it takes no message about a start
// from this worker.
type RefusalError struct {
	// Answer is the server's code for it, such as not-found.
	Answer string
}

func (r RefusalError) Error() string { return "the server refused it for good: " + r.Answer }

// PreparationError says why a worker couldn't prepare a start, as one of the
// reasons of a [Refusal].
type PreparationError struct {
	Reason string
	Cause  error
}

func (e PreparationError) Error() string { return e.Reason + ": " + e.Cause.Error() }

// Unwrap returns what went wrong.
func (e PreparationError) Unwrap() error { return e.Cause }
