// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"bytes"
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
)

// MaxSpecDocumentBytes is the maximum accepted JSON document size. No field
// carries file content, and this leaves 64 bytes for each of maxSpecItems.
const MaxSpecDocumentBytes = 256 << 10

const (
	maxSpecList  = 128  // entries in one list
	maxSpecItems = 4096 // entries in all lists together
	maxSpecDepth = 8    // nested objects and lists
	maxSpecName  = 32   // bytes in a member name

	maxSpecProblems = 64 // problems reported before the rest are omitted
)

// DecodeSpecDocument decodes a single caller specification. It checks only the
// JSON shape and size. The result isn't checked for meaning, such as its type,
// names, references or paths; use [ResolveSpecDocument] for that.
func DecodeSpecDocument(data []byte) (SpecDocument, error) {
	var spec *SpecDocument

	if len(data) > MaxSpecDocumentBytes {
		return SpecDocument{}, Error("specification exceeds byte limit")
	}

	err := checkListLimits(data)
	if err == nil {
		err = json.Unmarshal(data, &spec, json.RejectUnknownMembers(true))
	}

	if err != nil {
		return SpecDocument{}, fmt.Errorf("decode specification: %w", err)
	}

	if spec == nil {
		return SpecDocument{}, Error("specification must be an object")
	}

	return *spec, nil
}

// checkListLimits counts every list from the tokens, before the decoder
// allocates any of them, and reports all the lists over a limit at once.
func checkListLimits(data []byte) error {
	// The decoder reads a bytes.Buffer in place, without copying the document.
	decoder := jsontext.NewDecoder(bytes.NewBuffer(data))
	problems, items := specProblems{}, int64(0)

	for {
		if decoder.PeekKind() == jsontext.KindEndArray {
			_, length := decoder.StackIndex(decoder.StackDepth())
			items += length

			if length > maxSpecList {
				field := string(decoder.StackPointer().Parent())
				problems.require(false, cmp.Or(field, "specification"), "exceeds list limit")
			}
		}

		token, err := decoder.ReadToken()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return err //nolint:wrapcheck // The caller adds context.
		}

		// These bounds keep the paths in problems short.
		kind, length := decoder.StackIndex(decoder.StackDepth())
		if kind == jsontext.KindBeginObject && length%2 == 1 && len(token.String()) > maxSpecName {
			return Error("specification has a member name that is too long")
		}

		if decoder.StackDepth() > maxSpecDepth {
			return Error("specification nests too deeply")
		}
	}

	problems.require(items <= maxSpecItems, "specification", "exceeds total item limit")

	return errors.Join(problems...)
}

type specProblems []error

func (p *specProblems) require(valid bool, field, message string) {
	switch {
	case valid || len(*p) > maxSpecProblems:
	case len(*p) == maxSpecProblems:
		*p = append(*p, Error("more problems omitted"))
	default:
		*p = append(*p, Error(field+": "+message))
	}
}
