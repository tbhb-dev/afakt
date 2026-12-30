// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package faults_test

import "go.tbhb.dev/afakt/internal/modules/faults"

// The tests declare the faults that they use, as a module declares its own.
func cachedImageDamaged() faults.Fault       { return faults.New("cached-image-damaged") }
func imageDownloadSlow() faults.Fault        { return faults.New("image-download-slow") }
func imageRegistryUnreachable() faults.Fault { return faults.New("image-registry-unreachable") }
func macDiskFull() faults.Fault              { return faults.New("mac-disk-full") }
