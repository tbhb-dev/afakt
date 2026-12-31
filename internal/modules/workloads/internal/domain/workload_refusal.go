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
	// Every other one only holds now, on this worker or on its server.
	DiskFull            = "disk-full"
	RegistryUnreachable = "registry-unreachable"
	ImageElsewhere      = "image-in-another-cache"
	// The server couldn't pull the image, or the worker couldn't get it from the server.
	ImageTokenMissing = "image-token-missing"
	ImageTokenRefused = "image-token-refused"
	ImageNotSigned    = "image-not-signed"
	ImagePullFailed   = "image-pull-failed"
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
