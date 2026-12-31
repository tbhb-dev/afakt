// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package certroots builds Mozilla's list of certificate authorities into a program that imports it. The program
// uses the list once its build forces it with x509usefallbackroots=1, or where its system has no list of its own.
package certroots

import (
	// A certificate list isn't a cryptographic building block.
	_ "golang.org/x/crypto/x509roots/fallback"
)
