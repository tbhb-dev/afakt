// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/http"
	"unicode/utf8"

	"go.tbhb.dev/afakt/internal/platform/apiroute"
	sdk "go.tbhb.dev/afakt/sdk/go/secrets"
)

const (
	dryRunQuery = "dryRun=true"
	// The limits of api/secrets/v1/schemas/NewSecret.yaml.
	maxText   = 256
	maxFields = 16
)

// checkNewSecret refuses what api/secrets/v1 doesn't take as a new secret. The type and the
// fields of data are for the module to judge, so that each has an error code of its own.
func checkNewSecret(writer http.ResponseWriter, request *http.Request) error {
	raw, err := apiroute.Body(writer, request, dryRunQuery)
	if err != nil {
		return err
	}

	var asked sdk.NewSecret

	err = apiroute.Object(raw, &asked, "name", "type")
	if err != nil {
		return err
	}

	// Only a dry run, which stores nothing, has no data.
	dryRun := request.URL.RawQuery == dryRunQuery
	if dryRun != (asked.Data == nil) || utf8.RuneCountInString(asked.Name) > maxText ||
		utf8.RuneCountInString(asked.Type) > maxText {
		return apiroute.Invalid()
	}

	if asked.Data == nil {
		return nil
	}

	var fields map[string]jsontext.Value // Refuses data that isn't an object.

	err = json.Unmarshal(*asked.Data, &fields)
	if err != nil || len(fields) > maxFields {
		return apiroute.Invalid()
	}

	return nil
}
