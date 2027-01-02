// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package otlp

import (
	"errors"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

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
	for seenValue := false; len(wire) > 0; {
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

		if kind == protowire.BytesType {
			_, _, tag := protowire.ConsumeTag(encoded)
			value, _ := protowire.ConsumeBytes(encoded[tag:])

			err := c.bytesField(field, value)
			if err != nil {
				return err
			}
		}
	}

	return nil
}

func replacesValue(field protoreflect.FieldDescriptor) bool {
	if field.ContainingOneof() != nil {
		return true
	}

	child := field.Message()

	return child != nil && child.Name() == "AnyValue" && !field.IsList()
}

func (c wireBudget) bytesField(field protoreflect.FieldDescriptor, value []byte) error {
	child := field.Message()
	if child == nil {
		return c.scalar(field, value)
	}

	switch child.Name() {
	case "ArrayValue", "KeyValueList":
		c.depth++
		if c.depth > maxNesting {
			return ErrLimit
		}
	case "KeyValue", "AnyValue":
		if field.IsList() && !c.addAttribute() {
			return ErrLimit
		}
	default:
		if !field.IsList() {
			break
		}

		// Resource and scope groups count even with no metadata or records.
		c.total.records++
		if c.total.records > maxRecords {
			return ErrLimit
		}

		c.local = new(int)
	}

	return c.walk(value, child)
}

func (c wireBudget) scalar(field protoreflect.FieldDescriptor, value []byte) error {
	// EntityRef's repeated strings are keys too.
	tooLong := len(value) > maxKeyBytes && (field.IsList() || field.Name() == "key")
	if tooLong || (field.IsList() && !c.addAttribute()) {
		return ErrLimit
	}

	return nil
}

func (c wireBudget) addAttribute() bool {
	*c.local++
	c.total.attributes++

	return *c.local <= maxPerRecord && c.total.attributes <= maxAttributes
}
