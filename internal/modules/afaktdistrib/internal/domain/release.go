// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package release has what afakt's release list says, and what afaktup knows of
// the installed versions.
package release

import "time"

// Platform locates one platform's bundle. Its Address is the registry artifact
// that holds every bundle and .sigstore.json file, as registry/repository@sha256:…,
// and its Digest is the bundle's own. So from one fixed reference, a host reads
// the artifact's manifest, and finds the bundle and its signature by file name.
type Platform struct {
	Address string `json:"address"`
	Digest  string `json:"digest"`
	Size    int64  `json:"size"`
}

// Release is the descriptor that clients download.
type Release struct {
	Version   string              `json:"version"`
	Commit    string              `json:"commit"`
	Sequence  int64               `json:"sequence"`
	Identity  string              `json:"identity"`
	Platforms map[string]Platform `json:"platforms"`
}

// Program names a link in the root folder of the installation. Each leads to the
// folder of a version. They move apart from each other, so that a new afaktup can
// repair a broken afakt.
type Program string

const (
	// Current is the version whose afakt runs.
	Current Program = "current"
	// Updater is the version whose afaktup runs.
	Updater Program = "updater"
)

// Status is what a check finds.
type Status struct {
	Current, Updater string // Empty before the first install.
	Newest           string
	Update           bool // One of the two is older than the newest, or missing.
}

// Record is how the last run ended. Every version of afaktup reads what an earlier
// one wrote, and nobody is there to delete it on an unattended host. So this is
// the one exception to "no old formats": fields only get added, and a record that
// can't be read is empty.
//
//nolint:tagliatelle // As the CLI's own JSON.
type Record struct {
	LastRun time.Time `json:"last_run,omitzero"`
	Error   string    `json:"error,omitempty"`
	// The rest is about the release that failed, and only that one waits.
	Release  string    `json:"release,omitempty"`
	Failures int       `json:"failures,omitempty"`
	RetryAt  time.Time `json:"retry_at,omitzero"`
}
