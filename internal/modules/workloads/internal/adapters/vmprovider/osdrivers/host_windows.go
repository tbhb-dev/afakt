// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package osdrivers

import "errors"

var errWorkloads = errors.New("workloads require macOS or Linux")

func checkWorkloads() error { return errWorkloads }
