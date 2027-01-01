// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"crypto"
	"time"
)

// WorkerTokenLifetime is how long a worker can join with a token after its creation.
const WorkerTokenLifetime = 5 * time.Minute

// WorkerJoinPrefix starts the pasted string that joins a worker to a server.
const WorkerJoinPrefix = "afakt_wt_"

// WorkerToken lets one worker join once. The server keeps no join token and no
// hash of one: its signature proves it, and the ID in it finds the record.
type WorkerToken struct {
	ID                   string // Random, because it's the subject of a bearer token.
	CreatedAt, ExpiresAt time.Time
	// UsedAt, WorkerID and LastingKey are zero until a worker has joined with it.
	UsedAt     time.Time
	WorkerID   string
	LastingKey []byte // The public key's DER, in the form of PKIX.
}

// Join is a worker that asks to join. Its caller has proven the token's ID and
// that the worker has the private half of the lasting key. The rest is what the
// worker says about itself, as in a report.
type Join struct {
	TokenID                      string
	LastingKey                   crypto.PublicKey
	Name, Version                string
	OS, Architecture, Hypervisor string
}
