// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workerkey

// KeepInFile chooses the place, so that each system tests both.
func (k *Keeper) KeepInFile(inFile bool) *Keeper {
	k.inFile = inFile

	return k
}
