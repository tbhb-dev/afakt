// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package otlp decodes bounded harness exports and sets their server-owned identity.
package otlp

import (
	"crypto/sha256"
	"math"
	"slices"
	"time"

	common "go.opentelemetry.io/proto/otlp/common/v1"
	logs "go.opentelemetry.io/proto/otlp/logs/v1"
	resource "go.opentelemetry.io/proto/otlp/resource/v1"
	trace "go.opentelemetry.io/proto/otlp/trace/v1"
)

// Identity describes an authenticated instance as known to the server.
type Identity struct {
	WorkloadID, InstanceID, AgentID, LaunchID string
	Provider, Environment                     string
	StartedAt, EndedAt, ArrivedAt             time.Time
}

// ParseLogs decodes one protobuf export and sets its identity.
func ParseLogs(wire []byte, identity Identity) (*logs.LogsData, error) {
	var export logs.LogsData

	stamp, err := decode(wire, &export, identity)
	if err != nil {
		return nil, err
	}

	for _, group := range export.GetResourceLogs() {
		group.Resource = stamp.resource(group.GetResource())

		for _, scope := range group.GetScopeLogs() {
			for _, log := range scope.GetLogRecords() {
				observed := log.GetObservedTimeUnixNano()
				log.Attributes = stamp.record(log.GetAttributes())
				log.TraceId = stamp.traceID(log.GetTraceId())
				log.TimeUnixNano = stamp.timestamp(log.GetTimeUnixNano(), true)
				log.ObservedTimeUnixNano = stamp.timestamp(observed, true)
			}
		}
	}

	return &export, nil
}

// ParseTraces decodes one protobuf export and sets its identity.
func ParseTraces(wire []byte, identity Identity) (*trace.TracesData, error) {
	var export trace.TracesData

	stamp, err := decode(wire, &export, identity)
	if err != nil {
		return nil, err
	}

	for _, group := range export.GetResourceSpans() {
		group.Resource = stamp.resource(group.GetResource())

		for _, scope := range group.GetScopeSpans() {
			for _, span := range scope.GetSpans() {
				stamp.span(span)
			}
		}
	}

	return &export, nil
}

type stamp struct {
	identity         Identity
	service, harness string
	earliest, latest time.Time
}

func newStamp(identity Identity) (stamp, error) {
	const slack = 5 * time.Minute

	end := identity.EndedAt
	if end.IsZero() {
		end = identity.ArrivedAt
	}

	var service, harness string

	switch identity.Provider {
	case "claude-code":
		service, harness = "claude-code", "claude"
	case "codex":
		service, harness = "codex_exec", "codex"
	case "agy":
		service, harness = "antigravity", "agy"
	default:
		return stamp{}, ErrInvalid
	}

	return stamp{
		identity: identity, service: service, harness: harness,
		earliest: identity.StartedAt.Add(-slack), latest: end.Add(slack),
	}, nil
}

func (s stamp) span(span *trace.Span) {
	span.Attributes = s.record(span.GetAttributes())
	span.TraceId = s.traceID(span.GetTraceId())
	span.StartTimeUnixNano = s.timestamp(span.GetStartTimeUnixNano(), false)
	span.EndTimeUnixNano = s.timestamp(span.GetEndTimeUnixNano(), false)

	for _, event := range span.GetEvents() {
		event.TimeUnixNano = s.timestamp(event.GetTimeUnixNano(), false)
	}

	for _, link := range span.GetLinks() {
		link.TraceId = s.traceID(link.GetTraceId())
	}
}

func (s stamp) resource(res *resource.Resource) *resource.Resource {
	if res == nil {
		res = new(resource.Resource)
	}

	res.Attributes = set(res.GetAttributes(),
		label{"service.name", s.service},
		label{"deployment.environment.name", s.identity.Environment},
	)

	return res
}

func (s stamp) record(attributes []*common.KeyValue) []*common.KeyValue {
	agent := s.identity.AgentID
	if s.identity.LaunchID == "" {
		agent = ""
	}

	return set(attributes,
		label{"afakt.workload.id", s.identity.WorkloadID},
		label{"afakt.workload.instance.id", s.identity.InstanceID},
		label{"afakt.agent.id", agent},
		label{"afakt.agent_launch.id", s.identity.LaunchID},
		label{"afakt.harness", s.harness},
	)
}

type label struct{ name, value string }

func set(attributes []*common.KeyValue, labels ...label) []*common.KeyValue {
	for _, item := range labels {
		matches := func(attr *common.KeyValue) bool { return attr.GetKey() == item.name }
		attributes = slices.DeleteFunc(attributes, matches)

		if item.value != "" {
			value := &common.AnyValue{Value: &common.AnyValue_StringValue{StringValue: item.value}}
			attributes = append(
				attributes,
				&common.KeyValue{Key: item.name, Value: value, KeyStrindex: 0},
			)
		}
	}

	return attributes
}

func (s stamp) traceID(original []byte) []byte {
	const traceIDBytes = 16

	if len(original) != traceIDBytes || [traceIDBytes]byte(original) == ([traceIDBytes]byte{}) {
		return nil
	}

	sum := sha256.Sum256(append([]byte(s.identity.InstanceID), original...))

	return sum[:traceIDBytes]
}

func (s stamp) timestamp(nanos uint64, optional bool) uint64 {
	if optional && nanos == 0 {
		return nanos
	}

	if nanos <= math.MaxInt64 {
		t := time.Unix(0, int64(nanos))
		if !t.Before(s.earliest) && !t.After(s.latest) {
			return nanos
		}
	}

	return uint64(s.identity.ArrivedAt.UnixNano())
}
