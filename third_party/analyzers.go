// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build tools

// Package tools keeps the analyzers loaded by //:nogo in go mod vendor.
package tools

import (
	_ "fillmore-labs.com/errortype/analyzer"
	_ "go.temporal.io/sdk/contrib/tools/workflowcheck/analyzer"
	_ "go.uber.org/nilaway"
)
