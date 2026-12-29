// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

export function size(n: number): string {
  if (n < 1) return "none";
  if (n < 10) return "small";
  if (n < 100) return "medium";
  if (n < 1000) return "large";
  if (n < 10000) return "huge";
  return "endless";
}
