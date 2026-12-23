// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package bundle_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The check of the packed programs must refuse each way of not signing one.
func TestSignatureCheck(t *testing.T) {
	t.Parallel()

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	denied := filepath.Join(t.TempDir(), "denied.plist")
	write(t, denied, `<plist version="1.0"><dict>`+
		`<key>com.apple.security.virtualization</key><false/></dict></plist>`)
	wrongType := filepath.Join(t.TempDir(), "wrong-type.plist")
	write(t, wrongType, `<plist version="1.0"><dict>`+
		`<key>com.apple.security.virtualization</key><string>true</string></dict></plist>`)

	// Each command runs with the program's path in place of the empty argument.
	cases := map[string]struct {
		sign []string
		want string
	}{
		"unsigned":             {[]string{codesign, "--remove-signature", ""}, "not signed"},
		"signed by the linker": {nil, errEntitlement.Error()},
		"no entitlement": {
			[]string{codesign, "--force", "--sign", "-", ""},
			errEntitlement.Error(),
		},
		"entitlement is false": {
			[]string{codesign, "--force", "--sign", "-", "--entitlements", denied, ""},
			errEntitlement.Error(),
		},
		"entitlement is a string": {
			[]string{codesign, "--force", "--sign", "-", "--entitlements", wrongType, ""},
			errEntitlement.Error(),
		},
		"signed as a release": {[]string{"sh", os.Getenv("BUNDLE_SIGNER"), "", "--sign-only"}, ""},
	}

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			program := filepath.Join(t.TempDir(), "program")
			write(t, program, string(read(t, self)))

			if len(test.sign) > 0 {
				args := slices.Clone(test.sign[1:])
				args[slices.Index(args, "")] = program
				run(t, test.sign[0], args...)
			}

			err := checkSignature(t.Context(), program)

			switch {
			case test.want == "" && err != nil:
				t.Errorf("a signed program was refused: %v", err)
			case test.want != "" && (err == nil || !strings.Contains(err.Error(), test.want)):
				t.Errorf("got %v, want an error with %q", err, test.want)
			}
		})
	}
}
