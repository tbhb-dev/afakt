// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package apigen_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

// The folder's one file of types.
const typeFile, pathFile = "a.json", "paths/a.json"

const aType = `{"$schema":"https://json-schema.org/draft/2020-12/schema",` +
	`"$id":"https://schemas.afakt.dev/core/v1/a.json","title":"A","$defs":{"A":{"description":"d","type":"boolean"}}}`

// typedBody is the content of an answer with the type above.
func typedBody() map[string]any {
	return map[string]any{"application/json": map[string]any{
		"schema": map[string]any{"$ref": "#/components/schemas/A"},
	}}
}

// described is an answer with a description, and with a content member if one is given.
func described(text string, content ...any) map[string]any {
	answer := map[string]any{"description": text}
	for _, body := range content {
		answer["content"] = body
	}

	return answer
}

// answering generates the documents of one operation with these answers.
func answering(t *testing.T, answers map[string]any) (string, error) {
	t.Helper()

	data, err := json.Marshal(map[string]any{"/x": map[string]any{"post": map[string]any{
		"operationId": "a", "responses": answers,
		"x-afakt-audit": map[string]any{"records": []any{}, "why": "w"},
	}}})
	if err != nil {
		t.Fatal(err)
	}

	_, openapi, err := documents(
		t,
		schemas{typeFile: []byte(aType), pathFile: jsontext.Value(data)},
	)

	return openapi, err
}

// Safety: of the answers without content, only a 204 with a description is accepted.
func TestEmptyResponseContract(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		status := rapid.OneOf(
			rapid.SampledFrom(
				[]string{
					"204",
					"200",
					"202",
					"205",
					"304",
					"400",
					"default",
					"2XX",
					"204 ",
					"0204",
				},
			),
			rapid.StringMatching(`[1-5][0-9][0-9]`),
		).Draw(trial, "status")
		description := rapid.SampledFrom([]string{"", "d"}).Draw(trial, "description")
		answer := map[string]any{}

		if rapid.Bool().Draw(trial, "described") {
			answer = described(description)
		}

		_, err := answering(t, map[string]any{status: answer})
		if accepted := status == "204" && answer["description"] == "d"; accepted != (err == nil) {
			trial.Fatalf("%q with %v: %v", status, answer, err)
		}
	})
}

// Safety: a 204 has no content member, whatever that member holds.
func TestNoContentHasNoBody(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		content := rapid.SampledFrom([]any{
			nil,
			map[string]any{},
			typedBody(),
			map[string]any{"text/plain": map[string]any{}},
			"x",
			[]any{},
		}).Draw(trial, "content")

		_, err := answering(
			t,
			map[string]any{"204": described("d", content)},
		)
		if err == nil || !strings.HasSuffix(err.Error(), "answer 204 has a body") {
			trial.Fatalf("content %v: %v", content, err)
		}
	})
}

// Liveness: an operation with a 204 and typed errors generates its document in one run.
func TestGenerateNoContent(t *testing.T) {
	t.Parallel()

	failure := described("d", typedBody())

	openapi, err := answering(t, map[string]any{
		"204": described("stopped"), "400": failure, "404": failure,
	})

	const typed = `{"content":{"application/json":{"schema":{"$ref":"#/components/schemas/A"}}},"description":"d"}`

	want := `"responses":{"204":{"description":"stopped"},"400":` + typed + `,"404":` + typed + `}`
	if err != nil || !strings.Contains(openapi, want) {
		t.Errorf("want %s in %s, got %v", want, openapi, err)
	}
}
