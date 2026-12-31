// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"strings"
	"time"
	"unicode"
)

// The reasons for which a worker refuses an instance. A reason that's in neither
// group counts as one that another try can get past.
const (
	// ImageNotFound and ImageInvalid say that no worker could ever run an instance.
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

// Permanent says whether no worker could ever run an instance that got this reason.
func Permanent(reason string) bool {
	return reason == ImageNotFound || reason == ImageInvalid
}

// The delays before an instance gets another try.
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

// keptHead is how much of the start of a text [ShortText] keeps.
const keptHead = 60

// ShortText cuts text from the middle until it has at most [MaxRefusalText]
// characters, because a worker's error ends with the path of its log.
func ShortText(text string) string {
	const gap = " ... "

	runes := []rune(strings.ToValidUTF8(text, " "))
	if len(runes) <= MaxRefusalText {
		return string(runes)
	}

	tail := MaxRefusalText - keptHead - len(gap)

	return string(runes[:keptHead]) + gap + string(runes[len(runes)-tail:])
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
