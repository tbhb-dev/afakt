// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package shortfolder

// Parent returns where a folder with this prefix goes. Windows has no /tmp, so it's in
// temporary, or else in the nearest folder above that which is short enough.
func Parent(temporary, prefix string) string { return nearest(temporary, prefix) }
