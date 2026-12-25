// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

export function status(type: string, value: string): {
  label: string
  variant: "note" | "tip" | "success" | "caution" | "danger"
  meaning: string
  mark?: boolean
}
