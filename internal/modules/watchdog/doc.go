// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package watchdog watches the afakt server on this computer, saves its stack dumps when
// it stops answering, and asks the service manager to restart it. Its afaktwatchdog
// package has what afakt-watchdog-next runs.
package watchdog
