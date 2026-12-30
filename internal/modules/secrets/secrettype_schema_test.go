// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/modules/secrets"
)

// schemaFile is a schema file whose one definition has these members after its
// description.
func schemaFile(definition string) []byte {
	return []byte(`{"$schema":"s","$id":"i","title":"t","$defs":{"A":{"description":"d",` +
		definition + `}}}`)
}

func TestSchemaCheck(t *testing.T) {
	t.Parallel()

	schema, err := secrets.ParseSchema(schemaFile(`"type":"object","additionalProperties":false,` +
		`"required":["token"],"properties":{` +
		`"token":{"description":"d","type":"string","minLength":2,"maxLength":3},` +
		`"note":{"type":"string","maxLength":3}}`))
	if err != nil {
		t.Fatal(err)
	}

	const notText = "token: NotString"

	for _, test := range []struct{ data, want string }{
		{`{"token":"ab"}`, ""},
		{`{"token":"äöü","note":""}`, ""},
		{`{}`, "token: Required"},
		{`{"note":"a"}`, "token: Required"},
		{`{"token":"a"}`, "token: TooShort"},
		{`{"token":"` + hidden + `"}`, "token: TooLong"},
		{`{"token":5}`, notText},
		{`{"token":["` + hidden + `"]}`, notText},
		{`{"token":null}`, notText},
		{`{"token":"ab","note":true}`, "note: NotString"},
		// The name of an unknown field could be a pasted token.
		{`{"token":"ab","` + hidden + `":"x"}`, "data: UnknownField"},
		{`{"` + hidden + `":"x"}`, "data: UnknownField"},
	} {
		data, err := secrets.DecodeData([]byte(test.data))
		if err != nil {
			t.Fatal(err)
		}

		err = schema.Check(data)
		if test.want != "" {
			wantDataError(t, err, test.want)
		} else if err != nil {
			t.Errorf("%s: %v", test.data, err)
		}
	}
}

func TestSchemaCheckWholeNumber(t *testing.T) {
	t.Parallel()

	schema, err := secrets.ParseSchema(schemaFile(`"required":["id"],"properties":{` +
		`"id":{"type":"integer","minimum":1,"maximum":9007199254740991}}`))
	if err != nil {
		t.Fatal(err)
	}

	const notWhole = "id: NotInteger"

	for _, test := range []struct{ data, want string }{
		{`{"id":1}`, ""},
		{`{"id":9007199254740991}`, ""},
		{`{}`, "id: Required"},
		{`{"id":0}`, "id: TooSmall"},
		{`{"id":-1}`, "id: TooSmall"},
		{`{"id":9007199254740992}`, "id: TooLarge"},
		{`{"id":1.5}`, notWhole},
		{`{"id":"1"}`, notWhole},
		{`{"id":true}`, notWhole},
		{`{"id":null}`, notWhole},
	} {
		data, err := secrets.DecodeData([]byte(test.data))
		if err != nil {
			t.Fatal(err)
		}

		err = schema.Check(data)
		if test.want != "" {
			wantDataError(t, err, test.want)
		} else if err != nil {
			t.Errorf("%s: %v", test.data, err)
		}
	}
}

// A file that isn't one definition is no schema.
func TestParseSchemaRefuses(t *testing.T) {
	t.Parallel()

	for _, file := range []string{`{`, `{"$defs":{}}`, `{"$defs":{"A":{},"B":{}}}`} {
		_, err := secrets.ParseSchema([]byte(file))
		if err == nil {
			t.Errorf("%s: parsed", file)
		}
	}
}

// Every type has one field, which a user of the type gets.
func TestTypeFields(t *testing.T) {
	t.Parallel()

	for _, kind := range secrets.Types() {
		if kind.Field() == "" {
			t.Errorf("%s has no field", kind)
		}

		// A packages token and a sign-in of Codex need their vendor's answer, and an SSH key
		// and a GitHub token are checked here.
		checked := kind == secrets.GitHubPackagesToken || kind == secrets.CodexLogin ||
			kind == secrets.SSHKey || kind == secrets.GitHubToken
		if kind.NeedsCheck() != checked || kind.Field() == "privateKey" && kind.ForGateway() {
			t.Errorf("%s: needs a check %t, gateway %t", kind, kind.NeedsCheck(), kind.ForGateway())
		}
	}

	if field := secrets.Type("password").Field(); field != "" {
		t.Errorf("an unknown type has the field %q", field)
	}
}
