// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/http"
	"strings"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

// maxLabelChanges is how many operations one patch of labels takes.
const maxLabelChanges = 64

// labelWorker changes the labels that people set, with a JSON Patch.
func labelWorker(service WorkerService) secretHandler {
	return func(writer http.ResponseWriter, request *http.Request) (int, any, error) {
		identifier, revision, err := seenWorker(request)
		if err != nil {
			return 0, nil, err
		}

		raw, err := readBody(writer, request, "", maxRequest)
		if err != nil {
			return 0, nil, err
		}

		changes, err := parseLabelPatch(raw)
		if err != nil {
			return 0, nil, err
		}

		found, err := service.Label(
			request.Context(), request.PathValue("ref"), identifier, revision, changes,
		)
		if err != nil {
			return 0, nil, err
		}

		return showWorker(writer, found)
	}
}

// labelOperation is one operation of a patch as it arrives. A value stays raw, to tell a
// missing one from null and from the empty text.
type labelOperation struct {
	Op    string         `json:"op"`
	Path  string         `json:"path"`
	Value jsontext.Value `json:"value"`
}

// parseLabelPatch reads a JSON Patch of the labels of a worker. It checks what the
// schema says of an UpdateWorkerRequest, because wirecheck decodes only objects, and
// that no operation is on a label of the worker.
func parseLabelPatch(raw []byte) ([]worker.LabelChange, error) {
	var patch []labelOperation

	err := json.Unmarshal(raw, &patch, json.RejectUnknownMembers(true))
	if err != nil || len(patch) == 0 || len(patch) > maxLabelChanges {
		return nil, errInvalidRequest
	}

	changes := make([]worker.LabelChange, 0, len(patch))

	for _, operation := range patch {
		change, err := labelChange(operation)
		if err != nil {
			return nil, err
		}

		changes = append(changes, change)
	}

	return changes, nil
}

func labelChange(operation labelOperation) (worker.LabelChange, error) {
	key, onLabel := strings.CutPrefix(operation.Path, "/labels/")
	change := worker.LabelChange{Op: operation.Op, Key: key, Value: ""}

	// A removal has no value, and the others have a text.
	valued := operation.Value != nil
	if !onLabel || valued == (change.Op == worker.LabelRemove) ||
		valued && (operation.Value.Kind() != '"' ||
			json.Unmarshal(operation.Value, &change.Value) != nil) {
		return change, errInvalidRequest
	}

	return change, change.Check()
}
