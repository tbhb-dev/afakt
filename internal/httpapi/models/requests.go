// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package models

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/platform/apiroute"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
	"go.tbhb.dev/afakt/internal/platform/typeid"
	sdk "go.tbhb.dev/afakt/sdk/go/models"
)

const (
	secretIDField = "secretID"
	tagField      = "If-Match"
	// The limits of the schemas in api/models/v1.
	maxProvider = 64
	maxName     = 256
	maxSecretID = 64
)

// parseSecretID returns a secret's ID in its full form.
func parseSecretID(value string) (string, error) {
	id, err := typeid.Parse("secret", value)
	if err != nil {
		return "", apiroute.Invalid(secretIDField)
	}

	return id, nil
}

// secretFilter returns the ID of the secret whose profiles a query asks for. An empty
// one means all profiles.
func secretFilter(rawQuery string) (string, error) {
	query, err := url.ParseQuery(rawQuery)
	// Another name, such as a misspelled one, would otherwise list every profile.
	if err != nil || len(query) > 1 || len(query) == 1 && !query.Has(secretIDField) {
		return "", apiroute.Invalid()
	}

	given := query[secretIDField]

	switch {
	case len(given) == 0 || len(given) == 1 && given[0] == "":
		return "", nil
	case len(given) > 1:
		return "", apiroute.Invalid(secretIDField)
	default:
		return parseSecretID(given[0])
	}
}

func checkFilter(_ http.ResponseWriter, request *http.Request) error {
	_, err := secretFilter(request.URL.RawQuery)

	return err
}

func checkNewProfile(writer http.ResponseWriter, request *http.Request) error {
	raw, err := apiroute.Body(writer, request, "")
	if err != nil {
		return err
	}

	var asked sdk.CreateLLMProfileRequest

	err = apiroute.Object(raw, &asked, "provider", "name", secretIDField)
	if err != nil {
		return err
	}

	if utf8.RuneCountInString(asked.Provider) > maxProvider ||
		utf8.RuneCountInString(asked.Name) > maxName ||
		utf8.RuneCountInString(asked.SecretID) > maxSecretID {
		return apiroute.Invalid()
	}

	_, err = parseSecretID(asked.SecretID)

	return err
}

// checkUpdate takes only a JSON Patch with one replace of /secretID.
func checkUpdate(writer http.ResponseWriter, request *http.Request) error {
	err := checkTarget(request)
	if err != nil {
		return err
	}

	raw, err := apiroute.Body(writer, request, "")
	if err != nil {
		return err
	}

	var patch []jsontext.Value

	err = json.Unmarshal(raw, &patch)
	if err != nil || len(patch) != 1 {
		return apiroute.Invalid()
	}

	var change sdk.LLMProfilePatch

	err = apiroute.Object(patch[0], &change, "op", "path", "value")
	if err != nil {
		return err
	}

	if change.Op != sdk.LLMProfilePatchOpReplace || change.Path != "/"+secretIDField ||
		utf8.RuneCountInString(change.Value) > maxSecretID {
		return apiroute.Invalid()
	}

	_, err = parseSecretID(change.Value)

	return err
}

func checkDelete(_ http.ResponseWriter, request *http.Request) error {
	err := checkTarget(request)
	if err != nil {
		return err
	}

	if request.URL.RawQuery != "" { // Could be a mistyped dry run.
		return apiroute.Invalid()
	}

	return nil
}

// checkTarget refuses a request that doesn't name a profile, and the ID and revision that
// its caller saw last.
func checkTarget(request *http.Request) error {
	_, err := models.ParseLookup(request.PathValue("ref"))
	if err != nil {
		return refused(err)
	}

	tags := request.Header.Values(tagField)
	if len(tags) == 0 {
		return problemdetails.New(http.StatusPreconditionRequired,
			"PreconditionRequired", "If-Match needs the ETag from a view of the LLM profile")
	}

	_, err = parseTag(strings.Join(tags, ", ")) // It refuses a list.

	return err
}

// parseTag returns a profile with the ID and revision of a tag. It takes only what
// entityTag writes: no list, weak tag, or other spelling.
func parseTag(tag string) (models.Profile, error) {
	var seen models.Profile

	given, number, _ := strings.Cut(strings.Trim(tag, `"`), ":")
	identifier, idErr := typeid.Parse("llm_profile", given)
	revision, numberErr := strconv.ParseUint(number, 10, 63) // The database's numbers are signed.
	seen.ID, seen.Revision = identifier, revision

	if idErr != nil || numberErr != nil || revision == 0 || entityTag(seen) != tag {
		return seen, apiroute.Invalid(tagField)
	}

	return seen, nil
}

// entityTag has the ID too, because what's deleted and created again starts at the
// same revision.
func entityTag(profile models.Profile) string {
	return `"` + profile.ID + ":" + strconv.FormatUint(profile.Revision, 10) + `"`
}
