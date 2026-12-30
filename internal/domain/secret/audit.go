// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secret

import (
	"time"

	"go.tbhb.dev/afakt/internal/domain/typeid"
)

// NewGrantID creates the TypeID of one grant of a secret.
func NewGrantID(now time.Time, random [10]byte) string { return typeid.New("grant", now, random) }

// Event is what an audit entry records.
type Event string

// Audit events.
const (
	Created Event = "created"
	Granted Event = "granted"
)

// The part of the server that gets a grant, and what it gets it for.
const (
	LLMGateway       = "llm-gateway"
	ModelRequests    = "model-requests"
	ProfileLoad      = "profile-load" // Loading an LLM profile's secret, for no launch.
	ImageRegistry    = "image-registry"
	ImagePull        = "image-pull"       // One pull of afakt's private image, for no launch.
	WebhookReceiver  = "webhook-receiver" // Checks the signatures of webhooks, for no launch.
	WebhookSignature = "webhook-signature"
)

// AuditEntry is one entry of the audit log. It never holds a value. Fields that
// don't belong to the event are empty.
type AuditEntry struct {
	Event    Event
	SecretID string
	Version  uint64
	Actor    string // Who asked for a change.

	// A grant.
	GrantID, Part, Purpose, LaunchID string
}
