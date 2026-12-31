// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workers

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/apiroute"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
	"go.tbhb.dev/afakt/internal/platform/typeid"
	sdk "go.tbhb.dev/afakt/sdk/go/workers"
)

const (
	tagField = "If-Match"
	// maxLabelChanges is how many operations one patch of labels takes.
	maxLabelChanges = 64
)

func withoutWorkers(http.ResponseWriter, *http.Request) error {
	return problemdetails.New(http.StatusServiceUnavailable, "WorkersUnavailable",
		"this server holds no lock on its database, so it has no workers. Behind a "+
			"connection pooler, start it with --postgres-direct-url")
}

// checkTarget refuses a change that doesn't name the ID and revision that its caller saw
// last.
func checkTarget(request *http.Request) error {
	tags := request.Header.Values(tagField)
	if len(tags) == 0 {
		return problemdetails.New(http.StatusPreconditionRequired, "PreconditionRequired",
			"If-Match needs the ETag from a read of the worker")
	}

	_, _, err := parseTag(strings.Join(tags, ", ")) // It refuses a list.

	return err
}

// parseTag returns the ID and revision of a tag. It takes only what entityTag writes: no
// list, weak tag, or other spelling.
func parseTag(tag string) (string, uint64, error) {
	given, number, _ := strings.Cut(strings.Trim(tag, `"`), ":")
	identifier, idErr := typeid.Parse("worker", given)
	revision, numberErr := strconv.ParseUint(number, 10, 63) // The database's numbers are signed.

	if idErr != nil || numberErr != nil || revision == 0 || entityTag(identifier, revision) != tag {
		return "", 0, apiroute.Invalid(tagField)
	}

	return identifier, revision, nil
}

// entityTag has the ID too, because what's deleted and created again starts at the
// same revision.
func entityTag(id string, revision uint64) string {
	return `"` + id + ":" + strconv.FormatUint(revision, 10) + `"`
}

func checkRemoval(_ http.ResponseWriter, request *http.Request) error {
	err := checkTarget(request)
	if err != nil {
		return err
	}

	// Anything else could be a mistyped dry run.
	if query := request.URL.RawQuery; query != "" && query != "force=true" {
		return apiroute.Invalid()
	}

	return nil
}

// checkCordon takes no body and no query.
func checkCordon(_ http.ResponseWriter, request *http.Request) error {
	err := checkTarget(request)
	if err != nil {
		return err
	}

	// Nothing but the end of the body.
	given, err := io.ReadFull(request.Body, make([]byte, 1))
	if given != 0 || !errors.Is(err, io.EOF) || request.URL.RawQuery != "" {
		return apiroute.Invalid()
	}

	return nil
}

// checkPatch reads a JSON Patch of the labels of a worker. It checks what the schema says
// of an UpdateWorkerRequest, and that no operation is on a label of the worker.
func checkPatch(writer http.ResponseWriter, request *http.Request) error {
	err := checkTarget(request)
	if err != nil {
		return err
	}

	raw, err := apiroute.Body(writer, request, "")
	if err != nil {
		return err
	}

	var operations []jsontext.Value

	err = json.Unmarshal(raw, &operations)
	if err != nil || len(operations) == 0 || len(operations) > maxLabelChanges {
		return apiroute.Invalid()
	}

	patch := make(sdk.UpdateWorkerRequest, len(operations))
	for i, operation := range operations {
		err = apiroute.Object(operation, &patch[i], "op", "path")
		if err != nil {
			return err
		}
	}

	_, err = labelChanges(patch)
	if err != nil {
		return refused(err)
	}

	return nil
}

// labelChanges turns a patch into the module's changes.
func labelChanges(patch sdk.UpdateWorkerRequest) ([]workloads.LabelChange, error) {
	changes := make([]workloads.LabelChange, 0, len(patch))

	for _, operation := range patch {
		key, onLabel := strings.CutPrefix(operation.Path, "/labels/")
		change := workloads.LabelChange{Op: string(operation.Op), Key: key, Value: ""}

		// A removal has no value, and the others have a text.
		valued := operation.Value != nil
		if !onLabel || valued == (change.Op == workloads.LabelRemove) {
			return nil, apiroute.Invalid()
		}

		if valued {
			change.Value = *operation.Value
		}

		err := change.Check()
		if err != nil {
			return nil, err
		}

		changes = append(changes, change)
	}

	return changes, nil
}
