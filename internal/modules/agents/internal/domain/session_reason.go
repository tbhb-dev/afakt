// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import "go.tbhb.dev/afakt/internal/modules/agents"

// SessionReason says why an Agent Client Protocol (ACP) launch or session ended
// abnormally, on both the launch result and the detached control event.
type SessionReason string

// The distinct ACP session failure reasons from RFC 0031, in kebab case.
const (
	ReasonAdapterExited         SessionReason = "adapter-exited"
	ReasonProtocolOversize      SessionReason = "protocol-oversize"
	ReasonProtocolError         SessionReason = "protocol-error"
	ReasonAgentStalled          SessionReason = "agent-stalled"
	ReasonAgentUnresponsive     SessionReason = "agent-unresponsive"
	ReasonHarnessFailed         SessionReason = HarnessFailed
	ReasonCancelIgnored         SessionReason = "cancel-ignored"
	ReasonTranscriptFull        SessionReason = "transcript-full"
	ReasonTranscriptStoreFull   SessionReason = "transcript-store-full"
	ReasonProviderLimit         SessionReason = "provider-limit"
	ReasonProviderUnavailable   SessionReason = "provider-unavailable"
	ReasonRelayLost             SessionReason = "relay-lost"
	ReasonSessionOwnerLost      SessionReason = "session-owner-lost"
	ReasonHarnessRefusedSetting SessionReason = "harness-refused-setting"

	// ErrUnknownSessionReason reports a session reason read from storage that isn't known.
	ErrUnknownSessionReason agents.Error = "unknown session reason"
)

// SessionReasons returns every known ACP session failure reason.
func SessionReasons() []SessionReason {
	return []SessionReason{
		ReasonAdapterExited, ReasonProtocolOversize, ReasonProtocolError,
		ReasonAgentStalled, ReasonAgentUnresponsive, ReasonHarnessFailed,
		ReasonCancelIgnored, ReasonTranscriptFull, ReasonTranscriptStoreFull,
		ReasonProviderLimit, ReasonProviderUnavailable, ReasonRelayLost,
		ReasonSessionOwnerLost, ReasonHarnessRefusedSetting,
	}
}

// ParseSessionReason validates a session failure reason read from storage.
func ParseSessionReason(raw string) (SessionReason, error) {
	reason := SessionReason(raw)
	if _, ok := reason.TurnEndState(); ok || reason == ReasonHarnessRefusedSetting {
		return reason, nil
	}

	return "", ErrUnknownSessionReason
}

// TurnEndState returns the terminal state that a running turn enters for r.
// [ReasonHarnessRefusedSetting] happens before the first prompt, so it returns false.
func (r SessionReason) TurnEndState() (TurnState, bool) {
	switch r {
	case ReasonAdapterExited, ReasonRelayLost, ReasonSessionOwnerLost,
		ReasonCancelIgnored, ReasonProviderLimit, ReasonProviderUnavailable:
		return TurnInterrupted, true
	case ReasonProtocolOversize, ReasonProtocolError, ReasonAgentStalled,
		ReasonAgentUnresponsive, ReasonTranscriptFull, ReasonTranscriptStoreFull,
		ReasonHarnessFailed:
		return TurnFailed, true
	case ReasonHarnessRefusedSetting:
		return "", false
	default:
		return "", false
	}
}

// TaskContinues reports whether a task keeps its queued messages and may start a
// continuation launch after r.
func (r SessionReason) TaskContinues() bool {
	return r.CountsAsInterruption() || r == ReasonProviderLimit || r == ReasonProviderUnavailable
}

// CountsAsInterruption reports whether r counts against a task's interruptionLimit.
// Provider limits and outages continue without counting against the limit.
func (r SessionReason) CountsAsInterruption() bool {
	return r == ReasonAdapterExited || r == ReasonRelayLost || r == ReasonSessionOwnerLost ||
		r == ReasonCancelIgnored || r == ReasonAgentStalled
}
