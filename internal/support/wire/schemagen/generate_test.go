// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package schemagen_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"go.tbhb.dev/afakt/internal/support/wire/schemagen"
)

// testCase is one made-up set of schema files, with the Go file or the refusal that it leads to.
type testCase struct {
	Want    string                    `json:"want"`
	Message string                    `json:"message"`
	Files   map[string]jsontext.Value `json:"files"`
}

func TestGenerate(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile("testdata/cases.json")
	if err != nil {
		t.Fatal(err)
	}

	var cases map[string]testCase

	err = json.Unmarshal(data, &cases, json.RejectUnknownMembers(true))
	if err != nil {
		t.Fatal(err)
	}

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			test.run(t)
		})
	}
}

func (c testCase) run(t *testing.T) {
	t.Helper()

	fsys := fstest.MapFS{}
	for file, data := range c.Files {
		fsys[file] = &fstest.MapFile{Data: data, Mode: 0, ModTime: time.Time{}, Sys: nil}
	}

	got, err := schemagen.Generate(fsys)
	if c.Want == "" {
		if err == nil || !strings.Contains(err.Error(), c.Message) {
			t.Errorf("error = %v, want %q", err, c.Message)
		}

		return
	}

	want, readErr := os.ReadFile("testdata/" + c.Want)
	if err != nil || readErr != nil || string(got) != string(want) {
		t.Errorf("generated (%v, %v):\n%s\nwant:\n%s", err, readErr, got, want)
	}
}
