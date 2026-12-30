// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package api_test

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	server "go.tbhb.dev/afakt/internal/httpapi/secrets"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/common"
	"go.tbhb.dev/afakt/sdk/go/secrets"
)

// The secret in the made-up data of these tests.
const hiddenWord = "made-up"

// logged returns what each of slog's handlers writes for a request.
func logged(request any) map[string]string {
	var text, structured bytes.Buffer

	slog.New(slog.NewTextHandler(&text, nil)).Info("create secret", "request", request)
	slog.New(slog.NewJSONHandler(&structured, nil)).Info("create secret", "request", request)

	return map[string]string{"slog text": text.String(), "slog JSON": structured.String()}
}

func TestSecretRequestsHideData(t *testing.T) {
	t.Parallel()

	body, dryRun, skipCheck := newSecret(secretName), true, true
	body.SkipCheck = &skipCheck
	request := server.CreateSecretRequestObject{
		Params: secrets.CreateSecretParams{DryRun: &dryRun},
		Body:   &body,
	}

	cases := []struct {
		name     string
		asked    any
		wantMask bool
	}{
		{name: "NewSecret", asked: body, wantMask: true},
		{name: "*NewSecret", asked: &body, wantMask: true},
		{name: "CreateSecretRequestObject", asked: request, wantMask: false},
		{name: "*CreateSecretRequestObject", asked: &request, wantMask: false},
	}

	for _, testCase := range cases {
		checkHidden(t, testCase.name, testCase.asked, testCase.wantMask)
	}
}

func checkHidden(t *testing.T, name string, asked any, wantMask bool) {
	t.Helper()

	for handler, got := range logged(asked) {
		if strings.Contains(got, hiddenWord) || !strings.Contains(got, "[secret]") ||
			!strings.Contains(got, "skipCheck") {
			t.Errorf("%s with %s: got %q", name, handler, got)
		}
	}

	// fmt prints the address of a request's body, so only NewSecret needs the mask.
	for _, verb := range []string{"%v", "%+v", "%#v"} {
		got := fmt.Sprintf(verb, asked)
		if strings.Contains(got, hiddenWord) || (wantMask && !strings.Contains(got, "[secret]")) {
			t.Errorf("%s with %s: got %q", name, verb, got)
		}
	}
}

func TestSecretEncodeErrorsQuoteNothing(t *testing.T) {
	t.Parallel()

	client := secretsClient(t, &fakeSecrets{StrictServerInterface: nil, got: nil})

	for _, value := range []string{
		`{"token":made-up}`, `made-up`, `{"token":"made-up"`, `{"token":"made-up"}x`,
	} {
		asked, raw := newSecret(secretName), common.HiddenJSON(value)
		asked.Data = &raw

		_, err := client.CreateSecretWithResponse(
			t.Context(), &secrets.CreateSecretParams{DryRun: nil}, asked,
		)
		// The whole message, so that not even one character of the value is in it.
		const want = "json: error calling MarshalJSON for type *common.HiddenJSON: the hidden value isn't JSON"
		if err == nil || err.Error() != want {
			t.Errorf("%q: %v", value, err)
		}
	}
}

// The default error handler of the generated server can quote a part of the body, so the handlers have to
// replace it. The client's error doesn't pass that text on.
func TestSecretRefusedBodyErrorsQuoteNothing(t *testing.T) {
	t.Parallel()

	client := secretsClient(t, &fakeSecrets{StrictServerInterface: nil, got: nil})

	for _, body := range []string{
		`{"data":{"token":made-up}}`,
		`{"data":{"token":"made-up"`,
		`{"data":{"token":"made-up"},"skipCheck":"made-up"}`,
		`made-up`,
	} {
		_, err := client.CreateSecretWithBodyWithResponse(
			t.Context(), &secrets.CreateSecretParams{DryRun: nil},
			"application/json", strings.NewReader(body),
		)

		problem, isProblem := errors.AsType[*sdk.Error](err)
		if !isProblem || problem.Status != http.StatusBadRequest ||
			err.Error() != "the afakt server gave an answer with status 400 that this client can't read" {
			t.Errorf("%q: %v", body, err)
		}
	}
}
