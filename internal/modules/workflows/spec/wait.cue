// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package spec

// Observations for the model test, independent of workflow syntax.
#Case: {
	phase!:    "open" | "answered" | "expired"
	receipt!:  null | (int & >=0)
	deadline!: int & >=0
	timer!:    bool
	sealed!:   bool
	expected!: "answered" | "expired" | "stay"
}

#Cases: [#Case, ...#Case]
