// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package otlp decodes bounded harness exports and sets their server-owned identity.
package otlp

import (
	"cmp"
	"crypto/sha256"
	"errors"
	"math"
	"slices"
	"strings"
	"time"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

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
	export := new(logs.LogsData)

	stamp, err := decode(wire, export, identity)
	if err != nil {
		return nil, err
	}

	for _, group := range export.GetResourceLogs() {
		group.Resource = stamp.resource(group.GetResource())

		for _, scope := range group.GetScopeLogs() {
			stripScopeClaims(scope.GetScope())

			for _, log := range scope.GetLogRecords() {
				log.Attributes = stampAttributes(
					log.GetAttributes(),
					stamp.labels[resourceLabelCount:],
				)
				log.TraceId, log.SpanId = stamp.traceID(log.GetTraceId()), spanID(log.GetSpanId())
				log.TimeUnixNano = stamp.timestamp(log.GetTimeUnixNano(), true)
				log.ObservedTimeUnixNano = stamp.timestamp(log.GetObservedTimeUnixNano(), true)
			}
		}
	}

	return export, nil
}

// ParseTraces decodes one protobuf export and sets its identity.
func ParseTraces(wire []byte, identity Identity) (*trace.TracesData, error) {
	export := new(trace.TracesData)

	stamp, err := decode(wire, export, identity)
	if err != nil {
		return nil, err
	}

	for _, group := range export.GetResourceSpans() {
		group.Resource = stamp.resource(group.GetResource())

		for _, scope := range group.GetScopeSpans() {
			stripScopeClaims(scope.GetScope())

			for _, span := range scope.GetSpans() {
				stamp.span(span)
			}
		}
	}

	return export, nil
}

type stamp struct {
	identity         Identity
	labels           []label
	earliest, latest time.Time
}

const resourceLabelCount = 2

func newStamp(identity Identity) (stamp, error) {
	const slack = 5 * time.Minute

	provider, ok := map[string]struct{ service, harness string }{
		"claude-code": {"claude-code", "claude"},
		"codex":       {"codex_exec", "codex"},
		"agy":         {"antigravity", "agy"},
	}[identity.Provider]
	if !ok {
		return stamp{}, ErrInvalid
	}

	if identity.LaunchID == "" {
		identity.AgentID = ""
	}

	end := cmp.Or(identity.EndedAt.UTC(), identity.ArrivedAt)

	return stamp{
		identity: identity, earliest: identity.StartedAt.Add(-slack), latest: end.Add(slack),
		labels: []label{
			{"service.name", provider.service},
			{"deployment.environment.name", identity.Environment},
			{"afakt.workload.id", identity.WorkloadID},
			{"afakt.workload.instance.id", identity.InstanceID},
			{"afakt.agent.id", identity.AgentID},
			{"afakt.agent_launch.id", identity.LaunchID},
			{"afakt.harness", provider.harness},
		},
	}, nil
}

func (s stamp) span(span *trace.Span) {
	span.Attributes = stampAttributes(span.GetAttributes(), s.labels[resourceLabelCount:])
	span.TraceId = s.traceID(span.GetTraceId())
	span.SpanId, span.ParentSpanId = spanID(span.GetSpanId()), spanID(span.GetParentSpanId())
	span.StartTimeUnixNano = s.timestamp(span.GetStartTimeUnixNano(), false)
	span.EndTimeUnixNano = s.timestamp(span.GetEndTimeUnixNano(), false)

	for _, event := range span.GetEvents() {
		event.Attributes = stampAttributes(event.GetAttributes(), nil)
		event.TimeUnixNano = s.timestamp(event.GetTimeUnixNano(), false)
	}

	for _, link := range span.GetLinks() {
		link.Attributes = stampAttributes(link.GetAttributes(), nil)
		link.TraceId, link.SpanId = s.traceID(link.GetTraceId()), spanID(link.GetSpanId())
	}
}

func (s stamp) resource(res *resource.Resource) *resource.Resource {
	if res == nil {
		res = new(resource.Resource)
	}

	res.Attributes = stampAttributes(res.GetAttributes(), s.labels[:resourceLabelCount])

	return res
}

type label struct{ name, value string }

func stripScopeClaims(scope *common.InstrumentationScope) {
	if scope != nil {
		scope.Attributes = stampAttributes(scope.GetAttributes(), nil)
	}
}

func stampAttributes(attributes []*common.KeyValue, labels []label) []*common.KeyValue {
	attributes = slices.DeleteFunc(attributes, func(attr *common.KeyValue) bool {
		prefix, _, dotted := strings.Cut(attr.GetKey(), ".")
		owned := slices.Contains([]string{"afakt", "deployment", "host", "service"}, prefix)

		return dotted && owned && attr.GetKey() != "service.version"
	})

	for _, item := range labels {
		if item.value != "" {
			value := &common.AnyValue{Value: &common.AnyValue_StringValue{StringValue: item.value}}
			attribute := &common.KeyValue{Key: item.name, Value: value, KeyStrindex: 0}
			attributes = append(attributes, attribute)
		}
	}

	return attributes
}

func spanID(original []byte) []byte {
	const spanIDBytes = 8
	if len(original) != spanIDBytes {
		return nil
	}

	return original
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
	if nanos <= math.MaxInt64 {
		t := time.Unix(0, int64(nanos))
		if (optional && nanos == 0) || (!t.Before(s.earliest) && !t.After(s.latest)) {
			return nanos
		}
	}

	return uint64(s.identity.ArrivedAt.UnixNano())
}

const (
	maxBytes      = 4 << 20
	maxRecords    = 10_000
	maxAttributes = 100_000
	maxPerRecord  = 128
	maxKeyBytes   = 128
	maxNesting    = 4
)

// ErrLimit means an export went over a wire limit.
var ErrLimit = errors.New("OTLP export exceeds a wire limit")

// ErrInvalid means the export is malformed or its provider has no harness mapping.
var ErrInvalid = errors.New("invalid OTLP export or harness provider")

func decode(wire []byte, dst proto.Message, identity Identity) (stamp, error) {
	if len(wire) > maxBytes {
		return stamp{}, ErrLimit
	}

	budget := wireBudget{total: new(wireCount), local: new(int), depth: 0}

	err := budget.walk(wire, dst.ProtoReflect().Descriptor())
	if err != nil {
		return stamp{}, err
	}

	var options proto.UnmarshalOptions

	options.DiscardUnknown = true
	if options.Unmarshal(wire, dst) != nil {
		return stamp{}, ErrInvalid
	}

	return newStamp(identity)
}

type wireCount struct{ records, attributes int }

type wireBudget struct {
	total *wireCount
	local *int
	depth int
}

func (c wireBudget) walk(wire []byte, message protoreflect.MessageDescriptor) error {
	for seenValue := false; len(wire) != 0; {
		number, kind, size := protowire.ConsumeField(wire)
		if size < 0 {
			return ErrInvalid
		}

		encoded := wire[:size]
		wire = wire[size:]

		field := message.Fields().ByNumber(number)
		if field == nil {
			continue
		}

		// Replacing a variant can allocate even when the value is empty.
		replaces := replacesValue(field)
		if replaces && seenValue && !c.addAttribute() {
			return ErrLimit
		}

		seenValue = seenValue || replaces

		if kind != protowire.BytesType {
			continue
		}

		_, _, tag := protowire.ConsumeTag(encoded)
		value, _ := protowire.ConsumeBytes(encoded[tag:])

		err := c.bytesField(field, value)
		if err != nil {
			return err
		}
	}

	return nil
}

func replacesValue(field protoreflect.FieldDescriptor) bool {
	child := field.Message()

	return field.ContainingOneof() != nil ||
		(!field.IsList() && child != nil && child.Name() == "AnyValue")
}

func (c wireBudget) bytesField(field protoreflect.FieldDescriptor, value []byte) error {
	child := field.Message()
	if child == nil {
		return c.scalar(field, value)
	}

	switch child.Name() {
	case "ArrayValue", "KeyValueList":
		c.depth++
	case "KeyValue", "AnyValue":
		if field.IsList() && !c.addAttribute() {
			return ErrLimit
		}
	default:
		if field.IsList() {
			c.total.records++
			c.local = new(int)
		}
	}

	if c.depth > maxNesting || c.total.records > maxRecords {
		return ErrLimit
	}

	return c.walk(value, child)
}

func (c wireBudget) scalar(field protoreflect.FieldDescriptor, value []byte) error {
	// EntityRef's repeated strings are keys too.
	key := field.IsList() || field.Name() == "key"
	if (key && len(value) > maxKeyBytes) || (field.IsList() && !c.addAttribute()) {
		return ErrLimit
	}

	return nil
}

func (c wireBudget) addAttribute() bool {
	*c.local++
	c.total.attributes++

	return *c.local <= maxPerRecord && c.total.attributes <= maxAttributes
}
